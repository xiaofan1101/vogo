package content

import "github.com/gogf/gf/v2/frame/g"

type CmsArticleListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta   `path:"/article/list" method:"get" tags:"文章管理" summary:"获取文章列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword  string `json:"keyword" v:"max-length:100#关键字不能超过100个字符"`
	Type     string `json:"type" v:"max-length:32#文章类型不能超过32个字符"`
	Status   int    `json:"status" d:"-1"`
}

type CmsArticleListRes struct {
	Items []CmsArticleItem `json:"items"`
	Total int              `json:"total"`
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
	Title          string `json:"title" v:"required|max-length:200#文章标题不能为空|文章标题不能超过200个字符"`
	Slug           string `json:"slug" v:"max-length:220#文章别名不能超过220个字符"`
	Summary        string `json:"summary" v:"max-length:500#文章摘要不能超过500个字符"`
	Content        string `json:"content" v:"max-length:200000#文章正文不能超过200000个字符"`
	Cover          string `json:"cover" v:"max-length:512#封面地址不能超过512个字符"`
	Type           string `json:"type" v:"max-length:32#文章类型不能超过32个字符" d:"article"`
	Status         int    `json:"status" d:"0" v:"in:0,1,2#状态值无效"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seoTitle" v:"max-length:200#SEO 标题不能超过200个字符"`
	SeoKeywords    string `json:"seoKeywords" v:"max-length:255#SEO 关键词不能超过255个字符"`
	SeoDescription string `json:"seoDescription" v:"max-length:500#SEO 描述不能超过500个字符"`
}

type CmsArticleEditRes struct{}

type CmsArticleDeleteReq struct {
	g.Meta `path:"/article/delete" method:"post" tags:"文章管理" summary:"删除文章"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的文章|单次批量操作最多支持100项"`
}

type CmsArticleDeleteRes struct{}

type CmsArticleStatusReq struct {
	g.Meta `path:"/article/status" method:"post" tags:"文章管理" summary:"修改文章状态"`
	Id     int64 `json:"id" v:"required#文章ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1,2#状态不能为空|状态值无效"`
}

type CmsArticleStatusRes struct{}
