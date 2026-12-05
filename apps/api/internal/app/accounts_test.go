//go:build integration

package app_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/argon2id"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres/pgtest"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/ratelimit"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// shared is one migrated database for the package's integration tests.
var shared pgtest.Shared

func TestMain(m *testing.M) {
	code := m.Run()
	if err := shared.Close(context.Background()); err != nil {
		code = 1
	}
	os.Exit(code)
}

// start is the instant every account test begins at: Sunday 2026-11-15, noon in São Paulo.
var start = time.Date(2026, time.November, 15, 15, 0, 0, 0, time.UTC)

const (
	day      = 24 * time.Hour
	password = "correct horse battery staple"
	other    = "a different long passphrase"
	name     = "Ana Souza"
)

// cheap keeps the tests fast; production hashes with argon2id.Default.
var cheap = argon2id.Params{Memory: 64, Time: 1, Threads: 1}

var clientIP = netip.MustParseAddr("203.0.113.7")

// clock is a clock the test moves by hand. The use cases and the rate limiter read the same one.
type clock struct{ at time.Time }

func (c *clock) Now() time.Time { return c.at }

func (c *clock) advance(d time.Duration) { c.at = c.at.Add(d) }

// world is one set of account use cases over the shared database, with its own clock and limits.
type world struct {
	t        *testing.T
	accounts *app.Accounts
	clock    *clock
	repos    port.Repositories
}

type option func(*app.AccountsConfig)

func signUpDisabled(c *app.AccountsConfig) { c.SignUpEnabled = false }

func hashingWith(p argon2id.Params) option {
	return func(c *app.AccountsConfig) { c.Passwords = argon2id.New(p, 2) }
}

func newWorld(t *testing.T, opts ...option) *world {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	store := postgres.NewStore(shared.Pool(t), logger)
	c := &clock{at: start}
	cfg := app.AccountsConfig{
		Passwords:     argon2id.New(cheap, 2),
		Limiter:       ratelimit.New(c.Now, 1000),
		SignUpEnabled: true,
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	services := app.New(store, c, logger, cfg)
	return &world{t: t, accounts: services.Accounts, clock: c, repos: store.Repositories()}
}

// email is an address no other test uses.
func email() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "person-" + hex.EncodeToString(b) + "@example.test"
}

// signUp creates an account with the test password and returns it signed in.
func (w *world) signUp(address string) app.SignedIn {
	w.t.Helper()
	in, err := w.accounts.SignUp(w.t.Context(), app.SignUpInput{
		Email: address, DisplayName: name, Password: password, ClientIP: netip.MustParseAddr("192.0.2.1"),
	})
	if err != nil {
		w.t.Fatalf("SignUp(%s) error = %v", address, err)
	}
	return in
}

func (w *world) logIn(address, pass string) (app.SignedIn, error) {
	w.t.Helper()
	return w.accounts.LogIn(w.t.Context(), app.LogInInput{Email: address, Password: pass, ClientIP: clientIP})
}

// signedIn reports whether a session token still identifies the user.
func (w *world) signedIn(token string, userID domain.ID) bool {
	w.t.Helper()
	s, err := w.accounts.SessionCaller(w.t.Context(), token)
	if errors.Is(err, app.ErrUnauthenticated) {
		return false
	}
	if err != nil {
		w.t.Fatalf("SessionCaller() error = %v", err)
	}
	if s.UserID != userID {
		w.t.Fatalf("SessionCaller() = user %v, want %v", s.UserID, userID)
	}
	return true
}

func wantCode(t *testing.T, err error, want *domain.Error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %s", err, want.Code)
	}
}

// waitOf is how long a rate-limit refusal asks the caller to wait.
func waitOf(t *testing.T, err error) time.Duration {
	t.Helper()
	limited, ok := errors.AsType[*app.RateLimitedError](err)
	if !ok {
		t.Fatalf("error = %v, want a rate-limit refusal", err)
	}
	if !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("a rate-limit refusal does not carry %s", domain.ErrRateLimited.Code)
	}
	return limited.Wait
}

