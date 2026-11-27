package v1

import "github.com/gogf/gf/v2/frame/g"

type PortalSiteConfigReq struct {
	g.Meta   `path:"/site/config" method:"get" tags:"官网" summary:"获取官网站点配置"`
	TenantId string `json:"tenantId" v:"max-length:32#租户 ID 不能超过32个字符"`
	Host     string `json:"host" v:"max-length:255#站点域名不能超过255个字符"`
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

type PortalHomeReq struct {
	g.Meta   `path:"/cms/home" method:"get" tags:"官网" summary:"获取官网首页内容"`
	TenantId string `json:"tenantId" v:"max-length:32#租户 ID 不能超过32个字符"`
	Host     string `json:"host" v:"max-length:255#站点域名不能超过255个字符"`
}

type PortalHomeRes struct {
	Site     PortalSiteConfigRes `json:"site"`
	Page     CmsPageItem         `json:"page"`
	Blocks   []CmsBlockItem      `json:"blocks"`
	Articles []CmsArticleItem    `json:"articles"`
}

type PortalArticleListReq struct {
	g.Meta   `path:"/cms/articles" method:"get" tags:"官网" summary:"获取官网文章列表"`
	TenantId string `json:"tenantId" v:"max-length:32#租户 ID 不能超过32个字符"`
	Host     string `json:"host" v:"max-length:255#站点域名不能超过255个字符"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:50"`
	Type     string `json:"type" v:"max-length:32#文章类型不能超过32个字符"`
	Keyword  string `json:"keyword" v:"max-length:100#搜索关键字不能超过100个字符"`
}

type PortalArticleListRes struct {
	Items []CmsArticleItem `json:"items"`
	Total int              `json:"total"`
}

type PortalArticleDetailReq struct {
	g.Meta   `path:"/cms/article/detail" method:"get" tags:"官网" summary:"获取官网文章详情"`
	TenantId string `json:"tenantId" v:"max-length:32#租户 ID 不能超过32个字符"`
	Host     string `json:"host" v:"max-length:255#站点域名不能超过255个字符"`
	Id       int64  `json:"id"`
	Slug     string `json:"slug" v:"max-length:220#文章标识不能超过220个字符"`
}

type PortalArticleDetailRes struct {
	Item CmsArticleItem `json:"item"`
}

type AuditInfo struct {
	CreatedBy     int64  `json:"createdBy,string"`
	CreatedByName string `json:"createdByName"`
	CreatedAt     string `json:"createdAt"`
	UpdatedBy     int64  `json:"updatedBy,string"`
	UpdatedByName string `json:"updatedByName"`
	UpdatedAt     string `json:"updatedAt"`
}

type CmsArticleItem struct {
	AuditInfo
	Id             int64  `json:"id,string"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Summary        string `json:"summary"`
	Content        string `json:"content"`
	Cover          string `json:"cover"`
	Type           string `json:"type"`
	Status         int    `json:"status"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seoTitle"`
	SeoKeywords    string `json:"seoKeywords"`
	SeoDescription string `json:"seoDescription"`
	PublishedAt    string `json:"publishedAt"`
}

type CmsPageItem struct {
	AuditInfo
	Id             int64  `json:"id,string"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Status         int    `json:"status"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seoTitle"`
	SeoKeywords    string `json:"seoKeywords"`
	SeoDescription string `json:"seoDescription"`
	Remark         string `json:"remark"`
}

type CmsBlockItem struct {
	AuditInfo
	Id       int64                  `json:"id,string"`
	PageSlug string                 `json:"pageSlug"`
	Code     string                 `json:"code"`
	Title    string                 `json:"title"`
	Subtitle string                 `json:"subtitle"`
	Content  string                 `json:"content"`
	Image    string                 `json:"image"`
	LinkUrl  string                 `json:"linkUrl"`
	Extra    map[string]interface{} `json:"extra"`
	Status   int                    `json:"status"`
	Sort     int                    `json:"sort"`
}
