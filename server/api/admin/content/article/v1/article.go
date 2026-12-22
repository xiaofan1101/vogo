package v1

type Fields struct {
	Title          string `json:"title" v:"required|max-length:200#content.article_title_required|content.article_title_too_long"`
	Slug           string `json:"slug" v:"max-length:220#content.article_slug_too_long"`
	Summary        string `json:"summary" v:"max-length:500#content.article_summary_too_long"`
	Content        string `json:"content" v:"max-length:200000#content.article_content_too_long"`
	Cover          string `json:"cover" v:"max-length:512#content.cover_too_long"`
	Status         int    `json:"status" d:"0" v:"in:0,1,2#common.status_invalid"`
	Sort           *int   `json:"sort"`
	SeoTitle       string `json:"seoTitle" v:"max-length:200#content.seo_title_too_long"`
	SeoKeywords    string `json:"seoKeywords" v:"max-length:255#content.seo_keywords_too_long"`
	SeoDescription string `json:"seoDescription" v:"max-length:500#content.seo_description_too_long"`
}