func TestSignUp_CreatesTheUserAndSignsThemIn(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := "  Ana." + email() + " "

	in := w.signUp(address)

	if in.User.Email != strings.TrimSpace(address) {
		t.Errorf("Email = %q, want it trimmed and as typed", in.User.Email)
	}
	if in.User.DisplayName != name || in.User.Timezone != "America/Sao_Paulo" || in.User.MainCurrency.Code() != "BRL" ||
		in.User.SavingsTarget != (domain.SavingsTarget{Min: 2000, Max: 3000}) {
		t.Errorf("user = %+v, want the name and the seeded defaults", in.User)
	}
	if in.SessionToken == "" || !w.signedIn(in.SessionToken, in.User.ID) {
		t.Error("sign-up did not sign the user in")
	}
}

func TestSignUp_KeepsTheBrowserTimezone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)

	in, err := w.accounts.SignUp(t.Context(), app.SignUpInput{
		Email: email(), DisplayName: name, Password: password, Timezone: "America/Toronto", ClientIP: clientIP,
	})
	if err != nil {
		t.Fatalf("SignUp() error = %v", err)
	}
	if in.User.Timezone != "America/Toronto" {
		t.Errorf("Timezone = %q, want America/Toronto", in.User.Timezone)
	}
}

func TestSignUp_RefusesBadInput(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	taken := email()
	w.signUp(taken)

	tests := []struct {
		name string
		in   app.SignUpInput
		want *domain.Error
	}{
		{name: "an invalid email", in: app.SignUpInput{Email: "ana", DisplayName: name, Password: password}, want: domain.ErrEmailInvalid},
		{name: "a short password", in: app.SignUpInput{Email: email(), DisplayName: name, Password: "short"}, want: domain.ErrPasswordLength},
		{name: "no display name", in: app.SignUpInput{Email: email(), Password: password}, want: domain.ErrDisplayNameLength},
		{name: "an unknown timezone", in: app.SignUpInput{Email: email(), DisplayName: name, Password: password, Timezone: "Mars/Olympus"}, want: domain.ErrTimezoneUnknown},
		{name: "the server's local zone", in: app.SignUpInput{Email: email(), DisplayName: name, Password: password, Timezone: "Local"}, want: domain.ErrTimezoneUnknown},
		{name: "a taken email in another case", in: app.SignUpInput{Email: strings.ToUpper(taken), DisplayName: name, Password: password}, want: domain.ErrEmailTaken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.in.ClientIP = clientIP
			_, err := w.accounts.SignUp(t.Context(), tt.in)
			wantCode(t, err, tt.want)
		})
	}
}

func TestSignUp_ClosedByTheInstall(t *testing.T) {
	t.Parallel()
	w := newWorld(t, signUpDisabled)

	_, err := w.accounts.SignUp(t.Context(), app.SignUpInput{Email: email(), DisplayName: name, Password: password, ClientIP: clientIP})
	wantCode(t, err, domain.ErrSignUpDisabled)
}

func TestSignUp_LimitsAttemptsPerAddress(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	attempt := func(address string) error {
		_, err := w.accounts.SignUp(t.Context(), app.SignUpInput{Email: address, DisplayName: name, Password: password, ClientIP: clientIP})
		return err
	}

	for range 10 {
		wantCode(t, attempt("not an email"), domain.ErrEmailInvalid) // typos spend nothing
	}
	taken := email()
	if err := attempt(taken); err != nil {
		t.Fatal(err)
	}
	wantCode(t, attempt(taken), domain.ErrEmailTaken) // probing for an account does
	for i := range 3 {
		if err := attempt(email()); err != nil {
			t.Fatalf("sign-up %d of 5: %v", i+3, err)
		}
	}
	if wait := waitOf(t, attempt(email())); wait != 12*time.Minute {
		t.Errorf("wait = %v, want 12m", wait)
	}

	_, err := w.accounts.SignUp(t.Context(), app.SignUpInput{
		Email: email(), DisplayName: name, Password: password, ClientIP: netip.MustParseAddr("198.51.100.2"),
	})
	if err != nil {
		t.Errorf("another address was refused: %v", err)
	}
}

func TestLogIn_SignsInWithTheRightPassword(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := email()
	up := w.signUp(address)

	in, err := w.logIn(strings.ToUpper(address), password)
	if err != nil {
		t.Fatalf("LogIn() error = %v", err)
	}
	if in.User.ID != up.User.ID || in.SessionToken == up.SessionToken {
		t.Errorf("LogIn() = user %v, token reused %v; want the user and a new session", in.User.ID, in.SessionToken == up.SessionToken)
	}
	if !w.signedIn(in.SessionToken, up.User.ID) || !w.signedIn(up.SessionToken, up.User.ID) {
		t.Error("each sign-in keeps its own session")
	}
}

