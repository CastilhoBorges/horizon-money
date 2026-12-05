package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// ErrUnauthenticated means a session or token proves no identity: it is unknown, revoked or expired. The
// doors answer it as "sign in again", never as a broken rule.
var ErrUnauthenticated = errors.New("app: no valid credential")

// AccountsConfig is what the account use cases need beyond the store and the clock.
type AccountsConfig struct {
	Passwords     port.Passwords
	Limiter       port.RateLimiter
	SignUpEnabled bool
}

// Accounts are the use cases of accounts: sign-up, log-in, sessions, settings, passwords and personal
// access tokens (accounts API design §6 and §7).
type Accounts struct {
	core
	cfg   AccountsConfig
	dummy *dummyHash
}

// dummyHash is a hash no password matches, verified when an email has no account, so log-in takes as
// long either way.
type dummyHash struct {
	once sync.Once
	hash string
	err  error
}

// RateLimitedError refuses a request over a rate limit and says how long to wait. It carries the
// auth.rate_limited code.
type RateLimitedError struct{ Wait time.Duration }

func (e *RateLimitedError) Error() string { return domain.ErrRateLimited.Code }

// Unwrap gives the domain code, so the doors map it like any other rule.
func (e *RateLimitedError) Unwrap() error { return domain.ErrRateLimited }

// SignUpInput creates an account. An empty Timezone keeps the default.
type SignUpInput struct {
	Email       string
	DisplayName string
	Password    string
	Timezone    string
	ClientIP    netip.Addr
}

// LogInInput signs in with an email and a password.
type LogInInput struct {
	Email    string
	Password string
	ClientIP netip.Addr
}

// SignedIn is a user with a new session. SessionToken is the only copy of the session's secret.
type SignedIn struct {
	User         domain.User
	SessionToken string
}

// SettingsChange edits a user's settings. A nil field stays as it is. The savings bounds are percent
// text such as "27.50".
type SettingsChange struct {
	DisplayName      *string
	Timezone         *string
	MainCurrency     *string
	SavingsTargetMin *string
	SavingsTargetMax *string
}

// PasswordChange replaces a signed-in user's password. SessionID is the session making the change,
// which stays signed in while every other one ends.
type PasswordChange struct {
	SessionID domain.ID
	Current   string
	New       string
}

// NewToken is a created personal access token. Secret is shown once and never kept.
type NewToken struct {
	Token  domain.AccessToken
	Secret string
}

// Rate-limit keys, one prefix per limit.
const (
	keySignUpIP        = "signup-ip:"
	keyLogInIP         = "login-ip:"
	keyLogInAccount    = "login-account:"
	keyPasswordAccount = "password-account:"
	keyTokenAccount    = "token-account:"
)

// SignUp creates an account with a password and signs it in.
func (s *Accounts) SignUp(ctx context.Context, in SignUpInput) (SignedIn, error) {
	out, err := s.signUp(ctx, in)
	if err == nil {
		s.log.InfoContext(ctx, "accounts.sign_up.done", "user_id", out.User.ID.String())
	}
	return out, s.finish(ctx, "accounts.sign_up", err)
}

func (s *Accounts) signUp(ctx context.Context, in SignUpInput) (SignedIn, error) {
	if !s.cfg.SignUpEnabled {
		return SignedIn{}, domain.ErrSignUpDisabled
	}
	email, err := domain.NormalizeEmail(in.Email)
	if err != nil {
		return SignedIn{}, err
	}
	if err := domain.ValidateDisplayName(in.DisplayName); err != nil {
		return SignedIn{}, err
	}
	if err := domain.ValidatePassword(in.Password); err != nil {
		return SignedIn{}, err
	}
	if in.Timezone != "" {
		if err := validTimezone(in.Timezone); err != nil {
			return SignedIn{}, err
		}
	}
	if err := s.allow(keySignUpIP+network(in.ClientIP), domain.SignUpLimit); err != nil {
		return SignedIn{}, err
	}
	hash, err := s.cfg.Passwords.Hash(ctx, in.Password)
	if err != nil {
		return SignedIn{}, fmt.Errorf("hash the password: %w", err)
	}

	var out SignedIn
	err = s.store.InTx(ctx, func(r port.Repositories) error {
		u, err := r.Users.Create(ctx, port.NewUser{Email: email, DisplayName: in.DisplayName, PasswordHash: hash})
		if err != nil {
			return err
		}
		if in.Timezone != "" {
			u.Timezone = in.Timezone
			if err := r.Users.UpdateSettings(ctx, u); err != nil {
				return err
			}
		}
		token, err := s.startSession(ctx, r, u.ID)
		out = SignedIn{User: u, SessionToken: token}
		return err
	})
	return out, err
}

