package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DocumentsReq 按页取一个分类下已发布的文档，顺序与后台文档列表相同（排序号、发布时间倒序、编号倒序）。
// 总数只数到 pgmodel.ListTotalCap 条、只能翻到前这些条；匿名接口不提供精确总数。分类不存在、自己或上级停用、不是文档分类时返回空列表。
type DocumentsReq struct {
	g.Meta     `path:"/docs/documents" method:"get" tags:"文档中心" summary:"按分类分页获取公开文档"`
	TenantId   string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	CategoryId int64  `json:"categoryId" v:"required|min:1#content.category_required|content.category_required"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:50#common.page_size_too_small|common.page_size_max_50"`
}

type DocumentsRes struct {
	Items       []DocumentSummaryItem `json:"items"`
	Total       int                   `json:"total"`
	TotalCapped bool                  `json:"totalCapped"`
}
