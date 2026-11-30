package httpapi

import (
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// ClientIP is the address of the person behind a request, for the rate limits (ADR-0021). The
// connection's own address counts, unless it is a trusted proxy: then X-Forwarded-For is read from the
// right, past every trusted proxy, and the first other address is the client's. Entries further left
// are whatever the client sent, so they are never believed. A malformed entry stops the walk at the
// last proxy.
func ClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	remote := remoteAddr(r.RemoteAddr)
	if !isTrusted(remote, trusted) {
		return remote
	}
	var hops []string
	for _, line := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(line, ",")...)
	}
	last := remote
	for _, hop := range slices.Backward(hops) {
		addr, err := netip.ParseAddr(strings.TrimSpace(hop))
		if err != nil {
			return last
		}
		addr = addr.Unmap()
		if !isTrusted(addr, trusted) {
			return addr
		}
		last = addr
	}
	return last
}

func remoteAddr(hostport string) netip.Addr {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	addr, _ := netip.ParseAddr(host)
	return addr.Unmap()
}

func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	return slices.ContainsFunc(trusted, func(p netip.Prefix) bool { return p.Contains(addr) })
}
