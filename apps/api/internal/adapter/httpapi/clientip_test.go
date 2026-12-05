package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
)

func TestClientIP(t *testing.T) {
	t.Parallel()

	loopback := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	private := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	const client, proxy = "203.0.113.7", "127.0.0.1:5000"

	tests := []struct {
		name      string
		trusted   []netip.Prefix
		remote    string
		forwarded []string
		want      string
	}{
		{name: "no proxy is trusted, so the header is ignored", remote: "198.51.100.2:5000", forwarded: []string{client}, want: "198.51.100.2"},
		{name: "a trusted proxy names the client", trusted: loopback, remote: proxy, forwarded: []string{client}, want: client},
		{name: "a forged entry left of the real one is skipped", trusted: loopback, remote: proxy, forwarded: []string{"192.0.2.66, " + client}, want: client},
		{name: "a chain of trusted proxies", trusted: private, remote: "10.0.0.9:5000", forwarded: []string{client + ", 10.0.0.5"}, want: client},
		{name: "a connection from an untrusted address keeps its own", trusted: loopback, remote: "198.51.100.2:5000", forwarded: []string{client}, want: "198.51.100.2"},
		{name: "a malformed entry stops at the proxy", trusted: loopback, remote: proxy, forwarded: []string{"not-an-ip"}, want: "127.0.0.1"},
		{name: "a trusted proxy without the header", trusted: loopback, remote: proxy, want: "127.0.0.1"},
		{name: "several header lines read as one list", trusted: loopback, remote: proxy, forwarded: []string{"192.0.2.66", client}, want: client},
		{name: "an IPv4-mapped IPv6 connection", trusted: loopback, remote: "[::ffff:127.0.0.1]:5000", forwarded: []string{client}, want: client},
		{name: "an IPv6 client", remote: "[2001:db8::1]:5000", want: "2001:db8::1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remote
			for _, v := range tt.forwarded {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := httpapi.ClientIP(r, tt.trusted); got != netip.MustParseAddr(tt.want) {
				t.Errorf("ClientIP() = %v, want %v", got, tt.want)
			}
		})
	}
}
