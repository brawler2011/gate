package middleware

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

func rateLimitClientIP(r *http.Request, trustedProxy netip.Addr) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	// Trust only the final forwarded address appended by Caddy to prevent quota-key spoofing.
	forwarded := r.Header.Values("X-Forwarded-For")
	if !trustedProxy.IsValid() || len(forwarded) == 0 {
		return peer
	}
	last := forwarded[len(forwarded)-1]
	if comma := strings.LastIndexByte(last, ','); comma >= 0 {
		last = last[comma+1:]
	}
	clientIP, err := netip.ParseAddr(strings.TrimSpace(last))
	if err != nil {
		return peer
	}
	peerIP, err := netip.ParseAddr(peer)
	if err != nil {
		return peer
	}
	if trustedProxy.Unmap() != peerIP.Unmap() {
		return peer
	}
	return clientIP.Unmap().String()
}
