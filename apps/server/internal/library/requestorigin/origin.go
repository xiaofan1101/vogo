package requestorigin

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/genv"
)

const allowedOriginsEnvName = "VOGO_CORS_ALLOWED_ORIGINS"

// ConfiguredOrigins returns the exact browser origins that may call the API
// cross-origin. A wildcard is deliberately unsupported because authenticated
// requests carry credentials.
func ConfiguredOrigins(ctx context.Context) []string {
	if raw := strings.TrimSpace(genv.Get(allowedOriginsEnvName).String()); raw != "" {
		return splitOrigins(raw)
	}
	return normalizeOrigins(g.Cfg().MustGet(ctx, "server.cors.allowedOrigins").Strings())
}

func splitOrigins(raw string) []string {
	return normalizeOrigins(strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	}))
}

func normalizeOrigins(origins []string) []string {
	result := make([]string, 0, len(origins))
	seen := make(map[string]struct{}, len(origins))
	for _, item := range origins {
		normalized, ok := normalizeOrigin(item)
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

// IsConfiguredOrigin reports whether origin exactly matches one of the
// deployment-configured origins. It never consults a request Host, so it is
// safe where the Host header is client-controlled.
func IsConfiguredOrigin(ctx context.Context, origin string) bool {
	normalized, ok := normalizeOrigin(origin)
	return ok && slices.Contains(ConfiguredOrigins(ctx), normalized)
}

// IsTrustedRequest checks a browser Origin against the configured exact
// allowlist and the request's own origin.
func IsTrustedRequest(ctx context.Context, request *http.Request) bool {
	if request == nil {
		return false
	}
	return IsTrustedOrigin(
		request.Header.Get("Origin"),
		request.Host,
		requestScheme(request),
		ConfiguredOrigins(ctx),
	)
}

// IsTrustedOrigin performs an exact origin comparison. It intentionally does
// not accept domain suffixes, paths, opaque origins, or wildcard entries.
func IsTrustedOrigin(origin, requestHost, requestScheme string, allowedOrigins []string) bool {
	normalizedOrigin, ok := normalizeOrigin(origin)
	if !ok {
		return false
	}

	requestOrigin, ok := normalizeOrigin(requestScheme + "://" + requestHost)
	if ok && normalizedOrigin == requestOrigin {
		return true
	}
	for _, allowed := range normalizeOrigins(allowedOrigins) {
		if normalizedOrigin == allowed {
			return true
		}
	}
	return false
}

func requestScheme(request *http.Request) string {
	if forwarded := strings.TrimSpace(strings.Split(request.Header.Get("X-Forwarded-Proto"), ",")[0]); forwarded == "http" || forwarded == "https" {
		return forwarded
	}
	if request.TLS != nil {
		return "https"
	}
	return "http"
}

func normalizeOrigin(value string) (string, bool) {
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
