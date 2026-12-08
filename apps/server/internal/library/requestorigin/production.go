package requestorigin

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	"vogo/internal/library/runmode"
)

// ValidateConfiguredOrigins 在启动时检查跨域白名单（含 VOGO_CORS_ALLOWED_ORIGINS 覆盖后的值）。
func ValidateConfiguredOrigins(ctx context.Context, mode string) error {
	return ValidateOriginsForMode(mode, ConfiguredOrigins(ctx))
}

// ValidateOriginsForMode 在生产模式下拒绝本机来源（localhost、*.localhost、127.0.0.0/8、::1）。
// 后台和门户与 API 同源部署时白名单留空即可，同源请求不需要列入。
func ValidateOriginsForMode(mode string, origins []string) error {
	if !runmode.IsProduct(mode) {
		return nil
	}
	for _, origin := range origins {
		if isLoopbackOrigin(origin) {
			return fmt.Errorf("生产模式的跨域白名单 server.cors.allowedOrigins（或 %s）不能包含本机地址 %s", allowedOriginsEnvName, origin)
		}
	}
	return nil
}

func isLoopbackOrigin(origin string) bool {
	parsed, err := url.Parse(strings.TrimSpace(origin))
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
