package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChooseLanguage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		query    string
		cookie   string
		accept   string
		want     lang
		remember bool
	}{
		{name: "a link picks pt-BR", query: "?lang=pt-BR", accept: "en", want: ptBR, remember: true},
		{name: "a link picks en", query: "?lang=en", cookie: string(ptBR), want: en, remember: true},
		{name: "an unknown link falls through", query: "?lang=fr", cookie: string(ptBR), want: ptBR},
		{name: "the cookie", cookie: string(ptBR), accept: "en", want: ptBR},
		{name: "an unknown cookie falls through", cookie: "xx", accept: "pt-BR", want: ptBR},
		{name: "Portuguese from Portugal reads pt-BR", accept: "pt-PT,en;q=0.5", want: ptBR},
		{name: "American English", accept: "en-US,en;q=0.9", want: en},
		{name: "a preference order", accept: "fr-FR, pt;q=0.8, en;q=0.5", want: ptBR},
		{name: "weights win over order", accept: "en;q=0.4, pt-BR;q=0.9", want: ptBR},
		{name: "neither language", accept: "de-DE", want: en},
		{name: "no header at all", want: en},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/login"+tt.query, nil)
			if tt.cookie != "" {
				r.AddCookie(&http.Cookie{Name: langCookie, Value: tt.cookie}) //nolint:gosec // a request's cookie carries no attributes
			}
			if tt.accept != "" {
				r.Header.Set("Accept-Language", tt.accept)
			}
			got, remember := chooseLanguage(r)
			if got != tt.want || remember != tt.remember {
				t.Errorf("chooseLanguage() = %s, remember %v; want %s, %v", got, remember, tt.want, tt.remember)
			}
		})
	}
}
