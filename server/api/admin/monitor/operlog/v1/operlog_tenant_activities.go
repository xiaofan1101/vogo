package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// TenantActivitiesReq 租户最近操作请求：租户详情里平台对这个租户做过的最近操作。
type TenantActivitiesReq struct {
	g.Meta   `path:"/tenant-activities" method:"get" tags:"操作日志管理" summary:"获取租户最近操作"`
	TenantId string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// TenantActivitiesRes 租户最近操作响应，最新的在前，最多 10 条。
type TenantActivitiesRes struct {
	Items []TenantActivityItem `json:"items"`
}
