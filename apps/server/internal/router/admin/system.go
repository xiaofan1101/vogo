package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	systemapps "vogo/internal/controller/admin/system/apps"
	systemapptokens "vogo/internal/controller/admin/system/apptokens"
	systemcalllogs "vogo/internal/controller/admin/system/calllogs"
	systemchanges "vogo/internal/controller/admin/system/changes"
	systemchannels "vogo/internal/controller/admin/system/channels"
	systemconfig "vogo/internal/controller/admin/system/config"
	systemdeleteddata "vogo/internal/controller/admin/system/deleteddata"
	systemdeliveries "vogo/internal/controller/admin/system/deliveries"
	systemdept "vogo/internal/controller/admin/system/dept"
	systemdeptmember "vogo/internal/controller/admin/system/deptmember"
	systemdictdata "vogo/internal/controller/admin/system/dictdata"
	systemdicttype "vogo/internal/controller/admin/system/dicttype"
	systemexporttask "vogo/internal/controller/admin/system/exporttask"
	systemgallery "vogo/internal/controller/admin/system/gallery"
	systemidentitysource "vogo/internal/controller/admin/system/identitysource"
	systeminbox "vogo/internal/controller/admin/system/inbox"
	systemlockscreen "vogo/internal/controller/admin/system/lockscreen"
	systemmenu "vogo/internal/controller/admin/system/menu"
	systemnavigation "vogo/internal/controller/admin/system/navigation"
	systemnotice "vogo/internal/controller/admin/system/notice"
	systemopenapi "vogo/internal/controller/admin/system/openapi"
	systempost "vogo/internal/controller/admin/system/post"
	systempreferences "vogo/internal/controller/admin/system/preferences"
	systemqueue "vogo/internal/controller/admin/system/queue"
	systemreference "vogo/internal/controller/admin/system/reference"
	systemrole "vogo/internal/controller/admin/system/role"
	systemsmstemplates "vogo/internal/controller/admin/system/smstemplates"
	systemstorageconfig "vogo/internal/controller/admin/system/storageconfig"
	systemstoragemigration "vogo/internal/controller/admin/system/storagemigration"
	systemtemplates "vogo/internal/controller/admin/system/templates"
	systemuser "vogo/internal/controller/admin/system/user"
	"vogo/internal/middleware"
)

// systemRoutes 注册系统管理（controller/admin/system）的接口：用户、菜单、部门、岗位、角色、身份源、字典、系统配置、通知中心、开放接口、回收站、导出任务与队列、图库、锁屏、加密主密钥、存储配置、通知公告。
func systemRoutes(group *ghttp.RouterGroup) {
	group.Group("/notification-center", func(group *ghttp.RouterGroup) {
		group.Bind(systemchannels.NewV1())
		group.Bind(systemdeliveries.NewV1())
		group.Bind(systemsmstemplates.NewV1())
		group.Bind(systemtemplates.NewV1())
	})

	group.Group("/open-api", func(group *ghttp.RouterGroup) {
		group.Bind(systemopenapi.NewV1())
		group.Bind(systemapps.NewV1())
		group.Bind(systemapptokens.NewV1())
		group.Bind(systemcalllogs.NewV1())
	})

	group.Group("/reference", func(group *ghttp.RouterGroup) {
		group.Bind(systemreference.NewV1())
	})

	group.Group("/deleted-data", func(group *ghttp.RouterGroup) {
		group.Bind(systemdeleteddata.NewV1())
	})

	group.Group("/user", func(group *ghttp.RouterGroup) {
		group.Bind(systemuser.NewV1())
		group.Bind(systempreferences.NewV1())
	})

	group.Group("/menu", func(group *ghttp.RouterGroup) {
		group.Bind(systemnavigation.NewV1())
	})

	// 菜单结构只由平台维护，租户菜单来自套餐同步
	group.Group("/menu", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(systemmenu.NewV1())
	})
	group.Bind(systemidentitysource.NewV1())
	group.Bind(systemdeptmember.NewV1())

	group.Group("/dept", func(group *ghttp.RouterGroup) {
		group.Bind(systemdept.NewV1())

	})

	group.Group("/post", func(group *ghttp.RouterGroup) {
		group.Bind(systempost.NewV1())
	})

	group.Group("/role", func(group *ghttp.RouterGroup) {
		group.Bind(systemrole.NewV1())
	})

	// 字典管理
	group.Group("/dict-type", func(group *ghttp.RouterGroup) {
		group.Bind(systemdicttype.NewV1())
	})

	group.Group("/dict-data", func(group *ghttp.RouterGroup) {
		group.Bind(systemdictdata.NewV1())
	})

	// 系统配置
	group.Group("/config", func(group *ghttp.RouterGroup) {
		group.Bind(systemconfig.NewV1())
		group.Bind(systemchanges.NewV1())
	})

	// 导出任务
	group.Group("/export-task", func(group *ghttp.RouterGroup) {
		group.Bind(systemexporttask.NewV1())
	})

	// 业务队列统一运维
	group.Group("/queue", func(group *ghttp.RouterGroup) {
		group.Bind(systemqueue.NewV1())
	})

	// 图库：平台租户的图片作为平台内置图片供所有租户只读使用。
	group.Group("/gallery", func(group *ghttp.RouterGroup) {
		group.Bind(systemgallery.NewV1())
	})

	// 锁屏背景：所有登录用户都能读取，锁屏期间也要用。
	group.Group("/lock-screen", func(group *ghttp.RouterGroup) {
		group.Bind(systemlockscreen.NewV1())
	})

	// 存储配置只属于平台。
	group.Group("/storage-config", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(systemstorageconfig.NewV1())
		group.Bind(systemstoragemigration.NewV1())
	})

	// 通知公告
	group.Group("/notice", func(group *ghttp.RouterGroup) {
		group.Bind(systemnotice.NewV1())
		group.Bind(systeminbox.NewV1())
	})
}
