package web

import (
	"net/url"
	"time"
)

// The pages, by template name.
const (
	pageSignUp     = "signup"
	pageLogIn      = "login"
	pageOnboarding = "onboarding"
	pageConnect    = "connect"
	pageError      = "error"
)

// titles are the catalogue keys of the pages' titles.
var titles = map[string]string{
	pageSignUp:     "signup.title",
	pageLogIn:      "login.title",
	pageOnboarding: "onboarding.title",
	pageConnect:    "connect.title",
	pageError:      "app.name",
}

// paths are the pages' own GET addresses. A page a POST rendered links its language switch here, never
// to the POST-only path it came from.
var paths = map[string]string{
	pageSignUp:     "/signup",
	pageLogIn:      "/login",
	pageOnboarding: "/onboarding",
	pageConnect:    "/connect",
	pageError:      "/",
}

// message is a catalogue key with its placeholder values.
type message struct {
	Key  string
	Args []string
}

// view is what a page template reads.
type view struct {
	L        lang
	Title    string
	Path     string
	SignedIn bool

	Errors []message
	Fields map[string]message
	Form   map[string]string
	Next   string

	SignUpClosed bool

	Currencies []string

	MCPURL            string
	ClaudeCodeCommand string
	AuthHeader        string
	NewToken          *tokenView
	Tokens            []tokenView
	// TokensLoaded tells a list that is empty from one this page never loaded: the pages that create a
	// token call that use case only, and link to the list instead.
	TokensLoaded bool
}

// tokenView is a personal access token as the connect page lists it. Secret is set only right after
// the token was created.
type tokenView struct {
	ID       string
	Name     string
	Secret   string
	Created  time.Time
	LastUsed *time.Time
}

// Languages are the languages the switch offers.
func (v view) Languages() []lang { return languages }

// LangURL is this page in another language; it keeps the page's next, so switching never loses where
// log-in leads.
func (v view) LangURL(l lang) string {
	q := url.Values{"lang": {string(l)}}
	if v.Next != "" {
		q.Set("next", v.Next)
	}
	return v.Path + "?" + q.Encode()
}

// Field reports whether the named field has an error.
func (v view) Field(name string) bool {
	_, ok := v.Fields[name]
	return ok
}

// fieldError is what the field-error template reads.
type fieldError struct {
	L       lang
	Name    string
	Message *message
}

// FieldError is the named field's error, for the field-error template.
func (v view) FieldError(name string) fieldError {
	fe := fieldError{L: v.L, Name: name}
	if m, ok := v.Fields[name]; ok {
		fe.Message = &m
	}
	return fe
}

// formatDate writes a date the way the language does.
func formatDate(l lang, at time.Time) string {
	if l == ptBR {
		return at.UTC().Format("02/01/2006")
	}
	return at.UTC().Format("2006-01-02")
}