// LogIn signs in with an email and a password. Whatever was wrong, the refusal is
// auth.invalid_credentials, so it never tells whether the email has an account.
func (s *Accounts) LogIn(ctx context.Context, in LogInInput) (SignedIn, error) {
	out, err := s.logIn(ctx, in)
	if err == nil {
		s.log.InfoContext(ctx, "accounts.log_in.done", "user_id", out.User.ID.String())
	}
	return out, s.finish(ctx, "accounts.log_in", err)
}

func (s *Accounts) logIn(ctx context.Context, in LogInInput) (SignedIn, error) {
	if err := s.allow(keyLogInIP+network(in.ClientIP), domain.LogInLimit); err != nil {
		return SignedIn{}, err
	}
	email, err := domain.NormalizeEmail(in.Email)
	if err != nil {
		return SignedIn{}, domain.ErrInvalidCredentials
	}
	// The attempt is spent before the slow check and given back when the password is right, so
	// concurrent guesses cannot all slip past an empty budget, and successes never count.
	account := keyLogInAccount + strings.ToLower(email)
	if err := s.allow(account, domain.LogInFailureLimit); err != nil {
		return SignedIn{}, err
	}

	u, hash, err := s.repos().Users.ByEmail(ctx, email)
	if err != nil && !errors.Is(err, port.ErrNotFound) {
		s.cfg.Limiter.Refund(account, domain.LogInFailureLimit)
		return SignedIn{}, fmt.Errorf("find the account: %w", err)
	}
	match, rehash, err := s.verify(ctx, u.ID, hash, in.Password)
	if err != nil || match {
		s.cfg.Limiter.Refund(account, domain.LogInFailureLimit)
	}
	if err != nil {
		return SignedIn{}, err
	}
	if !match {
		return SignedIn{}, domain.ErrInvalidCredentials
	}
	if rehash {
		s.rehash(ctx, u.ID, in.Password)
	}

	var out SignedIn
	err = s.store.InTx(ctx, func(r port.Repositories) error {
		now := s.clock.Now()
		if err := r.Sessions.DeleteExpired(ctx, u.ID, now.Add(-domain.SessionIdleLimit), now.Add(-domain.SessionLifetime)); err != nil {
			return err
		}
		token, err := s.startSession(ctx, r, u.ID)
		out = SignedIn{User: u, SessionToken: token}
		return err
	})
	return out, err
}

// verify checks password against the user's hash. An empty hash (no account, or an account without a
// password) is checked against a dummy hash, so every failure costs the same time. A stored hash the
// hasher cannot read is damaged data: it is logged here and answered as the server's fault.
func (s *Accounts) verify(ctx context.Context, userID domain.ID, hash, password string) (match, rehash bool, err error) {
	if hash == "" {
		dummy, err := s.dummyHash(ctx)
		if err != nil {
			return false, false, err
		}
		_, _, err = s.cfg.Passwords.Verify(ctx, dummy, password)
		return false, false, err
	}
	match, rehash, err = s.cfg.Passwords.Verify(ctx, hash, password)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false, false, err // the caller went away while waiting for a hashing slot
	}
	if err != nil {
		s.log.ErrorContext(ctx, "accounts.password.unreadable", "user_id", userID.String(), "error", err)
		return false, false, fmt.Errorf("%w: password hash", port.ErrCorrupt)
	}
	return match, rehash, nil
}

