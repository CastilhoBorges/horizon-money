package web

import (
	"regexp"
	"strings"
)

// Numbers as each language writes them: digits grouped by three, or not grouped at all, then an
// optional decimal part. pt-BR groups with dots and separates decimals with a comma; en the reverse.
var numberPatterns = map[lang]*regexp.Regexp{
	ptBR: regexp.MustCompile(`^-?(\d{1,3}(\.\d{3})+|\d+)(,\d+)?$`),
	en:   regexp.MustCompile(`^-?(\d{1,3}(,\d{3})+|\d+)(\.\d+)?$`),
}

// decimalText turns an amount typed the way the page's language writes numbers into the decimal text
// the use cases parse ("1.234,56" in pt-BR is "1234.56"). Anything ambiguous is refused, never guessed:
// a dot in pt-BR is only a thousands separator, so "12.5" is refused rather than read as 125.
func decimalText(s string, l lang) (string, bool) {
	s = strings.TrimSpace(s)
	if !numberPatterns[l].MatchString(s) {
		return "", false
	}
	group, point := ",", "."
	if l == ptBR {
		group, point = ".", ","
	}
	return strings.Replace(strings.ReplaceAll(s, group, ""), point, ".", 1), true
}
