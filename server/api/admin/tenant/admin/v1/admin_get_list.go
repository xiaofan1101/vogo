package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 列出平台可以为其重置密码的租户管理员。
type GetListReq struct {
	g.Meta   `path:"/admins" method:"get" tags:"租户管理" summary:"列出租户管理员" transaction:"service"`
	TenantId string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// GetListRes 租户管理员列表。fallbackAll 为 true 时租户里没有可识别的租户管理员，列出的是全部启用的本地用户。
type GetListRes struct {
	Items       []Item `json:"items"`
	FallbackAll bool   `json:"fallbackAll"`
}
