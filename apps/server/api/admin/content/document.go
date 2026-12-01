package content

import "github.com/gogf/gf/v2/frame/g"

type CmsDocumentTreeReq struct {
	g.Meta `path:"/doc/tree" method:"get" tags:"文档中心" summary:"获取文档目录树数据"`
}

type CmsDocumentTreeRes struct {
	Categories []CmsDocumentCategoryItem `json:"categories"`
	Documents  []CmsDocumentItem         `json:"documents"`
}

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
	g.Meta   `path:"/doc/category/list" method:"get" tags:"文档中心" summary:"获取文档分类列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"100" v:"min:1|max:100"`
	Keyword  string `json:"keyword" v:"max-length:100"`
	Status   int    `json:"status" d:"-1" v:"in:-1,1,2"`
}

type CmsDocumentCategoryListRes struct {
	Items []CmsDocumentCategoryItem `json:"items"`
	Total int                       `json:"total"`
}

type CmsDocumentCategorySaveReq struct {
	g.Meta `path:"/doc/category/save" method:"post" tags:"文档中心" summary:"创建或更新文档分类"`
	Id     int64  `json:"id"`
	Pid    int64  `json:"pid"`
	Name   string `json:"name" v:"required|max-length:100#分类名称不能为空|分类名称不能超过100个字符"`
	Slug   string `json:"slug" v:"max-length:120#分类别名不能超过120个字符"`
	Status int    `json:"status" d:"1" v:"in:1,2"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark" v:"max-length:500"`
}

type CmsDocumentCategorySaveRes struct{}

type CmsDocumentCategoryDeleteReq struct {
	g.Meta `path:"/doc/category/delete" method:"post" tags:"文档中心" summary:"删除文档分类"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的文档分类|单次批量操作最多支持100项"`
}

type CmsDocumentCategoryDeleteRes struct{}

type CmsDocumentCategoryStatusReq struct {
	g.Meta `path:"/doc/category/status" method:"post" tags:"文档中心" summary:"修改文档分类状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择文档分类|单次批量操作最多支持100项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

type CmsDocumentCategoryStatusRes struct{}

type CmsDocumentListReq struct {
	g.Meta     `path:"/doc/list" method:"get" tags:"文档中心" summary:"获取文档列表"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100"`
	Keyword    string `json:"keyword" v:"max-length:100"`
	CategoryId int64  `json:"categoryId"`
	Status     int    `json:"status" d:"-1" v:"in:-1,0,1,2"`
}

type CmsDocumentListRes struct {
	Items []CmsDocumentItem `json:"items"`
	Total int               `json:"total"`
}

type CmsDocumentSaveReq struct {
	g.Meta         `path:"/doc/save" method:"post" tags:"文档中心" summary:"创建或更新 Markdown 文档"`
	Id             int64  `json:"id"`
	CategoryId     int64  `json:"categoryId" v:"required#请选择文档分类"`
	Title          string `json:"title" v:"required|max-length:200#文档标题不能为空|文档标题不能超过200个字符"`
	Slug           string `json:"slug" v:"max-length:200"`
	Summary        string `json:"summary" v:"max-length:500#文档摘要不能超过500个字符"`
	Content        string `json:"content" v:"max-length:200000"`
	Status         int    `json:"status" d:"0" v:"in:0,1,2"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seoTitle" v:"max-length:200"`
	SeoKeywords    string `json:"seoKeywords" v:"max-length:255#SEO 关键词不能超过255个字符"`
	SeoDescription string `json:"seoDescription" v:"max-length:500#SEO 描述不能超过500个字符"`
}

type CmsDocumentSaveRes struct{}

type CmsDocumentDeleteReq struct {
	g.Meta `path:"/doc/delete" method:"post" tags:"文档中心" summary:"删除文档"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的文档|单次批量操作最多支持100项"`
}

type CmsDocumentDeleteRes struct{}

type CmsDocumentStatusReq struct {
	g.Meta `path:"/doc/status" method:"post" tags:"文档中心" summary:"修改文档状态"`
	Id     int64 `json:"id" v:"required#文档ID不能为空"`
	Status int   `json:"status" v:"in:0,1,2#状态值无效"`
}

type CmsDocumentStatusRes struct{}
