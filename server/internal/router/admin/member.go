package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	memberbalance "vogo/internal/controller/admin/member/balance"
	memberbalancelog "vogo/internal/controller/admin/member/balancelog"
	membercheckin "vogo/internal/controller/admin/member/checkin"
	membergroup "vogo/internal/controller/admin/member/group"
	memberlevel "vogo/internal/controller/admin/member/level"
	memberloginlog "vogo/internal/controller/admin/member/loginlog"
	membermember "vogo/internal/controller/admin/member/member"
	membermenu "vogo/internal/controller/admin/member/menu"
	membernotice "vogo/internal/controller/admin/member/notice"
	memberplatformapps "vogo/internal/controller/admin/member/platformapps"
	memberpoints "vogo/internal/controller/admin/member/points"
	memberpointslog "vogo/internal/controller/admin/member/pointslog"
	memberproviders "vogo/internal/controller/admin/member/providers"
	membersmslogin "vogo/internal/controller/admin/member/smslogin"
)

// memberRoutes 注册会员管理（controller/admin/member）的接口。
func memberRoutes(group *ghttp.RouterGroup) {
	// 会员管理
	group.Group("/member", func(group *ghttp.RouterGroup) {
		group.Bind(membermember.NewV1())
		group.Bind(memberproviders.NewV1())
		group.Bind(memberplatformapps.NewV1())
		group.Bind(membersmslogin.NewV1())

		group.Bind(memberlevel.NewV1())
		group.Bind(memberpoints.NewV1())
		group.Bind(memberpointslog.NewV1())
		group.Bind(memberloginlog.NewV1())
		group.Bind(membergroup.NewV1())
		group.Bind(membermenu.NewV1())
		group.Bind(memberbalance.NewV1())
		group.Bind(memberbalancelog.NewV1())
		group.Bind(membercheckin.NewV1())
		group.Bind(membernotice.NewV1())
	})
}
