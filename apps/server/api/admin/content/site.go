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
	Template   string           `json:"template" dc:"官网模板：clean / gradient / midnight"`
	BrandColor string           `json:"brandColor" dc:"官网品牌色，空表示使用模板默认色"`
	Seo        CmsSiteSeo       `json:"seo"`
	Sections   []CmsSiteSection `json:"sections"`
}

type CmsSiteAppearanceReq struct {
	g.Meta     `path:"/site/appearance" method:"post" tags:"官网设置" summary:"保存官网模板与品牌色"`
	Template   string `json:"template" v:"required|in:clean,gradient,midnight#请选择官网模板|官网模板无效"`
	BrandColor string `json:"brandColor" v:"max-length:7"`
}

type CmsSiteAppearanceRes struct{}

type CmsSiteSeoReq struct {
	g.Meta         `path:"/site/seo" method:"post" tags:"官网设置" summary:"保存首页 SEO"`
	SeoTitle       string `json:"seoTitle" v:"max-length:200"`
	SeoKeywords    string `json:"seoKeywords" v:"max-length:255"`
	SeoDescription string `json:"seoDescription" v:"max-length:500"`
}

type CmsSiteSeoRes struct{}

type CmsSiteSectionReq struct {
	g.Meta   `path:"/site/section" method:"post" tags:"官网设置" summary:"保存官网板块"`
	Code     string                 `json:"code" v:"required#请选择官网板块"`
	Title    string                 `json:"title"`
	Subtitle string                 `json:"subtitle"`
	Content  string                 `json:"content"`
	Image    string                 `json:"image"`
	LinkUrl  string                 `json:"linkUrl"`
	Extra    map[string]interface{} `json:"extra"`
	Status   int                    `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

type CmsSiteSectionRes struct{}
