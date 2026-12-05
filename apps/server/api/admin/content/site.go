package content

import "github.com/gogf/gf/v2/frame/g"

type CmsSiteSeo struct {
	SeoTitle       string `json:"seoTitle"`
	SeoKeywords    string `json:"seoKeywords"`
	SeoDescription string `json:"seoDescription"`
}

type CmsSiteSection struct {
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

type CmsSiteGetReq struct {
	g.Meta `path:"/site" method:"get" tags:"官网设置" summary:"获取官网设置"`
}

type CmsSiteGetRes struct {
	Template string           `json:"template" dc:"官网模板：clean / gradient / midnight"`
	Seo      CmsSiteSeo       `json:"seo"`
	Sections []CmsSiteSection `json:"sections"`
}

type CmsSiteAppearanceReq struct {
	g.Meta   `path:"/site/appearance" method:"post" tags:"官网设置" summary:"保存官网模板；品牌主色在系统参数的品牌设置中维护"`
	Template string `json:"template" v:"required|in:clean,gradient,midnight#content.site_template_required|content.site_template_invalid"`
}

type CmsSiteAppearanceRes struct{}

type CmsSiteSeoReq struct {
	g.Meta         `path:"/site/seo" method:"post" tags:"官网设置" summary:"保存首页 SEO"`
	SeoTitle       string `json:"seoTitle" v:"max-length:200#content.seo_title_too_long"`
	SeoKeywords    string `json:"seoKeywords" v:"max-length:255#content.seo_keywords_too_long"`
	SeoDescription string `json:"seoDescription" v:"max-length:500#content.seo_description_too_long"`
}

type CmsSiteSeoRes struct{}

type CmsSiteSectionReq struct {
	g.Meta   `path:"/site/section" method:"post" tags:"官网设置" summary:"保存官网板块"`
	Code     string                 `json:"code" v:"required|max-length:120#content.site_section_code_required|content.site_section_code_too_long"`
	Title    string                 `json:"title" v:"max-length:160#content.section_title_too_long"`
	Subtitle string                 `json:"subtitle" v:"max-length:255#content.section_subtitle_too_long"`
	Content  string                 `json:"content" v:"max-length:1000#content.section_content_too_long"`
	Image    string                 `json:"image" v:"max-length:512#content.section_image_too_long"`
	LinkUrl  string                 `json:"linkUrl" v:"max-length:512#content.section_link_too_long"`
	Extra    map[string]interface{} `json:"extra" v:"max-length:20#content.section_extra_too_many"`
	Status   int                    `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type CmsSiteSectionRes struct{}
