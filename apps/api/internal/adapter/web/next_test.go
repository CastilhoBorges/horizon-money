package web

import "testing"

func TestLocalPath(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		"/connect":               true,
		"/onboarding?step=2":     true,
		"/":                      true,
		"":                       false,
		"connect":                false,
		"//evil.example":         false,
		"/\\evil.example":        false,
		"https://evil.example/":  false,
		"/%2F%2Fevil.example":    true, // a path on this server, however odd
		"javascript:alert(1)":    false,
		"/\tbad":                 false,
		"/connect\r\nSet-Cookie": false,
	}
	for input, want := range tests {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			if got := localPath(input); got != want {
				t.Errorf("localPath(%q) = %v, want %v", input, got, want)
			}
		})
	}
}
