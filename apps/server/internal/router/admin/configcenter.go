package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
)

// configCenterRoutes 注册配置中心（controller/admin/configcenter）的接口。
func configCenterRoutes(group *ghttp.RouterGroup) {
	group.Group("/config-center", func(group *ghttp.RouterGroup) {
		group.Bind(admin.ConfigCenter.AppList)
		group.Bind(admin.ConfigCenter.AppSave)
		group.Bind(admin.ConfigCenter.AppDelete)
		group.Bind(admin.ConfigCenter.AppStatus)
		group.Bind(admin.ConfigCenter.EnvironmentList)
		group.Bind(admin.ConfigCenter.EnvironmentSave)
		group.Bind(admin.ConfigCenter.EnvironmentDelete)
		group.Bind(admin.ConfigCenter.ClusterList)
		group.Bind(admin.ConfigCenter.ClusterSave)
		group.Bind(admin.ConfigCenter.ClusterDelete)
		group.Bind(admin.ConfigCenter.NamespaceList)
		group.Bind(admin.ConfigCenter.NamespaceSave)
		group.Bind(admin.ConfigCenter.NamespaceDelete)
		group.Bind(admin.ConfigCenter.NamespaceLinkList)
		group.Bind(admin.ConfigCenter.PublicNamespaceList)
		group.Bind(admin.ConfigCenter.NamespaceLinkSave)
		group.Bind(admin.ConfigCenter.NamespaceLinkDelete)
		group.Bind(admin.ConfigCenter.ItemList)
		group.Bind(admin.ConfigCenter.ItemSave)
		group.Bind(admin.ConfigCenter.ItemDelete)
		group.Bind(admin.ConfigCenter.ItemStatus)
		group.Bind(admin.ConfigCenter.ItemSyncTargetList)
		group.Bind(admin.ConfigCenter.ItemSync)
		group.Bind(admin.ConfigCenter.ItemImport)
		group.Bind(admin.ConfigCenter.ItemExport)
		group.Bind(admin.ConfigCenter.Search)
		group.Bind(admin.ConfigCenter.ReleaseList)
		group.Bind(admin.ConfigCenter.ReleaseDetail)
		group.Bind(admin.ConfigCenter.Publish)
		group.Bind(admin.ConfigCenter.Review)
		group.Bind(admin.ConfigCenter.Rollback)
		group.Bind(admin.ConfigCenter.StopGray)
		group.Bind(admin.ConfigCenter.InstanceList)
	})
}
