package content

import "github.com/gogf/gf/v2/frame/g"

type CmsArticleListReq struct {
	Filters     string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo   string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta     `path:"/article/list" method:"get" tags:"文章管理" summary:"获取文章列表"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword    string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status     int    `json:"status" d:"-1"`
	ExactTotal bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type CmsArticleListRes struct {
	Items       []CmsArticleItem `json:"items"`
	Total       int              `json:"total"`
	TotalCapped bool             `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

type CmsArticleItem struct {
	AuditInfo
	Id             int64  `json:"id,string"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Summary        string `json:"summary"`
	Content        string `json:"content"`
	Cover          string `json:"cover"`
	Type           string `json:"type"`
	Status         int    `json:"status"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seoTitle"`
	SeoKeywords    string `json:"seoKeywords"`
	SeoDescription string `json:"seoDescription"`
	PublishedAt    string `json:"publishedAt"`
}

type CmsArticleEditReq struct {
	g.Meta         `path:"/article/edit" method:"post" tags:"文章管理" summary:"创建或更新文章"`
	Id             int64  `json:"id"`
	Title          string `json:"title" v:"required|max-length:200#content.article_title_required|content.article_title_too_long"`
	Slug           string `json:"slug" v:"max-length:220#content.article_slug_too_long"`
	Summary        string `json:"summary" v:"max-length:500#content.article_summary_too_long"`
	Content        string `json:"content" v:"max-length:200000#content.article_content_too_long"`
	Cover          string `json:"cover" v:"max-length:512#content.cover_too_long"`
	Status         int    `json:"status" d:"0" v:"in:0,1,2#common.status_invalid"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seoTitle" v:"max-length:200#content.seo_title_too_long"`
	SeoKeywords    string `json:"seoKeywords" v:"max-length:255#content.seo_keywords_too_long"`
	SeoDescription string `json:"seoDescription" v:"max-length:500#content.seo_description_too_long"`
}

type CmsArticleEditRes struct{}

type CmsArticleDeleteReq struct {
	g.Meta `path:"/article/delete" method:"post" tags:"文章管理" summary:"删除文章"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#content.delete_articles_required|common.batch_limit"`
}

type CmsArticleDeleteRes struct{}

type CmsArticleStatusReq struct {
	g.Meta `path:"/article/status" method:"post" tags:"文章管理" summary:"修改文章状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:0,1,2#common.status_required|common.status_invalid"`
}

type CmsArticleStatusRes struct{}
