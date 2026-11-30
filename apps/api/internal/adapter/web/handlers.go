package web

import (
	"net/http"
	"strings"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// Form field names the handlers read and show back.
const (
	fieldName      = "name"
	fieldEmail     = "email"
	fieldPassword  = "password"
	fieldTimezone  = "timezone"
	fieldCurrency  = "currency"
	fieldBalance   = "balance"
	fieldNext      = "next"
	fieldTokenName = "token_name"
	fieldNegative  = "negative"
)

func (p *Pages) signUpForm(rq *request) {
	p.signedOut(rq, func() {
		status := http.StatusOK
		if !p.d.SignUpEnabled {
			status = http.StatusForbidden
		}
		p.show(rq, pageSignUp, status, view{SignUpClosed: !p.d.SignUpEnabled})
	})
}

func (p *Pages) signUp(rq *request) {
	p.signedOut(rq, func() {
		form := map[string]string{fieldName: rq.r.PostFormValue(fieldName), fieldEmail: rq.r.PostFormValue(fieldEmail)}
		in, err := p.d.Accounts.SignUp(rq.r.Context(), app.SignUpInput{
			Email:       form[fieldEmail],
			DisplayName: form[fieldName],
			Password:    rq.r.PostFormValue(fieldPassword),
			Timezone:    rq.r.PostFormValue(fieldTimezone),
			ClientIP:    httpapi.ClientIP(rq.r, p.d.TrustedProxies),
		})
		if err != nil {
			m, fields, status := refusal(rq.w, err)
			p.show(rq, pageSignUp, status, view{
				Errors: []message{m}, Fields: fields, Form: form, SignUpClosed: !p.d.SignUpEnabled,
			})
			return
		}
		p.d.Cookie.Set(rq.w, in.SessionToken)
		redirect(rq, "/onboarding")
	})
}

func (p *Pages) logInForm(rq *request) {
	p.signedOut(rq, func() {
		p.show(rq, pageLogIn, http.StatusOK, view{Next: nextOf(rq.r.URL.Query().Get(fieldNext)), SignUpClosed: !p.d.SignUpEnabled})
	})
}

func (p *Pages) logIn(rq *request) {
	p.signedOut(rq, func() {
		email, next := rq.r.PostFormValue(fieldEmail), nextOf(rq.r.PostFormValue(fieldNext))
		in, err := p.d.Accounts.LogIn(rq.r.Context(), app.LogInInput{
			Email:    email,
			Password: rq.r.PostFormValue(fieldPassword),
			ClientIP: httpapi.ClientIP(rq.r, p.d.TrustedProxies),
		})
		if err != nil {
			m, _, status := refusal(rq.w, err)
			p.show(rq, pageLogIn, status, view{
				Errors: []message{m}, Form: map[string]string{fieldEmail: email}, Next: next, SignUpClosed: !p.d.SignUpEnabled,
			})
			return
		}
		p.d.Cookie.Set(rq.w, in.SessionToken)
		if next == "" {
			next = "/"
		}
		redirect(rq, next)
	})
}

// nextOf keeps next only when it is a path on this server.
func nextOf(next string) string {
	if localPath(next) {
		return next
	}
	return ""
}

func (p *Pages) logOut(rq *request) {
	if token := p.d.Cookie.Read(rq.r); token != "" {
		if err := p.d.Accounts.LogOut(rq.r.Context(), token); err != nil {
			p.fail(rq, true)
			return
		}
	}
	p.d.Cookie.Clear(rq.w)
	redirect(rq, "/login")
}

func (p *Pages) onboardingForm(rq *request) {
	p.signedIn(rq, func(s domain.Session) {
		workspaces, err := p.d.Workspaces.List(rq.r.Context(), s.UserID, false)
		switch {
		case err != nil:
			p.fail(rq, true)
		case len(workspaces) > 0:
			redirect(rq, "/connect")
		default:
			p.show(rq, pageOnboarding, http.StatusOK, view{
				SignedIn: true, Currencies: currencies, Form: map[string]string{fieldCurrency: currencies[0]},
			})
		}
	})
}

// onboard creates the first workspace: D0 is today in the user's timezone (§4.13b). The balance is read
// the way the page's language writes numbers; anything else is the use case's to judge.
func (p *Pages) onboard(rq *request) {
	p.signedIn(rq, func(s domain.Session) {
		form := map[string]string{
			fieldName:     rq.r.PostFormValue(fieldName),
			fieldCurrency: rq.r.PostFormValue(fieldCurrency),
			fieldBalance:  rq.r.PostFormValue(fieldBalance),
			fieldNegative: rq.r.PostFormValue(fieldNegative),
		}
		retry := func(err error) {
			m, fields, status := refusal(rq.w, err)
			p.show(rq, pageOnboarding, status, view{
				SignedIn: true, Currencies: currencies, Errors: []message{m}, Fields: fields, Form: form,
			})
		}
		balance, ok := decimalText(form[fieldBalance], rq.l)
		if !ok {
			retry(domain.ErrInvalidAmount)
			return
		}
		if form[fieldNegative] != "" && !strings.HasPrefix(balance, "-") {
			balance = "-" + balance // the box is for keypads without a minus key
		}
		_, err := p.d.Workspaces.Create(rq.r.Context(), s.UserID, app.NewWorkspaceInput{
			Name: form[fieldName], Currency: form[fieldCurrency], InitialBalance: balance,
		})
		if err != nil {
			retry(err)
			return
		}
		redirect(rq, "/connect")
	})
}

func (p *Pages) connect(rq *request) {
	p.signedIn(rq, func(s domain.Session) {
		tokens, err := p.d.Accounts.ListTokens(rq.r.Context(), s.UserID)
		if err != nil {
			p.fail(rq, true)
			return
		}
		v := p.connectView(rq.l)
		v.TokensLoaded = true
		for _, t := range tokens {
			v.Tokens = append(v.Tokens, tokenView{ID: t.ID.String(), Name: t.Name, Created: t.CreatedAt, LastUsed: t.LastUsedAt})
		}
		p.show(rq, pageConnect, http.StatusOK, v)
	})
}

// createToken shows the new token once, on this response only: never in a URL, never cached. The page
// that shows it leaves the token list out, so this handler calls one use case; the list is one click
// away.
func (p *Pages) createToken(rq *request) {
	p.signedIn(rq, func(s domain.Session) {
		name := rq.r.PostFormValue(fieldName)
		created, err := p.d.Accounts.CreateToken(rq.r.Context(), s.UserID, name)
		v := p.connectView(rq.l)
		if err != nil {
			m, fields, status := refusal(rq.w, err)
			v.Errors, v.Fields, v.Form = []message{m}, fields, map[string]string{fieldTokenName: name}
			p.show(rq, pageConnect, status, v)
			return
		}
		v.NewToken = &tokenView{ID: created.Token.ID.String(), Name: created.Token.Name, Secret: created.Secret, Created: created.Token.CreatedAt}
		p.show(rq, pageConnect, http.StatusOK, v)
	})
}

// revokeToken deletes a token and goes back to the list, which shows what is left. A token that is
// already gone, or a malformed id, changes nothing: the list shows the truth either way. The use case
// logs a refusal it makes; a malformed id never reaches it.
func (p *Pages) revokeToken(rq *request) {
	p.signedIn(rq, func(s domain.Session) {
		id, err := domain.ParseID(rq.r.PathValue("id"))
		if err == nil {
			err = p.d.Accounts.RevokeToken(rq.r.Context(), s.UserID, id)
		}
		if err != nil && httpapi.StatusOf(err) >= http.StatusInternalServerError {
			p.fail(rq, true)
			return
		}
		redirect(rq, "/connect")
	})
}

// connectView is the connect page's fixed part: the connector URL and the setup steps.
func (p *Pages) connectView(l lang) view {
	mcp := p.d.BaseURL + "/mcp"
	header := "Authorization: Bearer " + p.text.text(l, "connect.token_placeholder")
	return view{
		SignedIn:          true,
		MCPURL:            mcp,
		ClaudeCodeCommand: `claude mcp add --transport http horizon-money ` + mcp + ` --header "` + header + `"`,
		AuthHeader:        header,
	}
}