func TestLogIn_TellsNothingAboutWhichPartWasWrong(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := email()
	w.signUp(address)

	_, wrongPassword := w.logIn(address, other)
	_, unknownEmail := w.logIn(email(), password)
	_, notAnEmail := w.logIn("not an email", password)
	wantCode(t, wrongPassword, domain.ErrInvalidCredentials)
	wantCode(t, unknownEmail, domain.ErrInvalidCredentials)
	wantCode(t, notAnEmail, domain.ErrInvalidCredentials)
}

func TestLogIn_LocksAnAccountAfterFiveFailures(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address, bystander := email(), email()
	w.signUp(address)
	w.signUp(bystander)

	for range 5 {
		_, err := w.logIn(address, other)
		wantCode(t, err, domain.ErrInvalidCredentials)
	}
	_, err := w.logIn(address, password)
	if wait := waitOf(t, err); wait != 3*time.Minute {
		t.Errorf("wait = %v, want 3m (one failure refills every 3 minutes)", wait)
	}
	if _, err := w.logIn(bystander, password); err != nil {
		t.Errorf("another account was locked: %v", err)
	}

	w.clock.advance(3 * time.Minute)
	if _, err := w.logIn(address, password); err != nil {
		t.Errorf("after the wait the right password works again: %v", err)
	}
}

func TestLogIn_SuccessesSpendNoFailures(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := email()
	w.signUp(address)

	for range 8 {
		if _, err := w.logIn(address, password); err != nil {
			t.Fatalf("LogIn() error = %v", err)
		}
	}
}

func TestLogIn_LimitsAttemptsPerAddress(t *testing.T) {
	t.Parallel()
	w := newWorld(t)

	for range 20 {
		_, err := w.logIn(email(), password)
		wantCode(t, err, domain.ErrInvalidCredentials)
	}
	_, err := w.logIn(email(), password)
	if wait := waitOf(t, err); wait != 30*time.Second {
		t.Errorf("wait = %v, want 30s (one attempt refills every 30 seconds)", wait)
	}
}

func TestLogIn_RehashesAPasswordHashedWithOlderParameters(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := email()
	w.signUp(address)

	stronger := argon2id.Params{Memory: 128, Time: 2, Threads: 1}
	w2 := newWorld(t, hashingWith(stronger))
	if _, err := w2.logIn(address, password); err != nil {
		t.Fatalf("LogIn() error = %v", err)
	}

	// No door shows a hash, so the stored one is read through the port.
	_, hash, err := w.repos.Users.ByEmail(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=128,t=2,p=1$") {
		t.Errorf("stored hash = %q, want it redone with the stronger parameters", hash)
	}
	if _, err := w2.logIn(address, password); err != nil {
		t.Errorf("the rehashed password does not log in: %v", err)
	}
}

func TestSessionCaller_EndsAfterAMonthIdleOrThreeMonths(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	idle := w.signUp(email())
	busy := w.signUp(email())

	w.clock.advance(29 * day)
	if !w.signedIn(busy.SessionToken, busy.User.ID) {
		t.Fatal("a session used after 29 days ended")
	}
	w.clock.advance(day)
	if w.signedIn(idle.SessionToken, idle.User.ID) {
		t.Error("a session unused for 30 days is still valid")
	}
	if !w.signedIn(busy.SessionToken, busy.User.ID) {
		t.Fatal("a session used yesterday ended on day 30")
	}
	for _, step := range []time.Duration{29 * day, 29 * day} { // days 59 and 88
		w.clock.advance(step)
		if !w.signedIn(busy.SessionToken, busy.User.ID) {
			t.Fatalf("a session used every 29 days ended on day %v", w.clock.at.Sub(start)/day)
		}
	}
	w.clock.advance(2 * day) // day 90
	if w.signedIn(busy.SessionToken, busy.User.ID) {
		t.Error("a session is still valid 90 days after it began")
	}
}

