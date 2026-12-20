package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	configcenterapp "vogo/internal/controller/admin/configcenter/app"
	configcentercluster "vogo/internal/controller/admin/configcenter/cluster"
	configcenterconfigcenter "vogo/internal/controller/admin/configcenter/configcenter"
	configcenterenvironment "vogo/internal/controller/admin/configcenter/environment"
	configcenterinstance "vogo/internal/controller/admin/configcenter/instance"
	configcenteritem "vogo/internal/controller/admin/configcenter/item"
	configcenteritemsynctarget "vogo/internal/controller/admin/configcenter/itemsynctarget"
	configcenternamespace "vogo/internal/controller/admin/configcenter/namespace"
	configcenternamespacelink "vogo/internal/controller/admin/configcenter/namespacelink"
	configcenterpublicnamespace "vogo/internal/controller/admin/configcenter/publicnamespace"
	configcenterrelease "vogo/internal/controller/admin/configcenter/release"
)

// configCenterRoutes 注册配置中心（controller/admin/configcenter）的接口。
func configCenterRoutes(group *ghttp.RouterGroup) {
	group.Group("/config-center", func(group *ghttp.RouterGroup) {
		group.Bind(configcenterapp.NewV1())
		group.Bind(configcenterenvironment.NewV1())
		group.Bind(configcentercluster.NewV1())
		group.Bind(configcenternamespace.NewV1())
		group.Bind(configcenternamespacelink.NewV1())
		group.Bind(configcenterpublicnamespace.NewV1())
		group.Bind(configcenteritem.NewV1())
		group.Bind(configcenteritemsynctarget.NewV1())
		group.Bind(configcenterconfigcenter.NewV1())
		group.Bind(configcenterrelease.NewV1())
		group.Bind(configcenterinstance.NewV1())
	})
}
