package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
)

// memberRoutes 注册会员管理（controller/admin/member）的接口。
func memberRoutes(group *ghttp.RouterGroup) {
	// 会员管理
	group.Group("/member", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Member.List)
		group.Bind(admin.Member.OAuthHealth)
		group.Bind(admin.Member.OAuthRetryRevoke)
		group.Bind(admin.Member.OAuthList)
		group.Bind(admin.Member.OAuthSave)
		group.Bind(admin.Member.OAuthPlatformList)
		group.Bind(admin.Member.OAuthPlatformSave)
		group.Bind(admin.Member.OAuthAvailable)
		group.Bind(admin.Member.OAuthGrant)
		group.Bind(admin.Member.OAuthSMSConfig)
		group.Bind(admin.Member.OAuthSMSSave)

		group.Bind(admin.Member.Edit)
		group.Bind(admin.Member.UploadAvatar)
		group.Bind(admin.Member.Delete)
		group.Bind(admin.Member.SetStatus)
		group.Bind(admin.Member.ResetPassword)
		group.Bind(admin.Member.ResetMfa)
		group.Bind(admin.Member.ImportCSV)
		group.Bind(admin.Member.LevelList)
		group.Bind(admin.Member.LevelEdit)
		group.Bind(admin.Member.LevelDelete)
		group.Bind(admin.Member.LevelStatus)
		group.Bind(admin.Member.AdjustPoints)
		group.Bind(admin.Member.PointsLogList)
		group.Bind(admin.Member.LoginLogList)
		group.Bind(admin.Member.SetGroup)
		group.Bind(admin.Member.GroupList)
		group.Bind(admin.Member.GroupSave)
		group.Bind(admin.Member.GroupDelete)
		group.Bind(admin.Member.GroupStatus)
		group.Bind(admin.Member.MenuList)
		group.Bind(admin.Member.MenuSave)
		group.Bind(admin.Member.MenuDelete)
		group.Bind(admin.Member.MenuStatus)
		group.Bind(admin.Member.BalanceAdjust)
		group.Bind(admin.Member.BalanceLogList)
		group.Bind(admin.Member.CheckinList)
		group.Bind(admin.Member.NoticeList)
		group.Bind(admin.Member.NoticeSave)
		group.Bind(admin.Member.NoticeDelete)
		group.Bind(admin.Member.NoticeStatus)
		group.Bind(admin.Member.NoticeRecipientList)
	})
}
