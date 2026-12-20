package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// TreeReq 按页取文档目录的一层：上级分类 pid 下公开的文档分类（自己和全部上级都启用；pid 不传或为 0 是顶层，上级本身不公开时
// 为空），按排序号、编号排列。
// 每页最多 50 个，总数只数到 pgmodel.ListTotalCap 个、只能翻到前这些（与门户其他匿名列表相同）；分类下的文档用 DocumentsReq 按页取。
type TreeReq struct {
	g.Meta   `path:"/docs/tree" method:"get" tags:"文档中心" summary:"按层获取公开文档目录"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Pid      int64  `json:"pid" v:"min:0#docs.parent_invalid"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"50" v:"min:1|max:50#common.page_size_too_small|common.page_size_max_50"`
}

type TreeRes struct {
	Items       []DocumentCategoryItem `json:"items"`
	Total       int                    `json:"total"`
	TotalCapped bool                   `json:"totalCapped"`
}
