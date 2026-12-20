// Package clientip defines the only trusted forwarding-header boundary.
package clientip

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

type Resolver struct{ proxies []netip.Prefix }

func New(cidrs []string) (*Resolver, error) {
	r := &Resolver{}
	for _, raw := range cidrs {
		p, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil || p.Bits() == 0 || p.Addr().Is4In6() {
			return nil, gerror.Newf("invalid trusted proxy CIDR %q", raw)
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

// directPeer 返回 TCP 直连节点的地址。
func directPeer(request *http.Request) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		host = request.RemoteAddr
	}
	return parseIP(host)
}

// Resolve ignores every forwarding header unless the direct peer is trusted.
// XFF is walked from the peer toward the client, stopping at the first untrusted
// hop. X-Real-IP and Forwarded do not compete with this single header contract.
func (r *Resolver) Resolve(request *http.Request) string {
	peer, ok := directPeer(request)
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

// Scheme 返回客户端访问时使用的协议（http 或 https），与 Resolve 使用同一条信任边界：直连是 TLS 时为 https；
// 直连节点是可信代理时采用 X-Forwarded-Proto 的最后一项（直连的可信代理写入或覆盖的值）；其余情况忽略转发头，按 http 处理。
func (r *Resolver) Scheme(request *http.Request) string {
	if request.TLS != nil {
		return "https"
	}
	peer, ok := directPeer(request)
	if !ok || !r.trusted(peer) {
		return "http"
	}
	values := request.Header.Values("X-Forwarded-Proto")
	if len(values) == 0 {
		return "http"
	}
	hops := strings.Split(values[len(values)-1], ",")
	if strings.EqualFold(strings.TrimSpace(hops[len(hops)-1]), "https") {
		return "https"
	}
	return "http"
}
