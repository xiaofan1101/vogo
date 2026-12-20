package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 续费记录列表请求
type GetListReq struct {
	g.Meta   `path:"/renew-records" method:"get" tags:"租户管理" summary:"获取租户续费记录"`
	TenantId string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

// GetListRes 续费记录列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
