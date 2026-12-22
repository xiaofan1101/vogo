package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	tenantapi "vogo/api/admin/tenant"
)

// UpdateReq 租户配额覆盖请求
type UpdateReq struct {
	g.Meta   `path:"/quota" method:"post" tags:"租户管理" summary:"更新租户配额覆盖"`
	TenantId string                       `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	Quotas   []tenantapi.TenantQuotaParam `json:"quotas" v:"max-length:20#tenant.quota_items_too_many"`
}

// UpdateRes 租户配额覆盖响应
type UpdateRes struct{}