// network is the rate-limit key of a client address. An IPv6 client counts by its /64, which one host
// usually holds whole, so rotating addresses inside it buys no new budget.
func network(addr netip.Addr) string {
	if addr.Is6() && !addr.Is4In6() {
		prefix, _ := addr.Prefix(64)
		return prefix.String()
	}
	return addr.Unmap().String()
}

func (s *Accounts) dummyHash(ctx context.Context) (string, error) {
	s.dummy.once.Do(func() {
		s.dummy.hash, s.dummy.err = s.cfg.Passwords.Hash(context.WithoutCancel(ctx), rand.Text())
	})
	if s.dummy.err != nil {
		return "", fmt.Errorf("make the dummy hash: %w", s.dummy.err)
	}
	return s.dummy.hash, nil
}

// rehash redoes a password hash made with older parameters. Log-in goes on if it fails; the failure is
// logged and the next log-in tries again.
func (s *Accounts) rehash(ctx context.Context, userID domain.ID, password string) {
	hash, err := s.cfg.Passwords.Hash(ctx, password)
	if err == nil {
		err = s.repos().Users.SetPasswordHash(ctx, userID, hash)
	}
	if err != nil {
		s.log.ErrorContext(ctx, "accounts.log_in.rehash_failed", "user_id", userID.String(), "error", err)
	}
}

// startSession stores a new session for the user and returns its token.
func (s *Accounts) startSession(ctx context.Context, r port.Repositories, userID domain.ID) (string, error) {
	token := rand.Text()
	if _, err := r.Sessions.Create(ctx, userID, domain.TokenHash(token), s.clock.Now()); err != nil {
		return "", err
	}
	return token, nil
}

// LogOut ends the session with that token. Ending an unknown session changes nothing.
func (s *Accounts) LogOut(ctx context.Context, token string) error {
	if err := s.repos().Sessions.Delete(ctx, domain.TokenHash(token)); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "accounts.log_out.done")
	return nil
}

// SessionCaller is the session a token proves, while it is valid. It records the session's use at most
// once per domain.SessionRefresh.
func (s *Accounts) SessionCaller(ctx context.Context, token string) (domain.Session, error) {
	if token == "" {
		return domain.Session{}, ErrUnauthenticated
	}
	session, err := s.repos().Sessions.ByTokenHash(ctx, domain.TokenHash(token))
	if errors.Is(err, port.ErrNotFound) {
		return domain.Session{}, ErrUnauthenticated
	}
	if err != nil {
		return domain.Session{}, err
	}
	now := s.clock.Now()
	if !session.ActiveAt(now) {
		return domain.Session{}, ErrUnauthenticated
	}
	if session.StaleAt(now) {
		if err := s.repos().Sessions.Touch(ctx, session.ID, now); err != nil {
			return domain.Session{}, err
		}
		session.LastSeenAt = now
	}
	return session, nil
}

// TokenCaller is the user a personal access token belongs to. It records the token's use at most once
// per domain.TokenRefresh.
func (s *Accounts) TokenCaller(ctx context.Context, token string) (domain.ID, error) {
	if !domain.IsAccessToken(token) {
		return domain.ID{}, ErrUnauthenticated
	}
	stored, err := s.repos().AccessTokens.ByTokenHash(ctx, domain.TokenHash(token))
	if errors.Is(err, port.ErrNotFound) {
		return domain.ID{}, ErrUnauthenticated
	}
	if err != nil {
		return domain.ID{}, err
	}
	if now := s.clock.Now(); stored.StaleAt(now) {
		if err := s.repos().AccessTokens.Touch(ctx, stored.ID, now); err != nil {
			return domain.ID{}, err
		}
	}
	return stored.UserID, nil
}

// Profile is the caller with their settings and their current date, which decides where the forecast
// starts (§4.2). A client's own clock or timezone may not match it.
type Profile struct {
	domain.User
	Today domain.Date
}

// Me is the caller's profile.
func (s *Accounts) Me(ctx context.Context, userID domain.ID) (Profile, error) {
	today, u, err := s.today(ctx, userID)
	if err != nil {
		return Profile{}, notFound(err, domain.ErrUserNotFound)
	}
	return Profile{User: u, Today: today}, nil
}

