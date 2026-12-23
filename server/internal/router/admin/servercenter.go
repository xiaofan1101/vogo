package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	servercenterencryption "vogo/internal/controller/admin/servercenter/encryption"
	servercenternodes "vogo/internal/controller/admin/servercenter/nodes"
	"vogo/internal/middleware"
)

// serverCenterRoutes 注册「Server中心」（Server节点、加密主密钥）：只属于平台，整组挂 PlatformOnly。
func serverCenterRoutes(group *ghttp.RouterGroup) {
	group.Group("/server-center", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(servercenternodes.NewV1())
		group.Bind(servercenterencryption.NewV1())
	})
}
