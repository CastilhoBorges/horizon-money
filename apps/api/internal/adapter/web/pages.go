// Package web renders the account pages: sign-up, log-in, onboarding and "connect your agent"
// (ADR-0011, ADR-0022). They are plain html/template pages in pt-BR and en, every string from the
// message catalogue, under a strict CSP, and they work without JavaScript. Handlers stay thin (golden
// rule 8): read the form, call one use case, render or redirect.
package web

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

var (
	//go:embed templates/*.html
	templateFiles embed.FS
	//go:embed static
	staticFiles embed.FS
)

// Deps are what the pages need.
type Deps struct {
	Logger         *slog.Logger
	Accounts       *app.Accounts
	Workspaces     *app.Workspaces
	Cookie         httpapi.SessionCookie
	TrustedProxies []netip.Prefix
	// BaseURL is the install's public origin; the MCP URL is BaseURL + "/mcp".
	BaseURL string
	// SignUpEnabled only changes what the sign-up page shows; the use case enforces it.
	SignUpEnabled bool
}

// contentSecurityPolicy lets a page load only this server's stylesheet and script, post forms only to
// this server, and be framed by no one (account pages design §7).
const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; " +
	"form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

// currencies are suggested on onboarding; any ISO 4217 code is accepted until #15 narrows the list.
var currencies = []string{"BRL", "USD", "EUR", "CAD", "GBP", "ARS", "CLP", "MXN", "CHF", "JPY", "AUD"}

// Pages are the account pages, ready to mount.
type Pages struct {
	d         Deps
	log       *slog.Logger
	text      catalogue
	templates map[string]*template.Template
}

// New prepares the account pages: it loads the catalogue and parses every template, so a broken one
// stops the server at start rather than at the first visit.
func New(d Deps) (*Pages, error) {
	text, err := loadCatalogue()
	if err != nil {
		return nil, err
	}
	p := &Pages{d: d, log: d.Logger, text: text, templates: map[string]*template.Template{}}
	if p.log == nil {
		p.log = slog.New(slog.DiscardHandler)
	}
	funcs := template.FuncMap{
		"t":    text.text,
		"msg":  func(l lang, m message) string { return text.text(l, m.Key, m.Args...) },
		"date": dateOf,
	}
	base, err := template.New("layout.html").Funcs(funcs).ParseFS(templateFiles, "templates/layout.html")
	if err != nil {
		return nil, fmt.Errorf("parse the layout: %w", err)
	}
	for page := range titles {
		t, err := template.Must(base.Clone()).ParseFS(templateFiles, "templates/"+page+".html")
		if err != nil {
			return nil, fmt.Errorf("parse the %s page: %w", page, err)
		}
		p.templates[page] = t
	}
	return p, nil
}

// dateOf formats a token's date for a template, whether it is a value or a pointer.
func dateOf(l lang, at any) string {
	switch t := at.(type) {
	case time.Time:
		return formatDate(l, t)
	case *time.Time:
		if t != nil {
			return formatDate(l, *t)
		}
	}
	return ""
}

// Register mounts the pages on mux.
func (p *Pages) Register(mux *http.ServeMux) {
	handle := func(pattern, route string, h func(*request)) {
		mux.Handle(pattern, httpapi.Route(route, p.page(h)))
	}
	handle("GET /{$}", "/", p.home)
	handle("GET /signup", "/signup", p.signUpForm)
	handle("POST /signup", "/signup", p.signUp)
	handle("GET /login", "/login", p.logInForm)
	handle("POST /login", "/login", p.logIn)
	handle("POST /logout", "/logout", p.logOut)
	handle("GET /onboarding", "/onboarding", p.onboardingForm)
	handle("POST /onboarding", "/onboarding", p.onboard)
	handle("GET /connect", "/connect", p.connect)
	handle("POST /connect/tokens", "/connect/tokens", p.createToken)
	handle("POST /connect/tokens/{id}/revoke", "/connect/tokens/{id}/revoke", p.revokeToken)

	static, _ := fs.Sub(staticFiles, "static")
	files := http.StripPrefix("/static/", http.FileServerFS(static))
	mux.Handle("GET /static/", httpapi.Route("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache") // a few kilobytes; an upgrade must never leave stale styles
		files.ServeHTTP(w, r)
	})))
}

// request is one page request with its language.
type request struct {
	w http.ResponseWriter
	r *http.Request
	l lang
}

// page sets the headers every page sends and picks its language.
func (p *Pages) page(h func(*request)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Cache-Control", "no-store") // pages hold personal data and, once, a token
		l, remember := chooseLanguage(r)
		if remember {
			rememberLanguage(w, l, p.d.Cookie.Secure)
		}
		h(&request{w: w, r: r, l: l})
	})
}

