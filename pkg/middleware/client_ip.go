package middleware

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ParseTrustedProxies parses a comma-separated list of IP addresses and CIDR
// ranges. An empty string returns nil, which selects the default behaviour
// described on clientIP.
func ParseTrustedProxies(list string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(item); err == nil {
			prefixes = append(prefixes, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("%q is not an IP address or CIDR range", item)
		}
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return prefixes, nil
}

// clientIP returns the address used to identify a client for rate limiting.
//
// Forwarding headers are client input unless a proxy we trust wrote them, so
// they are ignored when the direct peer is not trusted. With no configured
// proxies, a loopback or private peer is trusted, which covers one reverse proxy
// on the same host or container network. With configured proxies, only those and
// loopback are trusted.
//
// X-Forwarded-For is read from the right: each proxy appends the address it saw,
// so everything left of the first untrusted hop may have been invented by the
// client. Configured proxies are skipped as hops; the private-range default is
// not, because a LAN client's own address is private too.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		peer = host
	}
	peerAddr, err := netip.ParseAddr(peer)
	if err != nil {
		return peer
	}
	peerAddr = peerAddr.Unmap()

	peerTrusted := peerAddr.IsLoopback() || inPrefixes(peerAddr, trusted)
	if len(trusted) == 0 && peerAddr.IsPrivate() {
		peerTrusted = true
	}
	if !peerTrusted {
		return peerAddr.String()
	}

	if values := r.Header.Values("X-Forwarded-For"); len(values) > 0 {
		hops := strings.Split(strings.Join(values, ","), ",")
		for i := len(hops) - 1; i >= 0; i-- {
			addr, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
			if err != nil {
				return peerAddr.String()
			}
			addr = addr.Unmap()
			if !inPrefixes(addr, trusted) {
				return addr.String()
			}
		}
		return peerAddr.String()
	}

	if addr, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil {
		return addr.Unmap().String()
	}
	return peerAddr.String()
}

func inPrefixes(addr netip.Addr, prefixes []netip.Prefix) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
