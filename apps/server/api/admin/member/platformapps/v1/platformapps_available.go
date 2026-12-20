package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	memberapi "vogo/api/admin/member"
)

type AvailableReq struct {
	g.Meta `path:"/oauth/platform/available" method:"get" tags:"会员登录配置"`
}

type AvailableRes = memberapi.OAuthListRes
