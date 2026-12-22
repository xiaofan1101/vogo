package v1

import (
	contentapi "vogo/api/admin/content"
)

// Item 在文章字段基础上增加文档所属分类。
type Item struct {
	contentapi.CmsArticleItem
	CategoryId   int64  `json:"categoryId,string"`
	CategoryName string `json:"categoryName"`
}

type Fields struct {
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
