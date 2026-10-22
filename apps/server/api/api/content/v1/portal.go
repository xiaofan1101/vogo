package v1

import "github.com/gogf/gf/v2/frame/g"

type PortalSiteConfigReq struct {
	g.Meta   `path:"/site/config" method:"get" tags:"官网" summary:"获取官网站点配置"`
	TenantId string `json:"tenantId"`
	Host     string `json:"host"`
}

type PortalSiteConfigRes struct {
	TenantId               string                 `json:"tenantId"`
	Name                   string                 `json:"name"`
	SystemName             string                 `json:"systemName"`
	Domain                 string                 `json:"domain"`
	Logo                   string                 `json:"logo"`
	Theme                  map[string]interface{} `json:"theme"`
	AdminEntryEnabled      bool                   `json:"adminEntryEnabled"`
	DefaultHomePath        string                 `json:"defaultHomePath"`
	RememberAccountEnabled bool                   `json:"rememberAccountEnabled"`
	MaintenanceEnabled     bool                   `json:"maintenanceEnabled"`
	MaintenanceMessage     string                 `json:"maintenanceMessage"`
	Template               string                 `json:"template" dc:"官网模板：clean / gradient / midnight"`
	BrandColor             string                 `json:"brandColor" dc:"官网品牌色，空表示使用模板默认色"`
}

type PortalHomeReq struct {
	g.Meta   `path:"/cms/home" method:"get" tags:"官网" summary:"获取官网首页内容"`
	TenantId string `json:"tenantId"`
	Host     string `json:"host"`
}

type PortalHomeRes struct {
	Site     PortalSiteConfigRes `json:"site"`
	Page     CmsPageItem         `json:"page"`
	Blocks   []CmsBlockItem      `json:"blocks"`
	Articles []CmsArticleItem    `json:"articles"`
}

type PortalArticleListReq struct {
	g.Meta   `path:"/cms/articles" method:"get" tags:"官网" summary:"获取官网文章列表"`
	TenantId string `json:"tenantId"`
	Host     string `json:"host"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:50"`
	Type     string `json:"type"`
	Keyword  string `json:"keyword"`
}

type PortalArticleListRes struct {
	Items []CmsArticleItem `json:"items"`
	Total int              `json:"total"`
}

type PortalArticleDetailReq struct {
	g.Meta   `path:"/cms/article/detail" method:"get" tags:"官网" summary:"获取官网文章详情"`
	TenantId string `json:"tenantId"`
	Host     string `json:"host"`
	Id       int64  `json:"id"`
	Slug     string `json:"slug"`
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
	CategoryId     int64  `json:"categoryId,string"`
	CategoryName   string `json:"categoryName"`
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
