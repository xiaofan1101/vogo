package v1

import "github.com/gogf/gf/v2/frame/g"

type DocumentCategoryItem struct {
	Id   int64  `json:"id,string"`
	Pid  int64  `json:"pid,string"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	Sort int    `json:"sort"`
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

type TreeReq struct {
	g.Meta   `path:"/docs/tree" method:"get" tags:"文档中心" summary:"获取公开文档目录"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
}

type TreeRes struct {
	Categories []DocumentCategoryItem `json:"categories"`
	Documents  []DocumentItem         `json:"documents"`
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

type DetailRes struct {
	Item DocumentItem `json:"item"`
}
