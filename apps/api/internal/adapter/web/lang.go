package web

import (
	"net/http"
	"time"

	"golang.org/x/text/language"
)

// lang is a language the pages are written in, as its BCP 47 tag.
type lang string

const (
	en   lang = "en"
	ptBR lang = "pt-BR"
)

// languages are the catalogues the pages have. The first is the fallback: a visitor who reads neither
// is likelier to follow English.
var languages = []lang{en, ptBR}

// langCookie remembers a language picked from the switch on every page.
const langCookie = "hm_lang"

var matcher = language.NewMatcher([]language.Tag{language.English, language.BrazilianPortuguese})

// chooseLanguage picks the page's language (account pages design §6): a ?lang= link, then the
// remembered choice, then Accept-Language (any pt* is pt-BR, any en* is en), then English. remember
// reports that a link picked it, so the choice should be stored.
func chooseLanguage(r *http.Request) (l lang, remember bool) {
	if l, ok := known(r.URL.Query().Get("lang")); ok {
		return l, true
	}
	if c, err := r.Cookie(langCookie); err == nil {
		if l, ok := known(c.Value); ok {
			return l, false
		}
	}
	tags, _, err := language.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
	if err != nil || len(tags) == 0 {
		return en, false
	}
	_, index, confidence := matcher.Match(tags...)
	if confidence == language.No {
		return en, false
	}
	return languages[index], false
}

func known(s string) (lang, bool) {
	for _, l := range languages {
		if string(l) == s {
			return l, true
		}
	}
	return "", false
}

// rememberLanguage stores a language picked from the switch for a year.
func rememberLanguage(w http.ResponseWriter, l lang, secure bool) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure follows COOKIE_SECURE, which config ties to the URL's scheme
		Name:     langCookie,
		Value:    string(l),
		Path:     "/",
		MaxAge:   int((365 * 24 * time.Hour).Seconds()),
		Secure:   secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
