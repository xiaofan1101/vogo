package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
	"vogo/internal/middleware"
)

// systemRoutes 注册系统管理（controller/admin/system）的接口：用户、菜单、部门、岗位、角色、身份源、字典、系统配置、通知中心、开放接口、回收站、导出任务与队列、图库、锁屏、加密主密钥、存储配置、通知公告。
func systemRoutes(group *ghttp.RouterGroup) {
	group.Group("/notification-center", func(group *ghttp.RouterGroup) {
		group.Bind(admin.NotificationCenter.Channels)
		group.Bind(admin.NotificationCenter.SaveChannel)
		group.Bind(admin.NotificationCenter.Deliveries)
		group.Bind(admin.NotificationCenter.Retry)
		group.Bind(admin.NotificationCenter.Templates)
		group.Bind(admin.NotificationCenter.MessageTemplates)
		group.Bind(admin.NotificationCenter.SaveMessageTemplate)
		group.Bind(admin.NotificationCenter.PreviewTemplate)
		group.Bind(admin.NotificationCenter.Simulate)
		group.Bind(admin.NotificationCenter.ChannelOptions)
	})

	group.Group("/open-api", func(group *ghttp.RouterGroup) {
		group.Bind(admin.OpenAPI.List)
		group.Bind(admin.OpenAPI.Options)
		group.Bind(admin.OpenAPI.Save)
		group.Bind(admin.OpenAPI.Delete)
		group.Bind(admin.OpenAPI.Tokens)
		group.Bind(admin.OpenAPI.SaveToken)
		group.Bind(admin.OpenAPI.RotateToken)
		group.Bind(admin.OpenAPI.DeleteToken)
	})

	group.Group("/deleted-data", func(group *ghttp.RouterGroup) {
		group.Bind(admin.DeletedData.List)
		group.Bind(admin.DeletedData.Preview)
		group.Bind(admin.DeletedData.Restore)
		group.Bind(admin.DeletedData.Purge)
	})

	group.Group("/user", func(group *ghttp.RouterGroup) {
		group.Bind(admin.User.GetUserInfo)
		group.Bind(admin.User.List)
		group.Bind(admin.User.Edit)
		group.Bind(admin.User.Delete)
		group.Bind(admin.User.SetStatus)
		group.Bind(admin.User.ResetPassword)
		group.Bind(admin.User.SetDept)
		group.Bind(admin.User.Lock)
		group.Bind(admin.User.Unlock)
		group.Bind(admin.User.ImportCSV)
		group.Bind(admin.User.ChangePassword)
		group.Bind(admin.User.MfaStatus)
		group.Bind(admin.User.MfaSetup)
		group.Bind(admin.User.MfaEnable)
		group.Bind(admin.User.MfaDisable)
		group.Bind(admin.User.MfaRecoveryCodes)
		group.Bind(admin.User.MfaReset)
		group.Bind(admin.User.GetProfile)
		group.Bind(admin.User.UpdateProfile)
		group.Bind(admin.User.GetNotificationPreferences)
		group.Bind(admin.User.UpdateNotificationPreferences)
		group.Bind(admin.User.GetPreferences)
		group.Bind(admin.User.UploadAvatar)
		group.Bind(admin.User.SetProfileAvatar)
		group.Bind(admin.User.SavePreferences)
	})

	group.Group("/menu", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Menu.GetAllMenus)
	})

	// 菜单结构只由平台维护，租户菜单来自套餐同步
	group.Group("/menu", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(admin.Menu.List)
		group.Bind(admin.Menu.Edit)
		group.Bind(admin.Menu.Delete)
		group.Bind(admin.Menu.SetStatus)
		group.Bind(admin.Menu.Sort)
	})
	group.Bind(admin.IdentitySource.List)
	group.Bind(admin.IdentitySource.Detail)
	group.Bind(admin.IdentitySource.Metadata)
	group.Bind(admin.IdentitySource.Save)
	group.Bind(admin.IdentitySource.Delete)
	group.Bind(admin.IdentitySource.Status)
	group.Bind(admin.IdentitySource.Test)
	group.Bind(admin.IdentitySource.Preview)
	group.Bind(admin.IdentitySource.Apply)
	group.Bind(admin.Dept.Members)
	group.Bind(admin.Dept.MemberPrimary)
	group.Bind(admin.Dept.MemberAssociate)
	group.Bind(admin.IdentitySource.OrganizationUnits)
	group.Bind(admin.IdentitySource.Accounts)
	group.Bind(admin.IdentitySource.Bind)
	group.Bind(admin.IdentitySource.Revoke)
	group.Bind(admin.IdentitySource.Runs)
	group.Bind(admin.IdentitySource.Items)

	group.Group("/dept", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Dept.List)

		group.Bind(admin.Dept.Edit)
		group.Bind(admin.Dept.Delete)
		group.Bind(admin.Dept.SetStatus)
	})

	group.Group("/post", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Post.List)
		group.Bind(admin.Post.Edit)
		group.Bind(admin.Post.Delete)
		group.Bind(admin.Post.SetStatus)
	})

	group.Group("/role", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Role.List)
		group.Bind(admin.Role.Delete)
		group.Bind(admin.Role.SetStatus)
		group.Bind(admin.Role.AddMembers)
		group.Bind(admin.Role.RemoveMembers)
		group.Bind(admin.Role.Workspace)
		group.Bind(admin.Role.ScopePreview)
		group.Bind(admin.Role.SavePermissions)
	})

	// 字典管理
	group.Group("/dict-type", func(group *ghttp.RouterGroup) {
		group.Bind(admin.DictType.List)
		group.Bind(admin.DictType.Edit)
		group.Bind(admin.DictType.Delete)
		group.Bind(admin.DictType.SetStatus)
		group.Bind(admin.DictType.Export)
		group.Bind(admin.DictType.Import)
	})

	group.Group("/dict-data", func(group *ghttp.RouterGroup) {
		group.Bind(admin.DictData.List)
		group.Bind(admin.DictData.Edit)
		group.Bind(admin.DictData.Delete)
		group.Bind(admin.DictData.SetStatus)
		group.Bind(admin.DictData.Options)
	})

	// 系统配置
	group.Group("/config", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Config.Settings)
		group.Bind(admin.Config.Save)
		group.Bind(admin.Config.Changes)
	})

	// 导出任务
	group.Group("/export-task", func(group *ghttp.RouterGroup) {
		group.Bind(admin.ExportTask.Create)
		group.Bind(admin.ExportTask.List)
		group.Bind(admin.ExportTask.Detail)
		group.Bind(admin.ExportTask.Cancel)
		group.Bind(admin.ExportTask.Retry)
		group.Bind(admin.ExportTask.Download)
	})

	// 业务队列统一运维
	group.Group("/queue", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Queue.Overview)
		group.Bind(admin.Queue.List)
		group.Bind(admin.Queue.Retry)
		group.Bind(admin.Queue.Cancel)
	})

	// 图库：平台租户的图片作为平台内置图片供所有租户只读使用。
	group.Group("/gallery", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Gallery.List)
		group.Bind(admin.Gallery.Create)
		group.Bind(admin.Gallery.Update)
		group.Bind(admin.Gallery.Delete)
	})

	// 锁屏背景：所有登录用户都能读取，锁屏期间也要用。
	group.Group("/lock-screen", func(group *ghttp.RouterGroup) {
		group.Bind(admin.LockScreen.Background)
		group.Bind(admin.LockScreen.Images)
		group.Bind(admin.LockScreen.Preferences)
		group.Bind(admin.LockScreen.SavePreferences)
	})

	// 加密主密钥只属于平台。
	group.Group("/encryption", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(admin.Encryption.Status)
		group.Bind(admin.Encryption.Save)
		group.Bind(admin.Encryption.GenerateLocalKey)
		group.Bind(admin.Encryption.Rewrap)
		group.Bind(admin.Encryption.HistoryRemove)
	})

	// 存储配置只属于平台。
	group.Group("/storage-config", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(admin.StorageConfig.List)
		group.Bind(admin.StorageConfig.Edit)
		group.Bind(admin.StorageConfig.SetDefault)
		group.Bind(admin.StorageConfig.Delete)
		group.Bind(admin.StorageConfig.Test)
		group.Bind(admin.StorageConfig.Usage)
		group.Bind(admin.StorageConfig.Migrate)
		group.Bind(admin.StorageConfig.Migrations)
		group.Bind(admin.StorageConfig.StopMigration)
	})

	// 通知公告
	group.Group("/notice", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Notice.List)
		group.Bind(admin.Notice.Edit)
		group.Bind(admin.Notice.Delete)
		group.Bind(admin.Notice.SetStatus)
		group.Bind(admin.Notice.InboxList)
		group.Bind(admin.Notice.InboxDetail)
		group.Bind(admin.Notice.MarkReadBatch)
		group.Bind(admin.Notice.MarkRead)
		group.Bind(admin.Notice.MarkAllRead)
		group.Bind(admin.Notice.Dismiss)
		group.Bind(admin.Notice.Clear)
		group.Bind(admin.Notice.Stream)
	})
}
