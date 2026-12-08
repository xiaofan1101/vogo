package router

import (
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"
)

// 站点文件：robots.txt 和 sitemap.xml 由 Server 按请求域名解析租户后动态生成，不是门户构建产物里的静态文件。
const (
	robotsPath  = "/robots.txt"
	sitemapPath = "/sitemap.xml"
)

// bindSiteFileRoutes 把站点文件注册为路由处理器（GET 与 HEAD）。路由先于 404 回退匹配，不会落到门户入口页；
// 不在 /api 下，全局限流按 ratelimit 类别表里的站点文件条目计数，接口门禁和接口文档都不涉及它们。
func bindSiteFileRoutes(s *ghttp.Server, robots, sitemap ghttp.HandlerFunc) {
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		s.BindHandler(method+":"+robotsPath, robots)
		s.BindHandler(method+":"+sitemapPath, sitemap)
	}
}

// isSiteFilePath 判断路径是否是站点文件：处理器返回的 404（解析不到租户）要原样返回，不能被 404 回退改写成门户入口页。
func isSiteFilePath(path string) bool {
	return path == robotsPath || path == sitemapPath
}