// UpdateSettings edits the caller's display name, timezone, main currency and savings band, and returns
// the profile with today in the new timezone.
func (s *Accounts) UpdateSettings(ctx context.Context, userID domain.ID, change SettingsChange) (Profile, error) {
	p, err := s.updateSettings(ctx, userID, change)
	if err == nil {
		s.log.InfoContext(ctx, "accounts.update_settings.done", "user_id", userID.String())
	}
	return p, s.finish(ctx, "accounts.update_settings", err)
}

func (s *Accounts) updateSettings(ctx context.Context, userID domain.ID, change SettingsChange) (Profile, error) {
	u, err := s.repos().Users.Get(ctx, userID)
	if err != nil {
		return Profile{}, notFound(err, domain.ErrUserNotFound)
	}
	if u, err = applyProfile(u, change); err != nil {
		return Profile{}, err
	}
	if u.SavingsTarget, err = applyBand(u.SavingsTarget, change); err != nil {
		return Profile{}, err
	}
	if err := s.repos().Users.UpdateSettings(ctx, u); err != nil {
		return Profile{}, notFound(err, domain.ErrUserNotFound)
	}
	today, err := s.todayOf(ctx, u)
	if err != nil {
		return Profile{}, err
	}
	return Profile{User: u, Today: today}, nil
}

// applyProfile applies the display name, timezone and main currency a change names.
func applyProfile(u domain.User, change SettingsChange) (domain.User, error) {
	if change.DisplayName != nil {
		if err := domain.ValidateDisplayName(*change.DisplayName); err != nil {
			return domain.User{}, err
		}
		u.DisplayName = *change.DisplayName
	}
	if change.Timezone != nil {
		if err := validTimezone(*change.Timezone); err != nil {
			return domain.User{}, err
		}
		u.Timezone = *change.Timezone
	}
	if change.MainCurrency != nil {
		c, err := domain.ParseCurrency(*change.MainCurrency)
		if err != nil {
			return domain.User{}, err
		}
		u.MainCurrency = c
	}
	return u, nil
}

// applyBand applies the savings bounds a change names and checks the band that results.
func applyBand(band domain.SavingsTarget, change SettingsChange) (domain.SavingsTarget, error) {
	var err error
	if change.SavingsTargetMin != nil {
		if band.Min, err = domain.ParsePercent(*change.SavingsTargetMin); err != nil {
			return domain.SavingsTarget{}, err
		}
	}
	if change.SavingsTargetMax != nil {
		if band.Max, err = domain.ParsePercent(*change.SavingsTargetMax); err != nil {
			return domain.SavingsTarget{}, err
		}
	}
	return band, band.Validate()
}

// validTimezone accepts an IANA name the server knows, never the server's own Local zone.
func validTimezone(name string) error {
	if name == "" || name == "Local" {
		return domain.ErrTimezoneUnknown
	}
	if _, err := time.LoadLocation(name); err != nil {
		return domain.ErrTimezoneUnknown
	}
	return nil
}

// ChangePassword replaces the caller's password after checking the current one, and ends every other
// session of theirs.
func (s *Accounts) ChangePassword(ctx context.Context, userID domain.ID, change PasswordChange) error {
	err := s.changePassword(ctx, userID, change)
	if err == nil {
		s.log.InfoContext(ctx, "accounts.change_password.done", "user_id", userID.String())
	}
	return s.finish(ctx, "accounts.change_password", err)
}

func (s *Accounts) changePassword(ctx context.Context, userID domain.ID, change PasswordChange) error {
	if err := domain.ValidatePassword(change.New); err != nil {
		return err
	}
	account := keyPasswordAccount + userID.String()
	if err := s.allow(account, domain.PasswordFailureLimit); err != nil {
		return err
	}
	hash, err := s.repos().Users.PasswordHash(ctx, userID)
	if err != nil {
		s.cfg.Limiter.Refund(account, domain.PasswordFailureLimit)
		return notFound(err, domain.ErrUserNotFound)
	}
	match, _, err := s.verify(ctx, userID, hash, change.Current)
	if err != nil || match {
		s.cfg.Limiter.Refund(account, domain.PasswordFailureLimit)
	}
	if err != nil {
		return err
	}
	if !match {
		return domain.ErrPasswordIncorrect
	}
	return s.setPassword(ctx, userID, change.New, change.SessionID)
}

