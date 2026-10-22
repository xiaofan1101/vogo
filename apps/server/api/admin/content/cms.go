package content

import "github.com/gogf/gf/v2/frame/g"

type CmsCategoryListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta   `path:"/category/list" method:"get" tags:"内容分类" summary:"获取内容分类列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"50" v:"min:1|max:100"`
	Keyword  string `json:"keyword"`
	Type     string `json:"type"`
	Status   int    `json:"status" d:"-1"`
}

type CmsCategoryListRes struct {
	Items []CmsCategoryItem `json:"items"`
	Total int               `json:"total"`
}

type CmsCategoryItem struct {
	AuditInfo
	Id     int64  `json:"id,string"`
	Pid    int64  `json:"pid,string"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Type   string `json:"type"`
	Status int    `json:"status"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

type CmsCategoryEditReq struct {
	g.Meta `path:"/category/edit" method:"post" tags:"内容分类" summary:"创建或更新内容分类"`
	Id     int64  `json:"id"`
	Pid    int64  `json:"pid"`
	Name   string `json:"name" v:"required#分类名称不能为空"`
	Slug   string `json:"slug"`
	Type   string `json:"type" d:"article"`
	Status int    `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

type CmsCategoryEditRes struct{}

type CmsCategoryDeleteReq struct {
	g.Meta `path:"/category/delete" method:"post" tags:"内容分类" summary:"删除内容分类"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的内容分类"`
}

type CmsCategoryDeleteRes struct{}

type CmsCategoryStatusReq struct {
	g.Meta `path:"/category/status" method:"post" tags:"内容分类" summary:"修改内容分类状态"`
	Ids    []int64 `json:"ids" v:"required#请选择内容分类"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

type CmsCategoryStatusRes struct{}

type CmsArticleListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta     `path:"/article/list" method:"get" tags:"文章管理" summary:"获取文章列表"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword    string `json:"keyword"`
	CategoryId int64  `json:"categoryId"`
	Type       string `json:"type"`
	Status     int    `json:"status" d:"-1"`
}

type CmsArticleListRes struct {
	Items []CmsArticleItem `json:"items"`
	Total int              `json:"total"`
}

type CmsArticleItem struct {
	AuditInfo
	Id             int64  `json:"id,string"`
	CategoryId     int64  `json:"categoryId,string"`
	CategoryName   string `json:"categoryName"`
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
	CategoryId     int64  `json:"categoryId"`
	Title          string `json:"title" v:"required#文章标题不能为空"`
	Slug           string `json:"slug"`
	Summary        string `json:"summary"`
	Content        string `json:"content"`
	Cover          string `json:"cover"`
	Type           string `json:"type" d:"article"`
	Status         int    `json:"status" d:"0" v:"in:0,1,2#状态值无效"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seoTitle"`
	SeoKeywords    string `json:"seoKeywords"`
	SeoDescription string `json:"seoDescription"`
}

type CmsArticleEditRes struct{}

type CmsArticleDeleteReq struct {
	g.Meta `path:"/article/delete" method:"post" tags:"文章管理" summary:"删除文章"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的文章"`
}

type CmsArticleDeleteRes struct{}

type CmsArticleStatusReq struct {
	g.Meta `path:"/article/status" method:"post" tags:"文章管理" summary:"修改文章状态"`
	Id     int64 `json:"id" v:"required#文章ID不能为空"`
	Status int   `json:"status" v:"required|in:0,1,2#状态不能为空|状态值无效"`
}

type CmsArticleStatusRes struct{}
