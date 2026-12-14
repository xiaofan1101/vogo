package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/servercenter"
	"vogo/internal/middleware"
)

// serverCenterRoutes 注册「Server中心」（节点管理、加密主密钥）：只属于平台，整组挂 PlatformOnly。
func serverCenterRoutes(group *ghttp.RouterGroup) {
	group.Group("/server-center", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(servercenter.ServerCenter.ServerNodeList)
		group.Bind(servercenter.ServerCenter.ServerNodeSyncMasterKeys)
		group.Bind(servercenter.Encryption.Status)
		group.Bind(servercenter.Encryption.Save)
		group.Bind(servercenter.Encryption.GenerateLocalKey)
		group.Bind(servercenter.Encryption.Rewrap)
		group.Bind(servercenter.Encryption.HistoryRemove)
	})
}
