package web

import "strings"

// localPath reports whether next is a path on this server, safe to redirect to after log-in: it starts
// with one slash, not two and not a backslash, and holds no control characters. Anything else could send
// the browser to another site (an open redirect). #13 reuses it for consent.
func localPath(next string) bool {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
		return false
	}
	return !strings.ContainsFunc(next, func(r rune) bool { return r < 0x20 || r == 0x7f })
}
