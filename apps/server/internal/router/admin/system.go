package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/system"
	"vogo/internal/middleware"
)

// systemRoutes 注册系统管理（controller/admin/system）的接口：用户、菜单、部门、岗位、角色、身份源、字典、系统配置、通知中心、开放接口、回收站、导出任务与队列、图库、锁屏、加密主密钥、存储配置、通知公告。
func systemRoutes(group *ghttp.RouterGroup) {
	group.Group("/notification-center", func(group *ghttp.RouterGroup) {
		group.Bind(system.NotificationCenter.Channels)
		group.Bind(system.NotificationCenter.SaveChannel)
		group.Bind(system.NotificationCenter.Deliveries)
		group.Bind(system.NotificationCenter.Retry)
		group.Bind(system.NotificationCenter.Templates)
		group.Bind(system.NotificationCenter.MessageTemplates)
		group.Bind(system.NotificationCenter.TemplateStatus)
		group.Bind(system.NotificationCenter.SaveMessageTemplate)
		group.Bind(system.NotificationCenter.PreviewTemplate)
		group.Bind(system.NotificationCenter.Simulate)
		group.Bind(system.NotificationCenter.ChannelOptions)
	})

	group.Group("/open-api", func(group *ghttp.RouterGroup) {
		group.Bind(system.OpenAPI.List)
		group.Bind(system.OpenAPI.Options)
		group.Bind(system.OpenAPI.Save)
		group.Bind(system.OpenAPI.Delete)
		group.Bind(system.OpenAPI.Tokens)
		group.Bind(system.OpenAPI.SaveToken)
		group.Bind(system.OpenAPI.RotateToken)
		group.Bind(system.OpenAPI.DeleteToken)
	})

	group.Group("/reference", func(group *ghttp.RouterGroup) {
		group.Bind(system.Reference.Options)
	})

	group.Group("/deleted-data", func(group *ghttp.RouterGroup) {
		group.Bind(system.DeletedData.List)
		group.Bind(system.DeletedData.Preview)
		group.Bind(system.DeletedData.Restore)
		group.Bind(system.DeletedData.Purge)
	})

	group.Group("/user", func(group *ghttp.RouterGroup) {
		group.Bind(system.User.GetUserInfo)
		group.Bind(system.User.List)
		group.Bind(system.User.Edit)
		group.Bind(system.User.Delete)
		group.Bind(system.User.SetStatus)
		group.Bind(system.User.PasswordChangeRequest)
		group.Bind(system.User.Security)
		group.Bind(system.User.ManageSecurity)
		group.Bind(system.User.VerifyContact)
		group.Bind(system.User.ResetPassword)
		group.Bind(system.User.SetDept)
		group.Bind(system.User.Lock)
		group.Bind(system.User.Unlock)
		group.Bind(system.User.RestoreRenameHandled)
		group.Bind(system.User.ImportCSV)
		group.Bind(system.User.ChangePassword)
		group.Bind(system.User.MfaStatus)
		group.Bind(system.User.MfaSetup)
		group.Bind(system.User.MfaEnable)
		group.Bind(system.User.MfaDisable)
		group.Bind(system.User.MfaRecoveryCodes)
		group.Bind(system.User.MfaReset)
		group.Bind(system.User.GetProfile)
		group.Bind(system.User.UpdateProfile)
		group.Bind(system.User.GetNotificationPreferences)
		group.Bind(system.User.UpdateNotificationPreferences)
		group.Bind(system.User.GetPreferences)
		group.Bind(system.User.UploadAvatar)
		group.Bind(system.User.SetProfileAvatar)
		group.Bind(system.User.SavePreferences)
	})

	group.Group("/menu", func(group *ghttp.RouterGroup) {
		group.Bind(system.Menu.GetAllMenus)
	})

	// 菜单结构只由平台维护，租户菜单来自套餐同步
	group.Group("/menu", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(system.Menu.List)
		group.Bind(system.Menu.Edit)
		group.Bind(system.Menu.Delete)
		group.Bind(system.Menu.SetStatus)
		group.Bind(system.Menu.Sort)
	})
	group.Bind(system.IdentitySource.List)
	group.Bind(system.IdentitySource.Detail)
	group.Bind(system.IdentitySource.Metadata)
	group.Bind(system.IdentitySource.Save)
	group.Bind(system.IdentitySource.Delete)
	group.Bind(system.IdentitySource.Status)
	group.Bind(system.IdentitySource.Test)
	group.Bind(system.IdentitySource.Preview)
	group.Bind(system.IdentitySource.Apply)
	group.Bind(system.Dept.Members)
	group.Bind(system.Dept.MemberPrimary)
	group.Bind(system.Dept.MemberAssociate)
	group.Bind(system.IdentitySource.OrganizationUnits)
	group.Bind(system.IdentitySource.Accounts)
	group.Bind(system.IdentitySource.Bind)
	group.Bind(system.IdentitySource.Revoke)
	group.Bind(system.IdentitySource.Runs)
	group.Bind(system.IdentitySource.Items)

	group.Group("/dept", func(group *ghttp.RouterGroup) {
		group.Bind(system.Dept.List)

		group.Bind(system.Dept.Edit)
		group.Bind(system.Dept.Sort)
		group.Bind(system.Dept.Delete)
		group.Bind(system.Dept.SetStatus)
	})

	group.Group("/post", func(group *ghttp.RouterGroup) {
		group.Bind(system.Post.List)
		group.Bind(system.Post.Edit)
		group.Bind(system.Post.Delete)
		group.Bind(system.Post.SetStatus)
	})

	group.Group("/role", func(group *ghttp.RouterGroup) {
		group.Bind(system.Role.List)
		group.Bind(system.Role.Delete)
		group.Bind(system.Role.SetStatus)
		group.Bind(system.Role.AddMembers)
		group.Bind(system.Role.RemoveMembers)
		group.Bind(system.Role.Workspace)
		group.Bind(system.Role.ScopePreview)
		group.Bind(system.Role.SavePermissions)
	})

	// 字典管理
	group.Group("/dict-type", func(group *ghttp.RouterGroup) {
		group.Bind(system.DictType.List)
		group.Bind(system.DictType.Edit)
		group.Bind(system.DictType.Delete)
		group.Bind(system.DictType.SetStatus)
		group.Bind(system.DictType.Export)
		group.Bind(system.DictType.Import)
	})

	group.Group("/dict-data", func(group *ghttp.RouterGroup) {
		group.Bind(system.DictData.List)
		group.Bind(system.DictData.Edit)
		group.Bind(system.DictData.Delete)
		group.Bind(system.DictData.SetStatus)
		group.Bind(system.DictData.Options)
	})

	// 系统配置
	group.Group("/config", func(group *ghttp.RouterGroup) {
		group.Bind(system.Config.Settings)
		group.Bind(system.Config.Save)
		group.Bind(system.Config.Changes)
	})

	// 导出任务
	group.Group("/export-task", func(group *ghttp.RouterGroup) {
		group.Bind(system.ExportTask.Preview)
		group.Bind(system.ExportTask.Create)
		group.Bind(system.ExportTask.List)
		group.Bind(system.ExportTask.Detail)
		group.Bind(system.ExportTask.Cancel)
		group.Bind(system.ExportTask.Retry)
		group.Bind(system.ExportTask.Download)
	})

	// 业务队列统一运维
	group.Group("/queue", func(group *ghttp.RouterGroup) {
		group.Bind(system.Queue.Overview)
		group.Bind(system.Queue.List)
		group.Bind(system.Queue.Retry)
		group.Bind(system.Queue.Cancel)
	})

	// 图库：平台租户的图片作为平台内置图片供所有租户只读使用。
	group.Group("/gallery", func(group *ghttp.RouterGroup) {
		group.Bind(system.Gallery.List)
		group.Bind(system.Gallery.Create)
		group.Bind(system.Gallery.Update)
		group.Bind(system.Gallery.Delete)
	})

	// 锁屏背景：所有登录用户都能读取，锁屏期间也要用。
	group.Group("/lock-screen", func(group *ghttp.RouterGroup) {
		group.Bind(system.LockScreen.Background)
		group.Bind(system.LockScreen.Images)
		group.Bind(system.LockScreen.Preferences)
		group.Bind(system.LockScreen.SavePreferences)
	})

	// 存储配置只属于平台。
	group.Group("/storage-config", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.PlatformOnly)
		group.Bind(system.StorageConfig.List)
		group.Bind(system.StorageConfig.Edit)
		group.Bind(system.StorageConfig.SetDefault)
		group.Bind(system.StorageConfig.Delete)
		group.Bind(system.StorageConfig.Test)
		group.Bind(system.StorageConfig.Usage)
		group.Bind(system.StorageConfig.Migrate)
		group.Bind(system.StorageConfig.Migrations)
		group.Bind(system.StorageConfig.StopMigration)
	})

	// 通知公告
	group.Group("/notice", func(group *ghttp.RouterGroup) {
		group.Bind(system.Notice.List)
		group.Bind(system.Notice.Edit)
		group.Bind(system.Notice.Delete)
		group.Bind(system.Notice.SetStatus)
		group.Bind(system.Notice.InboxList)
		group.Bind(system.Notice.InboxDetail)
		group.Bind(system.Notice.MarkReadBatch)
		group.Bind(system.Notice.MarkRead)
		group.Bind(system.Notice.MarkAllRead)
		group.Bind(system.Notice.Dismiss)
		group.Bind(system.Notice.Clear)
		group.Bind(system.Notice.Stream)
	})
}
