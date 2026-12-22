package v1

// CmsArticleSummaryItem 是首页和文章列表里的文章摘要，不含正文；正文只由文章详情返回。
type CmsArticleSummaryItem struct {
	Id             int64  `json:"id,string"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Summary        string `json:"summary"`
	Cover          string `json:"cover"`
	SeoTitle       string `json:"seoTitle"`
	SeoKeywords    string `json:"seoKeywords"`
	SeoDescription string `json:"seoDescription"`
	PublishedAt    string `json:"publishedAt"`
}

type CmsArticleItem struct {
	CmsArticleSummaryItem
	Content string `json:"content"`
}

// PortalHomeSeo 是官网首页的 SEO 设置；都为空时用站点名称和默认描述。
type PortalHomeSeo struct {
	SeoTitle       string `json:"seoTitle"`
	SeoKeywords    string `json:"seoKeywords"`
	SeoDescription string `json:"seoDescription"`
}

type CmsBlockItem struct {
	Code     string                 `json:"code"`
	Title    string                 `json:"title"`
	Subtitle string                 `json:"subtitle"`
	Content  string                 `json:"content"`
	Image    string                 `json:"image"`
	LinkUrl  string                 `json:"linkUrl"`
	Extra    map[string]interface{} `json:"extra"`
}