// render writes a page. A template failure is the server's fault: it is logged and answered as a bare 500.
func (p *Pages) render(w http.ResponseWriter, r *http.Request, page string, status int, v view) {
	if v.L == "" {
		v.L, _ = chooseLanguage(r)
	}
	v.Title = titles[page]
	v.Path = paths[page]
	var buf bytes.Buffer
	if err := p.templates[page].ExecuteTemplate(&buf, "layout", v); err != nil {
		p.log.ErrorContext(r.Context(), "web.render.failed", "page", page, "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// show renders a page in the request's language.
func (p *Pages) show(rq *request, page string, status int, v view) {
	v.L = rq.l
	p.render(rq.w, rq.r, page, status, v)
}

// redirect sends the browser on with 303, so a form is never posted twice.
func redirect(rq *request, to string) { http.Redirect(rq.w, rq.r, to, http.StatusSeeOther) }

// fail answers an unexpected error, which was logged where it happened.
func (p *Pages) fail(rq *request, signedIn bool) {
	p.show(rq, pageError, http.StatusInternalServerError, view{SignedIn: signedIn, Errors: []message{{Key: "error.internal"}}})
}

// session is the signed-in session of the request, if any. A request without the cookie needs no
// database.
func (p *Pages) session(rq *request) (domain.Session, bool, error) {
	token := p.d.Cookie.Read(rq.r)
	if token == "" {
		return domain.Session{}, false, nil
	}
	s, err := p.d.Accounts.SessionCaller(rq.r.Context(), token)
	if errors.Is(err, app.ErrUnauthenticated) {
		return domain.Session{}, false, nil
	}
	if err != nil {
		return domain.Session{}, false, err
	}
	httpapi.NoteCaller(rq.r, s.UserID)
	return s, true, nil
}

// signedIn runs h for a signed-in request, and sends anyone else to log in. A page they were reading
// is where log-in leads back; a form they posted is not, since its path answers POST only.
func (p *Pages) signedIn(rq *request, h func(domain.Session)) {
	s, ok, err := p.session(rq)
	switch {
	case err != nil:
		p.fail(rq, false)
	case !ok && rq.r.Method == http.MethodGet:
		redirect(rq, "/login?"+url.Values{"next": {rq.r.URL.Path}}.Encode())
	case !ok:
		redirect(rq, "/login")
	default:
		h(s)
	}
}

// signedOut runs h for a request with no session, and sends a signed-in one home.
func (p *Pages) signedOut(rq *request, h func()) {
	_, ok, err := p.session(rq)
	switch {
	case err != nil:
		p.fail(rq, false)
	case ok:
		redirect(rq, "/")
	default:
		h()
	}
}

func (p *Pages) home(rq *request) {
	p.signedIn(rq, func(s domain.Session) { p.toWorkspaceOrConnect(rq, s) })
}

// toWorkspaceOrConnect sends a user without a workspace to onboarding, and anyone else to connect.
func (p *Pages) toWorkspaceOrConnect(rq *request, s domain.Session) {
	workspaces, err := p.d.Workspaces.List(rq.r.Context(), s.UserID, false)
	switch {
	case err != nil:
		p.fail(rq, true)
	case len(workspaces) == 0:
		redirect(rq, "/onboarding")
	default:
		redirect(rq, "/connect")
	}
}

// refusal turns a use case's error into the page's error list, the field it concerns and the status.
// A rate-limit refusal also sends Retry-After and says how many minutes to wait.
func refusal(w http.ResponseWriter, err error) (message, map[string]message, int) {
	rule, ok := errors.AsType[*domain.Error](err)
	if !ok {
		return message{Key: "error.internal"}, nil, http.StatusInternalServerError
	}
	m := message{Key: "error." + rule.Code}
	if limited, ok := errors.AsType[*app.RateLimitedError](err); ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(limited.Wait.Seconds())))
		m.Args = []string{"minutes", strconv.Itoa(int(math.Ceil(limited.Wait.Minutes())))}
	}
	fields := map[string]message{}
	if field, ok := fieldOfCode[rule.Code]; ok {
		fields[field] = m
	}
	return m, fields, httpapi.StatusOf(err)
}

// fieldOfCode ties a refusal to the form field it is about, for aria-describedby.
var fieldOfCode = map[string]string{
	domain.ErrEmailInvalid.Code:       "email",
	domain.ErrEmailTaken.Code:         "email",
	domain.ErrDisplayNameLength.Code:  "name",
	domain.ErrPasswordLength.Code:     "password",
	domain.ErrWorkspaceNameEmpty.Code: "name",
	domain.ErrUnknownCurrency.Code:    "currency",
	domain.ErrInvalidAmount.Code:      "balance",
	domain.ErrTooManyDecimals.Code:    "balance",
	domain.ErrAmountTooLarge.Code:     "balance",
	domain.ErrTokenNameLength.Code:    "token_name",
}