func TestSessionCaller_RefusesWhatIsNotASession(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	in := w.signUp(email())
	tok, err := w.accounts.CreateToken(t.Context(), in.User.ID, "cli")
	if err != nil {
		t.Fatal(err)
	}

	for _, token := range []string{"", "garbage", in.SessionToken + "x", tok.Secret} {
		if _, err := w.accounts.SessionCaller(t.Context(), token); !errors.Is(err, app.ErrUnauthenticated) {
			t.Errorf("SessionCaller(%q) error = %v, want ErrUnauthenticated", token, err)
		}
	}
}

func TestLogOut_EndsOnlyThatSession(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := email()
	first := w.signUp(address)
	second, err := w.logIn(address, password)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.accounts.LogOut(t.Context(), first.SessionToken); err != nil {
		t.Fatalf("LogOut() error = %v", err)
	}
	if w.signedIn(first.SessionToken, first.User.ID) {
		t.Error("the session is still valid after log-out")
	}
	if !w.signedIn(second.SessionToken, first.User.ID) {
		t.Error("log-out ended another session")
	}
	if err := w.accounts.LogOut(t.Context(), first.SessionToken); err != nil {
		t.Errorf("logging out twice: %v", err)
	}
}

func TestChangePassword(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := email()
	here := w.signUp(address)
	elsewhere, err := w.logIn(address, password)
	if err != nil {
		t.Fatal(err)
	}
	session, err := w.accounts.SessionCaller(t.Context(), here.SessionToken)
	if err != nil {
		t.Fatal(err)
	}
	change := func(current, next string) error {
		return w.accounts.ChangePassword(t.Context(), here.User.ID, app.PasswordChange{SessionID: session.ID, Current: current, New: next})
	}

	wantCode(t, change(other, other), domain.ErrPasswordIncorrect)
	wantCode(t, change(password, "short"), domain.ErrPasswordLength)
	if err := change(password, other); err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}

	if !w.signedIn(here.SessionToken, here.User.ID) {
		t.Error("the session that changed the password ended")
	}
	if w.signedIn(elsewhere.SessionToken, here.User.ID) {
		t.Error("another session survived the password change")
	}
	if _, err := w.logIn(address, password); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Errorf("the old password: %v, want it refused", err)
	}
	if _, err := w.logIn(address, other); err != nil {
		t.Errorf("the new password: %v", err)
	}
}

func TestChangePassword_LimitsWrongGuesses(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	in := w.signUp(email())
	change := func(current string) error {
		return w.accounts.ChangePassword(t.Context(), in.User.ID, app.PasswordChange{Current: current, New: other})
	}

	for range 5 {
		wantCode(t, change(other), domain.ErrPasswordIncorrect)
	}
	waitOf(t, change(password))
}

func TestResetPassword(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := email()
	in := w.signUp(address)
	tok, err := w.accounts.CreateToken(t.Context(), in.User.ID, "cli")
	if err != nil {
		t.Fatal(err)
	}

	fresh, err := w.accounts.ResetPassword(t.Context(), strings.ToUpper(address))
	if err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	if err := domain.ValidatePassword(fresh); err != nil || fresh == password {
		t.Errorf("ResetPassword() = %q, want a new password that meets the policy", fresh)
	}
	if w.signedIn(in.SessionToken, in.User.ID) {
		t.Error("a session survived the reset")
	}
	if id, err := w.accounts.TokenCaller(t.Context(), tok.Secret); err != nil || id != in.User.ID {
		t.Errorf("TokenCaller() after a reset = %v, %v; tokens are kept", id, err)
	}
	if _, err := w.logIn(address, fresh); err != nil {
		t.Errorf("the reset password does not log in: %v", err)
	}

	_, err = w.accounts.ResetPassword(t.Context(), email())
	wantCode(t, err, domain.ErrUserNotFound)
}

func TestCreateToken_ThenUseIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	in := w.signUp(email())

	created, err := w.accounts.CreateToken(t.Context(), in.User.ID, "Claude Code")
	if err != nil {
		t.Fatalf("CreateToken() error = %v", err)
	}
	if !domain.IsAccessToken(created.Secret) || created.Token.Name != "Claude Code" || !created.Token.CreatedAt.Equal(start) ||
		created.Token.LastUsedAt != nil {
		t.Errorf("CreateToken() = %+v, want a named, unused token", created)
	}

	w.clock.advance(time.Hour)
	if id, err := w.accounts.TokenCaller(t.Context(), created.Secret); err != nil || id != in.User.ID {
		t.Fatalf("TokenCaller() = %v, %v; want the user", id, err)
	}
	list, err := w.accounts.ListTokens(t.Context(), in.User.ID)
	if err != nil || len(list) != 1 || list[0].ID != created.Token.ID {
		t.Fatalf("ListTokens() = %+v, %v; want the token", list, err)
	}
	if used := list[0].LastUsedAt; used == nil || !used.Equal(start.Add(time.Hour)) {
		t.Errorf("LastUsedAt = %v, want an hour after creation", used)
	}
}

