package requestorigin

import (
	"context"
	"net"
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/utility/runmode"
)

// ValidateOriginsForMode 在生产模式下拒绝本机来源（localhost、*.localhost、127.0.0.0/8、::1），保存跨域白名单时调用。
// 后台和门户与 API 同源部署时白名单留空即可，同源请求不需要列入；开发模式自动允许本机来源，也不需要列入。
func ValidateOriginsForMode(mode string, origins []string) error {
	if !runmode.IsProduct(mode) {
		return nil
	}
	for _, origin := range origins {
		if isLoopbackOrigin(origin) {
			return gerror.Newf("生产模式的跨域白名单不能包含本机地址 %s", origin)
		}
	}
	return nil
}

// withoutLoopbackOrigins 去掉本机地址并记一条警告。生产模式下本机来源的页面（本地开发服务器、本机任意程序起的网页）
// 不能带着用户凭据调接口；名单里出现本机地址通常是从开发库恢复的数据，保存时的校验拦不住它。
func withoutLoopbackOrigins(ctx context.Context, origins []string) []string {
	kept := make([]string, 0, len(origins))
	var ignored []string
	for _, origin := range origins {
		if isLoopbackOrigin(origin) {
			ignored = append(ignored, origin)
			continue
		}
		kept = append(kept, origin)
	}
	if len(ignored) > 0 {
		g.Log().Warningf(ctx, "生产模式不允许本机来源跨域，已忽略后台跨域白名单里的本机地址 origins=%s", strings.Join(ignored, ","))
	}
	return kept
}

// IsLoopback 判断来源是不是本机地址（localhost、*.localhost、127.0.0.0/8、::1）。
func IsLoopback(origin string) bool { return isLoopbackOrigin(origin) }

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
