package model

// CmsSiteSectionInput 是官网首页单个板块的写入内容，结构化字段放在 Extra。
type CmsSiteSectionInput struct {
	Code     string
	Title    string
	Subtitle string
	Content  string
	Image    string
	LinkUrl  string
	Extra    map[string]interface{}
	Status   int
}

type CmsSiteAppearanceInput struct {
	Template   string
	BrandColor string
}

type CmsSiteSeoInput struct {
	SeoTitle       string
	SeoKeywords    string
	SeoDescription string
}

// CmsSiteSectionItem 是后台官网设置中的板块状态；未配置的板块也会返回。
type CmsSiteSectionItem struct {
	Code       string
	Title      string
	Subtitle   string
	Content    string
	Image      string
	LinkUrl    string
	Extra      map[string]interface{}
	Status     int
	Configured bool
	Visible    bool
}

type CmsSiteOutput struct {
	Template   string
	BrandColor string
	Seo        CmsSiteSeoInput
	Sections   []CmsSiteSectionItem
}
