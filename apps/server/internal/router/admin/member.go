package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/member"
)

// memberRoutes 注册会员管理（controller/admin/member）的接口。
func memberRoutes(group *ghttp.RouterGroup) {
	// 会员管理
	group.Group("/member", func(group *ghttp.RouterGroup) {
		group.Bind(member.Member.List)
		group.Bind(member.Member.OAuthHealth)
		group.Bind(member.Member.OAuthRetryRevoke)
		group.Bind(member.Member.OAuthList)
		group.Bind(member.Member.OAuthSave)
		group.Bind(member.Member.OAuthPlatformList)
		group.Bind(member.Member.OAuthPlatformSave)
		group.Bind(member.Member.OAuthAvailable)
		group.Bind(member.Member.OAuthGrant)
		group.Bind(member.Member.OAuthSMSConfig)
		group.Bind(member.Member.OAuthSMSSave)

		group.Bind(member.Member.Edit)
		group.Bind(member.Member.UploadAvatar)
		group.Bind(member.Member.Delete)
		group.Bind(member.Member.SetStatus)
		group.Bind(member.Member.Security)
		group.Bind(member.Member.ManageSecurity)
		group.Bind(member.Member.ResetPassword)
		group.Bind(member.Member.ResetMfa)
		group.Bind(member.Member.ImportCSV)
		group.Bind(member.Member.LevelList)
		group.Bind(member.Member.LevelEdit)
		group.Bind(member.Member.LevelDelete)
		group.Bind(member.Member.LevelStatus)
		group.Bind(member.Member.AdjustPoints)
		group.Bind(member.Member.PointsLogList)
		group.Bind(member.Member.LoginLogList)
		group.Bind(member.Member.SetGroup)
		group.Bind(member.Member.GroupList)
		group.Bind(member.Member.GroupSave)
		group.Bind(member.Member.GroupDelete)
		group.Bind(member.Member.GroupStatus)
		group.Bind(member.Member.MenuList)
		group.Bind(member.Member.MenuSave)
		group.Bind(member.Member.MenuSort)
		group.Bind(member.Member.MenuDelete)
		group.Bind(member.Member.MenuStatus)
		group.Bind(member.Member.BalanceAdjust)
		group.Bind(member.Member.BalanceLogList)
		group.Bind(member.Member.CheckinList)
		group.Bind(member.Member.NoticeList)
		group.Bind(member.Member.NoticeSave)
		group.Bind(member.Member.NoticeDelete)
		group.Bind(member.Member.NoticeStatus)
		group.Bind(member.Member.NoticeRecipientList)
	})
}
