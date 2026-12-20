package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	memberapi "vogo/api/admin/member"
)

type GrantReq struct {
	g.Meta   `path:"/oauth/platform/grant" method:"post" tags:"会员登录配置"`
	AppID    int64  `json:"appId" v:"required|min:1#member.oauth_app_required|member.oauth_app_required"`
	TenantID string `json:"tenantId" v:"required|max-length:100#common.tenant_id_required|member.oauth_tenant_id_too_long"`
	Enabled  bool   `json:"enabled"`
}

type GrantRes = memberapi.OAuthEmptyRes
