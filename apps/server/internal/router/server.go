package router

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	content "vogo/internal/controller/api/content/v1"
)

// NewServer 创建 HTTP 服务，并挂上不经过中间件的部分：所有响应的安全头钩子、前端页面与静态文件、robots.txt 和 sitemap.xml。
// 接口路由和全局中间件由 Bind 注册；两步之间由 cmd 的启动流程完成数据目录、加密主密钥和运行配置的初始化。
func NewServer() *ghttp.Server {
	s := g.Server()
	s.SetDumpRouterMap(false)
	// 请求体上限由系统配置决定（RequestBodyLimit 中间件），关闭框架固定的 8 MB 上限。
	s.SetClientMaxBodySize(0)
	bindSecurityHeaders(s)
	bindFrontendRoutes(s, "resource/public/portal", "resource/public/admin")
	bindSiteFileRoutes(s, content.Portal.Robots, content.Portal.Sitemap)
	return s
}
