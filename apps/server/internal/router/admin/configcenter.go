package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/configcenter"
)

// configCenterRoutes 注册配置中心（controller/admin/configcenter）的接口。
func configCenterRoutes(group *ghttp.RouterGroup) {
	group.Group("/config-center", func(group *ghttp.RouterGroup) {
		group.Bind(configcenter.ConfigCenter.AppList)
		group.Bind(configcenter.ConfigCenter.AppSave)
		group.Bind(configcenter.ConfigCenter.AppDelete)
		group.Bind(configcenter.ConfigCenter.AppStatus)
		group.Bind(configcenter.ConfigCenter.EnvironmentList)
		group.Bind(configcenter.ConfigCenter.EnvironmentSave)
		group.Bind(configcenter.ConfigCenter.EnvironmentDelete)
		group.Bind(configcenter.ConfigCenter.ClusterList)
		group.Bind(configcenter.ConfigCenter.ClusterSave)
		group.Bind(configcenter.ConfigCenter.ClusterDelete)
		group.Bind(configcenter.ConfigCenter.NamespaceList)
		group.Bind(configcenter.ConfigCenter.NamespaceSave)
		group.Bind(configcenter.ConfigCenter.NamespaceDelete)
		group.Bind(configcenter.ConfigCenter.NamespaceLinkList)
		group.Bind(configcenter.ConfigCenter.PublicNamespaceList)
		group.Bind(configcenter.ConfigCenter.NamespaceLinkSave)
		group.Bind(configcenter.ConfigCenter.NamespaceLinkDelete)
		group.Bind(configcenter.ConfigCenter.ItemList)
		group.Bind(configcenter.ConfigCenter.ItemSave)
		group.Bind(configcenter.ConfigCenter.ItemDelete)
		group.Bind(configcenter.ConfigCenter.ItemStatus)
		group.Bind(configcenter.ConfigCenter.ItemSyncTargetList)
		group.Bind(configcenter.ConfigCenter.ItemSync)
		group.Bind(configcenter.ConfigCenter.ItemImport)
		group.Bind(configcenter.ConfigCenter.ItemExport)
		group.Bind(configcenter.ConfigCenter.Search)
		group.Bind(configcenter.ConfigCenter.ReleaseList)
		group.Bind(configcenter.ConfigCenter.ReleaseDetail)
		group.Bind(configcenter.ConfigCenter.Publish)
		group.Bind(configcenter.ConfigCenter.Review)
		group.Bind(configcenter.ConfigCenter.Rollback)
		group.Bind(configcenter.ConfigCenter.StopGray)
		group.Bind(configcenter.ConfigCenter.InstanceList)
	})
}
