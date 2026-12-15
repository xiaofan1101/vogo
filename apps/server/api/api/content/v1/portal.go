package v1

import "github.com/gogf/gf/v2/frame/g"

type PortalSiteConfigReq struct {
	g.Meta   `path:"/site/config" method:"get" tags:"官网" summary:"获取官网站点配置"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
}

type PortalSiteConfigRes struct {
	TenantId               string `json:"tenantId"`
	Name                   string `json:"name"`
	SystemName             string `json:"systemName"`
	Domain                 string `json:"domain"`
	Logo                   string `json:"logo" dc:"Logo，空表示使用内置 Logo"`
	Favicon                string `json:"favicon" dc:"浏览器标签图标，空表示使用内置图标"`
	PrimaryColor           string `json:"primaryColor" dc:"品牌主色 #RRGGBB，空表示使用模板默认色"`
	CopyrightOwner         string `json:"copyrightOwner" dc:"版权所有方，未设置时为系统名称"`
	ICP                    string `json:"icp" dc:"备案号"`
	ServicePhone           string `json:"servicePhone" dc:"客服电话"`
	ServiceEmail           string `json:"serviceEmail" dc:"客服邮箱"`
	AdminEntryEnabled      bool   `json:"adminEntryEnabled"`
	DefaultHomePath        string `json:"defaultHomePath"`
	RememberAccountEnabled bool   `json:"rememberAccountEnabled"`
	MaintenanceEnabled     bool   `json:"maintenanceEnabled"`
	MaintenanceMessage     string `json:"maintenanceMessage"`
	Template               string `json:"template" dc:"官网模板：clean / gradient / midnight"`
}

type PortalLegalReq struct {
	g.Meta   `path:"/site/legal" method:"get" tags:"官网" summary:"获取用户协议或隐私政策"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
	Kind     string `json:"kind" v:"required|in:terms,privacy#content.legal_kind_required|content.legal_kind_terms_or_privacy" dc:"terms 为用户协议，privacy 为隐私政策"`
}

type PortalLegalRes struct {
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Content string `json:"content" dc:"Markdown 正文，系统名称和客服邮箱的占位符已替换"`
	Version string `json:"version" dc:"协议版本：正文的最后修改时间（UTC，RFC3339 秒级）；使用内置模板时为模板的发布时间"`
}

type PortalLegalVersionsReq struct {
	g.Meta   `path:"/site/legal/versions" method:"get" tags:"官网" summary:"获取当前协议版本"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
}

// PortalLegalVersionsRes 是注册页展示同意选项时读取的协议版本，随注册请求原样提交。
type PortalLegalVersionsRes struct {
	TermsVersion   string `json:"termsVersion"`
	PrivacyVersion string `json:"privacyVersion"`
}

type PortalHomeReq struct {
	g.Meta   `path:"/cms/home" method:"get" tags:"官网" summary:"获取官网首页内容"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
}

// PortalHomeRes 是官网首页内容；HasDocs 表示有公开的文档（启用的文档分类下有已发布的文档），门户据此显示「文档中心」入口。
type PortalHomeRes struct {
	Site     PortalSiteConfigRes     `json:"site"`
	Seo      PortalHomeSeo           `json:"seo"`
	Blocks   []CmsBlockItem          `json:"blocks"`
	Articles []CmsArticleSummaryItem `json:"articles"`
	HasDocs  bool                    `json:"hasDocs"`
}

type PortalArticleListReq struct {
	g.Meta   `path:"/cms/articles" method:"get" tags:"官网" summary:"获取官网文章列表"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:50#common.page_size_too_small|common.page_size_max_50"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
}

type PortalArticleListRes struct {
	Items []CmsArticleSummaryItem `json:"items"`
	Total int                     `json:"total"`
}

type PortalArticleDetailReq struct {
	g.Meta   `path:"/cms/article/detail" method:"get" tags:"官网" summary:"获取官网文章详情"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
	Id       int64  `json:"id"`
	Slug     string `json:"slug" v:"max-length:220#content.article_identifier_too_long"`
}

type PortalArticleDetailRes struct {
	Item CmsArticleItem `json:"item"`
}

// 以下是官网公开接口的输出结构，匿名可达：只含官网展示需要的字段，不含后台管理员的用户 ID、姓名（后台登录正好只需要
// 租户和用户名）和状态、排序、备注这类管理字段。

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
