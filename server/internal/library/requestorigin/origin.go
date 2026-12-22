package requestorigin

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/gogf/gf/v2/util/gmode"

	"vogo/utility/runmode"
)

// configuredOrigins 是后台「系统配置」里平台填写的跨域白名单（规范化、去重，生产模式下已去掉本机地址），
// 由启动代码在值变化时用 SetConfiguredOrigins 整体换上。
var configuredOrigins atomic.Pointer[[]string]

// SetConfiguredOrigins 换上后台配置的跨域白名单：每项是一个精确的浏览器来源，不支持通配符（登录态请求带凭据）。
// 无效的项跳过（保存时已校验）。生产模式下名单里的本机地址（例如从开发库恢复的数据）不生效，记一条警告。
func SetConfiguredOrigins(ctx context.Context, origins []string) {
	allowed := normalizeOrigins(origins)
	if runmode.IsProduct(gmode.Mode()) {
		allowed = withoutLoopbackOrigins(ctx, allowed)
	}
	configuredOrigins.Store(&allowed)
}

// ConfiguredOrigins 返回当前生效的跨域白名单（不含开发模式自动允许的本机来源）。
func ConfiguredOrigins() []string {
	if origins := configuredOrigins.Load(); origins != nil {
		return slices.Clone(*origins)
	}
	return nil
}

func normalizeOrigins(origins []string) []string {
	result := make([]string, 0, len(origins))
	seen := make(map[string]struct{}, len(origins))
	for _, item := range origins {
		normalized, ok := NormalizeOrigin(item)
		if !ok {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		result = append(result, normalized)
	}
	return result
}

// isAllowedOrigin 判断已规范化的来源是否被允许跨域：本机来源（localhost、*.localhost、127.0.0.0/8、::1，任意端口）
// 只在开发模式（非生产模式）自动允许，本地前端开发服务器不用配置；其余来源必须在跨域白名单里。
func isAllowedOrigin(normalized string) bool {
	if isLoopbackOrigin(normalized) {
		return !runmode.IsProduct(gmode.Mode())
	}
	origins := configuredOrigins.Load()
	return origins != nil && slices.Contains(*origins, normalized)
}

// IsConfiguredOrigin reports whether origin exactly matches one of the
// origins allowed by the platform's backend configuration (plus loopback
// origins in development mode). It never consults a request Host, so it is
// safe where the Host header is client-controlled.
func IsConfiguredOrigin(_ context.Context, origin string) bool {
	normalized, ok := NormalizeOrigin(origin)
	return ok && isAllowedOrigin(normalized)
}

// IsTrustedRequest checks a browser Origin against the request's own origin
// and the allowed origins (see IsConfiguredOrigin).
func IsTrustedRequest(_ context.Context, request *http.Request) bool {
	if request == nil {
		return false
	}
	return isTrustedOrigin(request.Header.Get("Origin"), request.Host, requestScheme(request))
}

// isTrustedOrigin performs an exact origin comparison. It intentionally does
// not accept domain suffixes, paths, opaque origins, or wildcard entries.
func isTrustedOrigin(origin, requestHost, requestScheme string) bool {
	normalizedOrigin, ok := NormalizeOrigin(origin)
	if !ok {
		return false
	}

	requestOrigin, ok := NormalizeOrigin(requestScheme + "://" + requestHost)
	if ok && normalizedOrigin == requestOrigin {
		return true
	}
	return isAllowedOrigin(normalizedOrigin)
}

type trustedHTTPSKey struct{}

// WithRequestScheme 传递由可信代理边界判定的外部协议。未经过该边界时只认直连 TLS。
func WithRequestScheme(ctx context.Context, scheme string) context.Context {
	return context.WithValue(ctx, trustedHTTPSKey{}, scheme == "https")
}

func requestScheme(request *http.Request) string {
	if request.TLS != nil || request.Context().Value(trustedHTTPSKey{}) == true {
		return "https"
	}
	return "http"
}

// NormalizeOrigin 把浏览器来源规范成 scheme://host[:port]（小写、去掉默认端口）；不是 http/https 来源、带路径、查询或账号时返回 false。
func NormalizeOrigin(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || value == "*" || strings.ContainsAny(value, "\r\n\x00") {
		return "", false
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.User != nil || parsed.Opaque != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Hostname() == "" || (parsed.Path != "" && parsed.Path != "/") {
		return "", false
	}

	hostname := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	host := hostname
	if strings.Contains(hostname, ":") {
		host = "[" + hostname + "]"
	}
	if port != "" {
		host = net.JoinHostPort(hostname, port)
	}
	return scheme + "://" + host, true
}

// IsSameOrigin 只比较当前站点。跨域白名单不授予读写浏览器会话的权限。
func IsSameOrigin(r *http.Request) bool {
	if r == nil || len(r.Header.Values("Origin")) != 1 {
		return false
	}
	origin, ok := NormalizeOrigin(r.Header.Get("Origin"))
	site, valid := NormalizeOrigin(requestScheme(r) + "://" + r.Host)
	return ok && valid && origin == site
}

// AllowsBrowserSession 只有直连或可信代理确认的 HTTPS、开发机本地 HTTP 可以建立或使用浏览器会话。
func AllowsBrowserSession(r *http.Request) bool {
	return r != nil && (requestScheme(r) == "https" || LocalHTTP(r))
}

// LocalHTTP 仅允许非生产模式的本机 HTTP 使用开发 Cookie。
// TLS 终止代理应覆盖 X-Forwarded-Proto 并保留外部 Host。
func LocalHTTP(r *http.Request) bool {
	if r == nil || runmode.IsProduct(gmode.Mode()) || requestScheme(r) != "http" {
		return false
	}
	origin, ok := NormalizeOrigin("http://" + r.Host)
	return ok && isLoopbackOrigin(origin)
}
