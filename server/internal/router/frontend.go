package router

import (
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gres"

	"vogo/internal/middleware"
)

// bindSecurityHeaders 用 HookBeforeServe 钩子给所有响应加安全头：静态文件（前端资源、/admin/ 入口页）
// 不经过 s.Use 注册的中间件，钩子对静态文件和接口同样生效。
func bindSecurityHeaders(s *ghttp.Server) {
	s.BindHookHandler("/*", ghttp.HookBeforeServe, middleware.SecurityHeaders)
}

func bindFrontendRoutes(s *ghttp.Server, portalRoot, adminRoot string) {
	s.SetServerRoot(portalRoot)
	s.AddStaticPath("/admin", adminRoot)
	s.SetIndexFolder(false)
	// Portal and admin are separate product entrypoints. A missing portal is a
	// deployment error and must not silently redirect members into admin login.
	serveRoot := func(r *ghttp.Request) {
		if !serveFrontendIndex(r, portalRoot) {
			r.Response.WriteStatus(http.StatusNotFound)
		}
	}
	s.BindHandler("GET:/", serveRoot)
	s.BindHandler("HEAD:/", serveRoot)
	s.BindStatusHandler(http.StatusNotFound, func(r *ghttp.Request) {
		serveFrontendFallback(r, portalRoot, adminRoot)
	})
}

// frontendAssetExtensions 是构建产物里静态资源的扩展名。缺失的资源返回 404，不回退成入口页：
// 部署后旧页面请求已删除的分包时，浏览器才能按加载失败处理，而不是把 HTML 当脚本执行出错。
var frontendAssetExtensions = map[string]bool{
	".js": true, ".mjs": true, ".css": true, ".map": true, ".json": true, ".wasm": true,
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true, ".ico": true,
	".woff": true, ".woff2": true, ".ttf": true,
}

// serveFrontendFallback 处理没有匹配到路由和静态文件的请求（404 状态处理，在全局中间件之后执行）。
// 接口路径保留 ResponseHandler 写好的 JSON 404，站点文件保留处理器写好的 404；缺失的静态资源返回 404；
// 其余是前端路由，返回对应入口页。
func serveFrontendFallback(r *ghttp.Request, portalRoot, adminRoot string) {
	path := r.URL.Path
	if strings.HasPrefix(path, "/api/") || isSiteFilePath(path) {
		return
	}
	if frontendAssetExtensions[strings.ToLower(gfile.Ext(path))] {
		r.Response.ClearBuffer()
		r.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}
	root := portalRoot
	if path == "/admin" || strings.HasPrefix(path, "/admin/") {
		root = adminRoot
	}
	if !serveFrontendIndex(r, root) {
		r.Response.WriteStatus(http.StatusNotFound)
	}
}

// serveFrontendIndex 按 HTML 返回入口页。先清掉中间件已经写入的内容和响应类型（404 时 ResponseHandler 写的 JSON 信封），
// 入口页不缓存，部署后浏览器总能拿到引用新资源的入口；入口页带 CSP（含页面内联脚本的哈希）。
func serveFrontendIndex(r *ghttp.Request, root string) bool {
	indexPath := gfile.Join(root, "index.html")
	var page []byte
	switch {
	case gres.Contains(indexPath):
		page = gres.GetContent(indexPath)
	case gfile.Exists(indexPath):
		page = gfile.GetBytes(indexPath)
	default:
		return false
	}
	r.Response.ClearBuffer()
	r.Response.Header().Del("Content-Type")
	r.Response.Header().Set("Cache-Control", "no-cache")
	middleware.SetPageContentSecurityPolicy(r, page)
	r.Response.ServeFile(indexPath)
	return true
}
