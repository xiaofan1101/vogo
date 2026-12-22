package outboundhttp

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
)

type lookupIPAddrFunc func(ctx context.Context, host string) ([]net.IPAddr, error)

type Policy struct {
	allowedPrivateOrigins map[string]struct{}
	allowedPrivateCIDRs   []*net.IPNet
	lookupIPAddr          lookupIPAddrFunc
}

type requestOriginContextKey struct{}

var neverAllowedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.31.196.0/24"),
	netip.MustParsePrefix("192.52.193.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("192.175.48.0/24"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
}

var restrictedPrivatePrefixes = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("fc00::/7"),
}

func NewPolicy(allowedPrivateOrigins, allowedPrivateCIDRs []string) (Policy, error) {
	return NewPolicyWithResolver(allowedPrivateOrigins, allowedPrivateCIDRs, net.DefaultResolver.LookupIPAddr)
}

func NewPolicyWithResolver(allowedPrivateOrigins, allowedPrivateCIDRs []string, lookup lookupIPAddrFunc) (Policy, error) {
	if lookup == nil {
		return Policy{}, gerror.New("outbound HTTP DNS resolver is required")
	}
	policy := Policy{
		allowedPrivateOrigins: make(map[string]struct{}, len(allowedPrivateOrigins)),
		allowedPrivateCIDRs:   make([]*net.IPNet, 0, len(allowedPrivateCIDRs)),
		lookupIPAddr:          lookup,
	}
	for _, rawOrigin := range allowedPrivateOrigins {
		rawOrigin = strings.TrimSpace(rawOrigin)
		if rawOrigin == "" {
			continue
		}
		parsed, err := url.Parse(rawOrigin)
		if err != nil {
			return Policy{}, gerror.Wrapf(err, "invalid outbound HTTP origin %q", rawOrigin)
		}
		if parsed.Path != "" && parsed.Path != "/" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
			return Policy{}, gerror.Newf("outbound HTTP allowlist entry must be an exact origin: %q", rawOrigin)
		}
		origin, err := normalizedOrigin(parsed)
		if err != nil {
			return Policy{}, err
		}
		policy.allowedPrivateOrigins[origin] = struct{}{}
	}
	for _, rawCIDR := range allowedPrivateCIDRs {
		rawCIDR = strings.TrimSpace(rawCIDR)
		if rawCIDR == "" {
			continue
		}
		_, network, err := net.ParseCIDR(rawCIDR)
		if err != nil {
			return Policy{}, gerror.Wrapf(err, "invalid outbound HTTP CIDR %q", rawCIDR)
		}
		policy.allowedPrivateCIDRs = append(policy.allowedPrivateCIDRs, network)
	}
	return policy, nil
}

func NewClient(policy Policy, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return newClient(policy, timeout, timeout)
}

// NewTransferClient 用于上传下载大文件：响应头仍按 headerTimeout 返回，整个传输（含请求体和响应体）
// 允许持续到 transferTimeout，不会被普通接口的短超时截断。
func NewTransferClient(policy Policy, headerTimeout, transferTimeout time.Duration) *http.Client {
	if headerTimeout <= 0 {
		headerTimeout = 30 * time.Second
	}
	if transferTimeout < headerTimeout {
		transferTimeout = headerTimeout
	}
	return newClient(policy, headerTimeout, transferTimeout)
}

func newClient(policy Policy, headerTimeout, timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = policy.dialContext
	transport.TLSClientConfig = cloneTLSConfig(transport.TLSClientConfig)
	transport.ResponseHeaderTimeout = headerTimeout
	return &http.Client{
		Transport: safeRoundTripper{policy: policy, next: transport},
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return gerror.New("stopped after 10 redirects")
			}
			return policy.ValidateURL(req.Context(), req.URL.String())
		},
	}
}

func cloneTLSConfig(source *tls.Config) *tls.Config {
	if source == nil {
		return &tls.Config{MinVersion: tls.VersionTLS12}
	}
	result := source.Clone()
	if result.MinVersion < tls.VersionTLS12 {
		result.MinVersion = tls.VersionTLS12
	}
	return result
}

type safeRoundTripper struct {
	policy Policy
	next   http.RoundTripper
}

func (t safeRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, gerror.New("outbound HTTP request URL is required")
	}
	ctx := trackProgress(req.Context())
	if err := t.policy.ValidateURL(ctx, req.URL.String()); err != nil {
		return nil, err
	}
	origin, err := normalizedOrigin(req.URL)
	if err != nil {
		return nil, err
	}
	request := req.Clone(context.WithValue(ctx, requestOriginContextKey{}, origin))
	return t.next.RoundTrip(request)
}

