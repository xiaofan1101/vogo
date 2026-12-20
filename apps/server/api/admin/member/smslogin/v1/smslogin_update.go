package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	memberapi "vogo/api/admin/member"
)

type UpdateReq struct {
	g.Meta `path:"/sms-login/config/update" method:"post" tags:"会员登录配置"`
	Config
}

type UpdateRes = memberapi.OAuthEmptyRes