func TestRevokeToken(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	in := w.signUp(email())
	created, err := w.accounts.CreateToken(t.Context(), in.User.ID, "cli")
	if err != nil {
		t.Fatal(err)
	}

	stranger := w.signUp(email())
	wantCode(t, w.accounts.RevokeToken(t.Context(), stranger.User.ID, created.Token.ID), domain.ErrTokenNotFound)
	if err := w.accounts.RevokeToken(t.Context(), in.User.ID, created.Token.ID); err != nil {
		t.Fatalf("RevokeToken() error = %v", err)
	}
	if _, err := w.accounts.TokenCaller(t.Context(), created.Secret); !errors.Is(err, app.ErrUnauthenticated) {
		t.Errorf("a revoked token: %v, want ErrUnauthenticated", err)
	}
	wantCode(t, w.accounts.RevokeToken(t.Context(), in.User.ID, created.Token.ID), domain.ErrTokenNotFound)
}

func TestTokenCaller_RefusesWhatIsNotAToken(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	in := w.signUp(email())

	for _, token := range []string{"", "hm_pat_", "hm_pat_unknown", in.SessionToken} {
		if _, err := w.accounts.TokenCaller(t.Context(), token); !errors.Is(err, app.ErrUnauthenticated) {
			t.Errorf("TokenCaller(%q) error = %v, want ErrUnauthenticated", token, err)
		}
	}
}

func TestCreateToken_RefusesBadNamesAndFloods(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	in := w.signUp(email())

	_, err := w.accounts.CreateToken(t.Context(), in.User.ID, "")
	wantCode(t, err, domain.ErrTokenNameLength)
	for i := range 10 {
		if _, err := w.accounts.CreateToken(t.Context(), in.User.ID, "cli"); err != nil {
			t.Fatalf("token %d of 10: %v", i+1, err)
		}
	}
	_, err = w.accounts.CreateToken(t.Context(), in.User.ID, "cli")
	if wait := waitOf(t, err); wait != 6*time.Minute {
		t.Errorf("wait = %v, want 6m", wait)
	}
}

func TestUpdateSettings(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	in := w.signUp(email())
	text := func(s string) *string { return &s }
	w.clock.at = time.Date(2026, time.November, 16, 1, 30, 0, 0, time.UTC) // still the 15th in São Paulo

	got, err := w.accounts.UpdateSettings(t.Context(), in.User.ID, app.SettingsChange{
		DisplayName: text("Ana S."), Timezone: text("Europe/Lisbon"), MainCurrency: text("usd"),
		SavingsTargetMin: text("15"), SavingsTargetMax: text("27.5"),
	})
	if err != nil {
		t.Fatalf("UpdateSettings() error = %v", err)
	}
	want := domain.SavingsTarget{Min: 1500, Max: 2750}
	if got.DisplayName != "Ana S." || got.Timezone != "Europe/Lisbon" || got.MainCurrency.Code() != "USD" || got.SavingsTarget != want {
		t.Errorf("UpdateSettings() = %+v", got)
	}
	if got.Today.String() != "2026-11-16" {
		t.Errorf("UpdateSettings() today = %v, want 2026-11-16 in the new timezone", got.Today)
	}
	me, err := w.accounts.Me(t.Context(), in.User.ID)
	if err != nil || me != got {
		t.Errorf("Me() = %+v, %v; want the saved settings", me, err)
	}

	only, err := w.accounts.UpdateSettings(t.Context(), in.User.ID, app.SettingsChange{SavingsTargetMax: text("40")})
	if err != nil || only.SavingsTarget != (domain.SavingsTarget{Min: 1500, Max: 4000}) || only.Timezone != "Europe/Lisbon" {
		t.Errorf("a change of one field = %+v, %v; want the others kept", only, err)
	}
}

