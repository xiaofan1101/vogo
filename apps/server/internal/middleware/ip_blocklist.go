package middleware

import (
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/ipallowlist"
)

// 全局 IP 黑名单分两层拦截，用同一份名单（systemconfig.Config().IPBlocklist，进程内缓存）和同一个客户端 IP
// （按可信代理识别，客户端自带的转发头不能绕过）：
//   - IPBlocklist 是全局中间件，拦 /api 下的接口和动态生成的页面，按统一格式返回 403；
//   - BlockListedPages 包在服务器最外层，拦页面和静态文件（GoFrame 直接返回、不经过中间件的那部分），返回 403 和一行文字。

// IPBlocklist 是全局中间件，紧跟在统一响应之后：名单里的地址访问接口返回 403，在限流、认证、查库之前拒绝。
// list 每次请求调用一次，测试可替换。
func IPBlocklist(list func(context.Context) ipallowlist.List) ghttp.HandlerFunc {
	return func(r *ghttp.Request) {
		if list(r.GetCtx()).Contains(bizctx.ClientIP(r.GetCtx())) {
			r.SetError(inputerror.New(consts.CodeNoPermission, ipBlockedKey))
			return
		}
		r.Middleware.Next()
	}
}

const ipBlockedKey = "access.ip_blocked"

// BlockListedPages 包在服务器的请求处理外面：名单里的地址请求 /api 以外的路径（页面、静态文件）时直接返回 403 和一行文字
// （按浏览器语言），不进入服务器；/api 下的请求交给 IPBlocklist 中间件，按统一格式返回。
func BlockListedPages(next http.HandlerFunc, list func(context.Context) ipallowlist.List) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || !list(r.Context()).Contains(clientIPResolver.Load().Resolve(r)) {
			next(w, r)
			return
		}
		lang := i18n.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, i18n.Text(lang, ipBlockedKey, nil))
	}
}
