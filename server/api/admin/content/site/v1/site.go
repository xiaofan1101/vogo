package v1

type Seo struct {
	SeoTitle       string `json:"seoTitle"`
	SeoKeywords    string `json:"seoKeywords"`
	SeoDescription string `json:"seoDescription"`
}

type Section struct {
	Code       string                 `json:"code"`
	Title      string                 `json:"title"`
	Subtitle   string                 `json:"subtitle"`
	Content    string                 `json:"content"`
	Image      string                 `json:"image"`
	LinkUrl    string                 `json:"linkUrl"`
	Extra      map[string]interface{} `json:"extra"`
	Status     int                    `json:"status"`
	Configured bool                   `json:"configured" dc:"是否已保存过该板块"`
	Visible    bool                   `json:"visible" dc:"该板块当前是否在官网展示"`
}
