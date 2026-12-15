package v1

import "github.com/gogf/gf/v2/frame/g"

// DocumentCategoryItem 是文档目录里的一个分类：DocumentCount 是直接挂在这个分类下（不含子分类）已发布的文档数，
// HasChildren 表示它下面有启用的子分类（门户点开时再按 pid 取下一层）。
type DocumentCategoryItem struct {
	Id            int64  `json:"id,string"`
	Pid           int64  `json:"pid,string"`
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	Sort          int    `json:"sort"`
	DocumentCount int    `json:"documentCount"`
	HasChildren   bool   `json:"hasChildren"`
}

// DocumentSummaryItem 是分类文档列表里的一篇文档：只有列表显示用的标题和摘要，正文和 SEO 字段由文档详情返回。
type DocumentSummaryItem struct {
	Id         int64  `json:"id,string"`
	CategoryId int64  `json:"categoryId,string"`
	Title      string `json:"title"`
	Slug       string `json:"slug"`
	Summary    string `json:"summary"`
}

type DocumentItem struct {
	Id             int64  `json:"id,string"`
	CategoryId     int64  `json:"categoryId,string"`
	CategoryName   string `json:"categoryName"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Summary        string `json:"summary"`
	Content        string `json:"content,omitempty"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seoTitle,omitempty"`
	SeoKeywords    string `json:"seoKeywords,omitempty"`
	SeoDescription string `json:"seoDescription,omitempty"`
	PublishedAt    string `json:"publishedAt"`
}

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

type SearchReq struct {
	g.Meta   `path:"/docs/search" method:"get" tags:"文档中心" summary:"搜索公开文档"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Keyword  string `json:"q" v:"max-length:100#common.keyword_too_long"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:50#common.page_size_too_small|common.page_size_max_50"`
}

type SearchRes struct {
	Items []DocumentItem `json:"items"`
	Total int            `json:"total"`
}

type DetailReq struct {
	g.Meta   `path:"/docs/detail" method:"get" tags:"文档中心" summary:"获取公开文档详情"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Slug     string `json:"slug" v:"required|max-length:200#docs.slug_required|docs.slug_too_long"`
}

// DetailRes 是文档详情；CategoryPath 是从顶层到文档所在分类的分类链（含文档所在分类），门户按它逐层展开目录。
// 所在分类自己或上级停用的文档按文档不存在返回；只有分类层数超过上限（32 层）时链为空。
type DetailRes struct {
	Item         DocumentItem           `json:"item"`
	CategoryPath []DocumentCategoryItem `json:"categoryPath"`
}
