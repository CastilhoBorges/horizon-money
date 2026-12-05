package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed messages/*.json
var messageFiles embed.FS

// catalogue holds every string the pages show, per language, under English keys (golden rule 2).
type catalogue map[lang]map[string]string

// missingMark stands in for a key the catalogue lacks, so a test can spot it in a rendered page.
const missingMark = "!missing:"

func loadCatalogue() (catalogue, error) {
	c := catalogue{}
	for _, l := range languages {
		raw, err := messageFiles.ReadFile("messages/" + string(l) + ".json")
		if err != nil {
			return nil, fmt.Errorf("read the %s messages: %w", l, err)
		}
		texts := map[string]string{}
		if err := json.Unmarshal(raw, &texts); err != nil {
			return nil, fmt.Errorf("parse the %s messages: %w", l, err)
		}
		c[l] = texts
	}
	return c, nil
}

// text is key's text in l, with each {name} placeholder replaced by its value from pairs (name, value,
// name, value…).
func (c catalogue) text(l lang, key string, pairs ...string) string {
	s, ok := c[l][key]
	if !ok {
		return missingMark + key
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		s = strings.ReplaceAll(s, "{"+pairs[i]+"}", pairs[i+1])
	}
	return s
}
