// Package clientip defines the only trusted forwarding-header boundary.
package clientip

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

type Resolver struct{ proxies []netip.Prefix }

func New(cidrs []string) (*Resolver, error) {
	r := &Resolver{}
	for _, raw := range cidrs {
		p, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil || p.Bits() == 0 || p.Addr().Is4In6() {
			return nil, fmt.Errorf("invalid trusted proxy CIDR %q", raw)
		}
		r.proxies = append(r.proxies, p.Masked())
	}
	return r, nil
}

func (r *Resolver) trusted(ip netip.Addr) bool {
	if r == nil {
		return false
	}
	for _, p := range r.proxies {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func parseIP(raw string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(strings.TrimSpace(raw))
	return ip.Unmap(), err == nil && ip.Zone() == ""
}

// Resolve ignores every forwarding header unless the direct peer is trusted.
// XFF is walked from the peer toward the client, stopping at the first untrusted
// hop. X-Real-IP and Forwarded do not compete with this single header contract.
func (r *Resolver) Resolve(request *http.Request) string {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		host = request.RemoteAddr
	}
	peer, ok := parseIP(host)
	if !ok {
		return ""
	}
	direct := peer.String()
	if !r.trusted(peer) {
		return direct
	}
	forwarded := strings.Join(request.Header.Values("X-Forwarded-For"), ",")
	if forwarded == "" || len(forwarded) > 8192 {
		return direct
	}
	hops := strings.Split(forwarded, ",")
	if len(hops) > 32 {
		return direct
	}
	ips := make([]netip.Addr, len(hops))
	for i, hop := range hops {
		ip, valid := parseIP(hop)
		if !valid {
			return direct
		}
		ips[i] = ip
	}
	current := peer
	for i := len(ips) - 1; i >= 0 && r.trusted(current); i-- {
		current = ips[i]
	}
	return current.String()
}