// ResetPassword gives the account with that email a new random password and ends all its sessions. Its
// personal access tokens are kept. It is for the operator's command line only: the result is the new
// password, shown once.
func (s *Accounts) ResetPassword(ctx context.Context, email string) (string, error) {
	password, userID, err := s.resetPassword(ctx, email)
	if err == nil {
		s.log.InfoContext(ctx, "accounts.reset_password.done", "user_id", userID.String())
	}
	return password, s.finish(ctx, "accounts.reset_password", err)
}

func (s *Accounts) resetPassword(ctx context.Context, email string) (string, domain.ID, error) {
	email, err := domain.NormalizeEmail(email)
	if err != nil {
		return "", domain.ID{}, err
	}
	u, _, err := s.repos().Users.ByEmail(ctx, email)
	if err != nil {
		return "", domain.ID{}, notFound(err, domain.ErrUserNotFound)
	}
	password := rand.Text()
	return password, u.ID, s.setPassword(ctx, u.ID, password, domain.ID{})
}

// setPassword stores the hash of a new password and ends every session of the user but keep.
func (s *Accounts) setPassword(ctx context.Context, userID domain.ID, password string, keep domain.ID) error {
	hash, err := s.cfg.Passwords.Hash(ctx, password)
	if err != nil {
		return fmt.Errorf("hash the password: %w", err)
	}
	return s.store.InTx(ctx, func(r port.Repositories) error {
		if err := r.Users.SetPasswordHash(ctx, userID, hash); err != nil {
			return notFound(err, domain.ErrUserNotFound)
		}
		return r.Sessions.DeleteForUser(ctx, userID, keep)
	})
}

// CreateToken makes a named personal access token. Its secret is in the result only.
func (s *Accounts) CreateToken(ctx context.Context, userID domain.ID, name string) (NewToken, error) {
	out, err := s.createToken(ctx, userID, name)
	if err == nil {
		s.log.InfoContext(ctx, "accounts.create_token.done", "user_id", userID.String(), "token_id", out.Token.ID.String())
	}
	return out, s.finish(ctx, "accounts.create_token", err)
}

func (s *Accounts) createToken(ctx context.Context, userID domain.ID, name string) (NewToken, error) {
	if err := domain.ValidateTokenName(name); err != nil {
		return NewToken{}, err
	}
	if err := s.allow(keyTokenAccount+userID.String(), domain.TokenCreationLimit); err != nil {
		return NewToken{}, err
	}
	secret := domain.AccessTokenPrefix + rand.Text()
	token, err := s.repos().AccessTokens.Create(ctx, userID, name, domain.TokenHash(secret), s.clock.Now())
	if err != nil {
		return NewToken{}, notFound(err, domain.ErrUserNotFound)
	}
	return NewToken{Token: token, Secret: secret}, nil
}

// ListTokens lists the caller's personal access tokens, oldest first.
func (s *Accounts) ListTokens(ctx context.Context, userID domain.ID) ([]domain.AccessToken, error) {
	return s.repos().AccessTokens.List(ctx, userID)
}

// RevokeToken deletes one of the caller's personal access tokens.
func (s *Accounts) RevokeToken(ctx context.Context, userID, tokenID domain.ID) error {
	err := notFound(s.repos().AccessTokens.Delete(ctx, userID, tokenID), domain.ErrTokenNotFound)
	if err == nil {
		s.log.InfoContext(ctx, "accounts.revoke_token.done", "user_id", userID.String(), "token_id", tokenID.String())
	}
	return s.finish(ctx, "accounts.revoke_token", err)
}

// allow spends one event of a rate-limit budget, or refuses with how long to wait.
func (s *Accounts) allow(key string, limit domain.RateLimit) error {
	if ok, wait := s.cfg.Limiter.Allow(key, limit); !ok {
		return &RateLimitedError{Wait: wait}
	}
	return nil
}
