package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	memberapi "vogo/api/admin/member"
)

type RetryRevokeReq struct {
	g.Meta `path:"/oauth/revoke/retry" method:"post" tags:"会员登录配置"`
	ID     int64 `json:"id" v:"required|min:1#member.oauth_revocation_required|member.oauth_revocation_required"`
}

type RetryRevokeRes = memberapi.OAuthEmptyRes