func (p Policy) ValidateURL(ctx context.Context, rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return gerror.Wrap(err, "invalid outbound HTTP URL")
	}
	origin, err := normalizedOrigin(parsed)
	if err != nil {
		return err
	}
	ips, err := p.resolve(ctx, parsed.Hostname())
	if err != nil {
		return err
	}
	return p.validateResolvedIPs(origin, ips)
}

// DialContext applies the same DNS and IP checks to non-HTTP transports.
// Private SMTP servers require the server-owned CIDR allowlist; an HTTP origin
// grant does not implicitly authorize a different protocol.
func (p Policy) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return p.dialContext(ctx, network, address)
}

func (p Policy) dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, gerror.Wrapf(err, "invalid outbound HTTP address %q", address)
	}
	ips, err := p.resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	origin, _ := ctx.Value(requestOriginContextKey{}).(string)
	if err := p.validateResolvedIPs(origin, ips); err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	var lastErr error
	for _, ip := range ips {
		connection, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if dialErr == nil {
			return connection, nil
		}
		lastErr = dialErr
	}
	if lastErr == nil {
		lastErr = gerror.Newf("outbound HTTP host %q has no IP address", host)
	}
	return nil, lastErr
}

func (p Policy) resolve(ctx context.Context, host string) ([]net.IPAddr, error) {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if host == "" {
		return nil, gerror.New("outbound HTTP host is required")
	}
	if ip := net.ParseIP(host); ip != nil {
		return []net.IPAddr{{IP: ip}}, nil
	}
	addresses, err := p.lookupIPAddr(ctx, host)
	if err != nil {
		return nil, gerror.Wrapf(err, "resolve outbound HTTP host %q", host)
	}
	if len(addresses) == 0 {
		return nil, gerror.Newf("outbound HTTP host %q has no IP address", host)
	}
	return addresses, nil
}

func (p Policy) validateResolvedIPs(origin string, addresses []net.IPAddr) error {
	_, originAllowed := p.allowedPrivateOrigins[origin]
	for _, address := range addresses {
		ip := address.IP
		if ip == nil {
			return gerror.New("outbound HTTP DNS returned an invalid address")
		}
		if isNeverAllowedIP(ip) {
			return gerror.Wrap(errBlocked, "outbound HTTP endpoint resolves to a forbidden address")
		}
		if !isRestrictedIP(ip) {
			continue
		}
		if originAllowed || p.ipAllowedByCIDR(ip) {
			continue
		}
		return gerror.Wrap(errBlocked, "outbound HTTP endpoint resolves to a restricted address")
	}
	return nil
}

func (p Policy) ipAllowedByCIDR(ip net.IP) bool {
	for _, network := range p.allowedPrivateCIDRs {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func isRestrictedIP(ip net.IP) bool {
	address, ok := normalizedNetIP(ip)
	if !ok {
		return true
	}
	for _, prefix := range restrictedPrivatePrefixes {
		if prefix.Contains(address) {
			return true
		}
	}
	return ip.IsPrivate() || ip.IsLoopback()
}

func isNeverAllowedIP(ip net.IP) bool {
	address, ok := normalizedNetIP(ip)
	if !ok {
		return true
	}
	for _, prefix := range neverAllowedPrefixes {
		if prefix.Contains(address) {
			return true
		}
	}
	return !ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
}

func normalizedNetIP(ip net.IP) (netip.Addr, bool) {
	if ipv4 := ip.To4(); ipv4 != nil {
		return netip.AddrFrom4([4]byte(ipv4)), true
	}
	address, ok := netip.AddrFromSlice(ip)
	if !ok {
		return netip.Addr{}, false
	}
	return address.Unmap(), true
}

func normalizedOrigin(parsed *url.URL) (string, error) {
	if parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
		return "", gerror.Wrap(errBlocked, "outbound HTTP endpoint must use http(s) without userinfo")
	}
	port := parsed.Port()
	if port == "" {
		if parsed.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	if _, err := strconv.Atoi(port); err != nil {
		return "", gerror.New("invalid outbound HTTP port")
	}
	host := strings.ToLower(parsed.Hostname())
	return strings.ToLower(parsed.Scheme) + "://" + net.JoinHostPort(host, port), nil
}
