package model

import "time"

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
	Template string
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
	Template string
	Seo      CmsSiteSeoInput
	Sections []CmsSiteSectionItem
}

// PortalLegalInput 读取官网展示的一份协议：Kind 为 terms（用户协议）或 privacy（隐私政策）。
type PortalLegalInput struct {
	TenantId string
	Host     string
	Kind     string
}

// PortalLegalOutput 是官网展示的协议：正文是占位符已替换的 Markdown，版本是正文的最后修改时间。
type PortalLegalOutput struct {
	Kind    string
	Title   string
	Content string
	Version string
}

// PortalLegalVersionsOutput 是租户当前生效的用户协议和隐私政策版本，注册页随注册请求提交。
type PortalLegalVersionsOutput struct {
	TermsVersion   string
	PrivacyVersion string
}

// PortalSitemapEntry 是 sitemap.xml 的一条：Path 是门户路由路径（别名已按路径段转义），LastMod 为零值时不输出 lastmod。
type PortalSitemapEntry struct {
	Path    string
	LastMod time.Time
}

// PortalSitemapOutput 是租户门户应收录的页面：固定页面在前，文章与文档按更新时间倒序，总数不超过 sitemap 的上限。
type PortalSitemapOutput struct {
	Entries []PortalSitemapEntry
}
