package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/servercenter"
	"vogo/internal/middleware"
)

// serverCenterRoutes 注册「Server 中心」：只属于平台，整组挂 PlatformOnly。
func serverCenterRoutes(group *ghttp.RouterGroup) {
	group.Group("/server-center", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(servercenter.ServerCenter.ServerNodeList)
		group.Bind(servercenter.ServerCenter.ServerNodeSyncMasterKey)
	})
}
