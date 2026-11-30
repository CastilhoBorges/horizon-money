package web

import (
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

func loaded(t *testing.T) catalogue {
	t.Helper()
	c, err := loadCatalogue()
	if err != nil {
		t.Fatalf("loadCatalogue() error = %v", err)
	}
	return c
}

func TestCataloguesHaveTheSameKeys(t *testing.T) {
	t.Parallel()
	c := loaded(t)

	want := slices.Sorted(maps.Keys(c[en]))
	for _, l := range languages {
		if got := slices.Sorted(maps.Keys(c[l])); !slices.Equal(got, want) {
			t.Errorf("%s keys differ from en: %v", l, symmetricDifference(got, want))
		}
		for key, text := range c[l] {
			if strings.TrimSpace(text) == "" {
				t.Errorf("%s %q is empty", l, key)
			}
		}
	}
}

func symmetricDifference(a, b []string) []string {
	var out []string
	for _, k := range a {
		if !slices.Contains(b, k) {
			out = append(out, "+"+k)
		}
	}
	for _, k := range b {
		if !slices.Contains(a, k) {
			out = append(out, "-"+k)
		}
	}
	return out
}

// TestEveryDomainErrorHasAMessage lets a page show any refusal a use case returns (account pages design §6).
func TestEveryDomainErrorHasAMessage(t *testing.T) {
	t.Parallel()
	c := loaded(t)

	for _, e := range domain.Errors() {
		for _, l := range languages {
			if _, ok := c[l]["error."+e.Code]; !ok {
				t.Errorf("%s has no message for %s", l, e.Code)
			}
		}
	}
}

// templateKeys are the catalogue keys templates name in `t .L "key"` and `t $.L "key"`.
var templateKeys = regexp.MustCompile(`\bt \$?\.L "([^"]+)"`)

func templateSources(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(templateFiles, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := fs.ReadFile(templateFiles, path)
		out[path] = string(raw)
		return err
	})
	if err != nil || len(out) == 0 {
		t.Fatalf("read templates: %d files, %v", len(out), err)
	}
	return out
}

func TestEveryKeyATemplateUsesExists(t *testing.T) {
	t.Parallel()
	c := loaded(t)

	for path, src := range templateSources(t) {
		for _, m := range templateKeys.FindAllStringSubmatch(src, -1) {
			if _, ok := c[en][m[1]]; !ok {
				t.Errorf("%s uses %q, which the catalogue lacks", path, m[1])
			}
		}
	}
}

var (
	templateActions = regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	htmlTags        = regexp.MustCompile(`(?s)<[^>]*>`)
	htmlEntities    = regexp.MustCompile(`&[a-z]+;`)
	textAttributes  = regexp.MustCompile(`\b(placeholder|aria-label|title|alt|value)="[^"{]*[A-Za-z]`)
)

// TestTemplatesHoldNoLiteralText keeps every word on the pages in the catalogue (golden rule 2): with
// the template actions and the tags taken out, no letter is left, and no text attribute is written by
// hand.
func TestTemplatesHoldNoLiteralText(t *testing.T) {
	t.Parallel()

	for path, src := range templateSources(t) {
		text := htmlEntities.ReplaceAllString(htmlTags.ReplaceAllString(templateActions.ReplaceAllString(src, ""), ""), "")
		if i := strings.IndexFunc(text, func(r rune) bool { return r >= 'A' && r <= 'z' && (r <= 'Z' || r >= 'a') }); i >= 0 {
			t.Errorf("%s has literal text near %q", path, strings.TrimSpace(text[max(0, i-20):min(len(text), i+20)]))
		}
		if m := textAttributes.FindString(templateActions.ReplaceAllString(src, "{}")); m != "" {
			t.Errorf("%s writes an attribute by hand: %s", path, m)
		}
	}
}

var (
	inlineScript = regexp.MustCompile(`<script(?:\s[^>]*)?>`)
	styleUse     = regexp.MustCompile(`<style|\sstyle=|\son[a-z]+=`)
	outsideURL   = regexp.MustCompile(`(?:src|href|action)="(?:https?:)?//`)
)

// TestTemplatesNeedNoLooserCSP keeps the pages within `script-src 'self'; style-src 'self'`: no inline
// script, style or event handler, and nothing loaded from another origin.
func TestTemplatesNeedNoLooserCSP(t *testing.T) {
	t.Parallel()

	for path, src := range templateSources(t) {
		for _, tag := range inlineScript.FindAllString(src, -1) {
			if !strings.Contains(tag, ` src="/static/`) {
				t.Errorf("%s has an inline script: %s", path, tag)
			}
		}
		if m := styleUse.FindString(src); m != "" {
			t.Errorf("%s has inline style or an event handler: %q", path, m)
		}
		if m := outsideURL.FindString(src); m != "" {
			t.Errorf("%s loads from another origin: %s", path, m)
		}
	}
}
