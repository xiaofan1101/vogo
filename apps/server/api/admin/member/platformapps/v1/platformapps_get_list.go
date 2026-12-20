package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	memberapi "vogo/api/admin/member"
)

type GetListReq struct {
	g.Meta `path:"/oauth/platform/apps" method:"get" tags:"会员登录配置"`
}

type GetListRes = memberapi.OAuthListRes
