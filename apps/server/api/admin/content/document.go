package content

import "github.com/gogf/gf/v2/frame/g"

type CmsDocumentCategoryItem struct {
	AuditInfo
	Id     int64  `json:"id,string"`
	Pid    int64  `json:"pid,string"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Status int    `json:"status"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

// CmsDocumentItem 在文章字段基础上增加文档所属分类。
type CmsDocumentItem struct {
	CmsArticleItem
	CategoryId   int64  `json:"categoryId,string"`
	CategoryName string `json:"categoryName"`
}

type CmsDocumentCategoryListReq struct {
	g.Meta        `path:"/doc/category/list" method:"get" tags:"文档中心" summary:"获取文档分类列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"100" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword       string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status        int    `json:"status" d:"-1" v:"in:-1,1,2#common.status_invalid"`
}

type CmsDocumentCategoryListRes struct {
	Items []CmsDocumentCategoryItem `json:"items"`
	Total int                       `json:"total"`
}

type CmsDocumentCategorySaveReq struct {
	g.Meta `path:"/doc/category/save" method:"post" tags:"文档中心" summary:"创建或更新文档分类"`
	Id     int64  `json:"id"`
	Pid    int64  `json:"pid"`
	Name   string `json:"name" v:"required|max-length:100#content.category_name_required|content.category_name_too_long"`
	Slug   string `json:"slug" v:"max-length:120#content.category_slug_too_long"`
	Status int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort   *int   `json:"sort"`
	Remark string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

type CmsDocumentCategorySaveRes struct{}

type CmsDocumentCategoryDeleteReq struct {
	g.Meta `path:"/doc/category/delete" method:"post" tags:"文档中心" summary:"删除文档分类"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#content.delete_categories_required|common.batch_limit"`
}

type CmsDocumentCategoryDeleteRes struct{}

type CmsDocumentCategoryStatusReq struct {
	g.Meta `path:"/doc/category/status" method:"post" tags:"文档中心" summary:"修改文档分类状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#content.category_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type CmsDocumentCategoryStatusRes struct{}

type CmsDocumentListReq struct {
	g.Meta     `path:"/doc/list" method:"get" tags:"文档中心" summary:"获取文档列表"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword    string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	CategoryId int64  `json:"categoryId"`
	Status     int    `json:"status" d:"-1" v:"in:-1,0,1,2#common.status_invalid"`
	ExactTotal bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type CmsDocumentListRes struct {
	Items       []CmsDocumentItem `json:"items"`
	Total       int               `json:"total"`
	TotalCapped bool              `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

type CmsDocumentSaveReq struct {
	g.Meta         `path:"/doc/save" method:"post" tags:"文档中心" summary:"创建或更新 Markdown 文档"`
	Id             int64  `json:"id"`
	CategoryId     int64  `json:"categoryId" v:"required#content.category_required"`
	Title          string `json:"title" v:"required|max-length:200#content.document_title_required|content.document_title_too_long"`
	Slug           string `json:"slug" v:"max-length:200#content.document_slug_too_long"`
	Summary        string `json:"summary" v:"max-length:500#content.document_summary_too_long"`
	Content        string `json:"content" v:"max-length:200000#content.document_content_too_long"`
	Status         int    `json:"status" d:"0" v:"in:0,1,2#common.status_invalid"`
	Sort           *int   `json:"sort"`
	SeoTitle       string `json:"seoTitle" v:"max-length:200#content.seo_title_too_long"`
	SeoKeywords    string `json:"seoKeywords" v:"max-length:255#content.seo_keywords_too_long"`
	SeoDescription string `json:"seoDescription" v:"max-length:500#content.seo_description_too_long"`
}

type CmsDocumentSaveRes struct{}

type CmsDocumentDeleteReq struct {
	g.Meta `path:"/doc/delete" method:"post" tags:"文档中心" summary:"删除文档"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#content.delete_documents_required|common.batch_limit"`
}

type CmsDocumentDeleteRes struct{}

type CmsDocumentStatusReq struct {
	g.Meta `path:"/doc/status" method:"post" tags:"文档中心" summary:"修改文档状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	Status int     `json:"status" v:"in:0,1,2#common.status_invalid"`
}

type CmsDocumentStatusRes struct{}