func TestUpdateSettings_RefusesBadValues(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	in := w.signUp(email())
	text := func(s string) *string { return &s }

	tests := []struct {
		name   string
		change app.SettingsChange
		want   *domain.Error
	}{
		{name: "an empty display name", change: app.SettingsChange{DisplayName: text("")}, want: domain.ErrDisplayNameLength},
		{name: "an unknown timezone", change: app.SettingsChange{Timezone: text("Atlantis/Capital")}, want: domain.ErrTimezoneUnknown},
		{name: "an empty timezone", change: app.SettingsChange{Timezone: text("")}, want: domain.ErrTimezoneUnknown},
		{name: "an unknown currency", change: app.SettingsChange{MainCurrency: text("ZZZ")}, want: domain.ErrUnknownCurrency},
		{name: "a percent that does not parse", change: app.SettingsChange{SavingsTargetMin: text("20%")}, want: domain.ErrInvalidPercent},
		{name: "min above max", change: app.SettingsChange{SavingsTargetMin: text("35")}, want: domain.ErrSavingsTargetOutOfOrder},
		{name: "max above 100%", change: app.SettingsChange{SavingsTargetMax: text("101")}, want: domain.ErrSavingsTargetOutOfOrder},
	}
	t.Run("refusals", func(t *testing.T) { // the group ends after every parallel refusal
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				_, err := w.accounts.UpdateSettings(t.Context(), in.User.ID, tt.change)
				wantCode(t, err, tt.want)
			})
		}
	})
	me, err := w.accounts.Me(t.Context(), in.User.ID)
	if err != nil || me.User != in.User {
		t.Errorf("after refusals Me() = %+v, %v; want nothing changed", me, err)
	}
}

func TestLogIn_ConcurrentGuessesStillStopAtFive(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := email()
	w.signUp(address)

	const guesses = 15
	results := make(chan error, guesses)
	for range guesses {
		go func() {
			_, err := w.logIn(address, other)
			results <- err
		}()
	}
	wrong, limited := 0, 0
	for range guesses {
		err := <-results
		switch {
		case errors.Is(err, domain.ErrInvalidCredentials):
			wrong++
		case errors.Is(err, domain.ErrRateLimited):
			limited++
		default:
			t.Errorf("a guess returned %v", err)
		}
	}
	if wrong != 5 || limited != guesses-5 {
		t.Errorf("%d guesses were checked and %d refused; want 5 checked, %d refused", wrong, limited, guesses-5)
	}
}

func TestLogIn_ASuccessGivesItsAttemptBack(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := email()
	w.signUp(address)

	for range 4 {
		_, err := w.logIn(address, other)
		wantCode(t, err, domain.ErrInvalidCredentials)
	}
	if _, err := w.logIn(address, password); err != nil {
		t.Fatalf("the right password after four failures: %v", err)
	}
	_, err := w.logIn(address, other)
	wantCode(t, err, domain.ErrInvalidCredentials) // the fifth failure still fits
	_, err = w.logIn(address, other)
	waitOf(t, err)
}

func TestSignUp_CountsAnIPv6NetworkAsOneAddress(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	signUpFrom := func(ip string) error {
		_, err := w.accounts.SignUp(t.Context(), app.SignUpInput{
			Email: email(), DisplayName: name, Password: password, ClientIP: netip.MustParseAddr(ip),
		})
		return err
	}

	for i := range 5 {
		if err := signUpFrom("2001:db8:0:1::" + strconv.Itoa(i+1)); err != nil {
			t.Fatalf("sign-up %d from one /64: %v", i+1, err)
		}
	}
	waitOf(t, signUpFrom("2001:db8:0:1:ffff::1"))
	if err := signUpFrom("2001:db8:0:2::1"); err != nil {
		t.Errorf("another /64 was refused: %v", err)
	}
}

func TestLogIn_AStoredHashItCannotReadIsTheServersFault(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	address := email()
	in := w.signUp(address)
	if err := w.repos.Users.SetPasswordHash(t.Context(), in.User.ID, "$argon2id$damaged"); err != nil {
		t.Fatal(err)
	}

	_, err := w.logIn(address, password)
	if !errors.Is(err, port.ErrCorrupt) {
		t.Errorf("LogIn() over a damaged hash = %v, want port.ErrCorrupt", err)
	}
}
