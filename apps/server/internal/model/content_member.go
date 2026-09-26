package model

import "mime/multipart"

type CmsCategoryListInput struct {
	Filters     string
	CreatedFrom string
	CreatedTo   string

	Page     int
	PageSize int
	Keyword  string
	Type     string
	Status   int
}

type CmsCategoryListOutput struct {
	Items []CmsCategoryItem
	Total int
}

type CmsCategoryItem struct {
	AuditInfo
	Id     int64  `json:"id"`
	Pid    int64  `json:"pid"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Type   string `json:"type"`
	Status int    `json:"status"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

type CmsCategoryEditInput struct {
	Id     int64
	Pid    int64
	Name   string
	Slug   string
	Type   string
	Status int
	Sort   int
	Remark string
}

type CmsArticleListInput struct {
	Filters     string
	CreatedFrom string
	CreatedTo   string

	Page       int
	PageSize   int
	Keyword    string
	CategoryId int64
	Type       string
	Status     int
}

type CmsArticleListOutput struct {
	Items []CmsArticleItem
	Total int
}

type CmsArticleItem struct {
	AuditInfo
	Id             int64  `json:"id"`
	CategoryId     int64  `json:"category_id"`
	CategoryName   string `json:"category_name"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Summary        string `json:"summary"`
	Content        string `json:"content"`
	Cover          string `json:"cover"`
	Type           string `json:"type"`
	Status         int    `json:"status"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seo_title"`
	SeoKeywords    string `json:"seo_keywords"`
	SeoDescription string `json:"seo_description"`
	PublishedAt    string `json:"published_at"`
}

type CmsArticleEditInput struct {
	Id             int64
	CategoryId     int64
	Title          string
	Slug           string
	Summary        string
	Content        string
	Cover          string
	Type           string
	Status         int
	Sort           int
	SeoTitle       string
	SeoKeywords    string
	SeoDescription string
}

type CmsPageListInput struct {
	Filters     string
	CreatedFrom string
	CreatedTo   string

	Page     int
	PageSize int
	Keyword  string
	Status   int
}

type CmsPageListOutput struct {
	Items []CmsPageItem
	Total int
}

type CmsPageItem struct {
	AuditInfo
	Id             int64  `json:"id"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Status         int    `json:"status"`
	Sort           int    `json:"sort"`
	SeoTitle       string `json:"seo_title"`
	SeoKeywords    string `json:"seo_keywords"`
	SeoDescription string `json:"seo_description"`
	Remark         string `json:"remark"`
}

type CmsPageEditInput struct {
	Id             int64
	Title          string
	Slug           string
	Status         int
	Sort           int
	SeoTitle       string
	SeoKeywords    string
	SeoDescription string
	Remark         string
}

type CmsBlockListInput struct {
	Filters     string
	CreatedFrom string
	CreatedTo   string

	Page     int
	PageSize int
	PageSlug string
	Keyword  string
	Status   int
}

type CmsBlockListOutput struct {
	Items []CmsBlockItem
	Total int
}

type CmsBlockItem struct {
	AuditInfo
	Id       int64                  `json:"id"`
	PageSlug string                 `json:"page_slug"`
	Code     string                 `json:"code"`
	Title    string                 `json:"title"`
	Subtitle string                 `json:"subtitle"`
	Content  string                 `json:"content"`
	Image    string                 `json:"image"`
	LinkUrl  string                 `json:"link_url"`
	Extra    map[string]interface{} `json:"extra"`
	Status   int                    `json:"status"`
	Sort     int                    `json:"sort"`
}

type CmsBlockEditInput struct {
	Id       int64
	PageSlug string
	Code     string
	Title    string
	Subtitle string
	Content  string
	Image    string
	LinkUrl  string
	Extra    map[string]interface{}
	Status   int
	Sort     int
}

type CmsPortalHomeInput struct {
	TenantId string
	Host     string
}

type CmsPortalHomeOutput struct {
	Site     TenantPublicConfigOutput
	Page     CmsPageItem
	Blocks   []CmsBlockItem
	Articles []CmsArticleItem
}

type CmsPortalArticleListInput struct {
	TenantId string
	Host     string
	Page     int
	PageSize int
	Type     string
	Keyword  string
}

type CmsPortalArticleDetailInput struct {
	TenantId string
	Host     string
	Id       int64
	Slug     string
}

type MemberAvatarUploadInput struct {
	File *multipart.FileHeader
}

type MemberAvatarUploadOutput struct {
	AttachmentId int64
	URL          string
}

type MemberListInput struct {
	Filters  string
	Page     int
	PageSize int
	Keyword  string
	Status   int
	LevelId  int64
	GroupId  int64
}

type MemberListOutput struct {
	SearchableFields []string
	Items            []MemberItem
	Total            int
}

type MemberItem struct {
	AuditInfo
	Id                 int64  `json:"id"`
	UserId             string `json:"user_id"`
	Username           string `json:"username"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	Nickname           string `json:"nickname"`
	RealName           string `json:"real_name"`
	AvatarAttachmentId int64  `json:"avatar_attachment_id"`
	AvatarUrl          string `json:"avatar_url"`
	Gender             int    `json:"gender"`
	Birthday           string `json:"birthday"`
	LevelId            int64  `json:"level_id"`
	LevelName          string `json:"level_name"`
	GroupId            int64  `json:"group_id"`
	GroupName          string `json:"group_name"`
	Points             int64  `json:"points"`
	Balance            int64  `json:"balance"`
	Status             int    `json:"status"`
	RegisterAt         string `json:"register_at"`
	RegisterIp         string `json:"register_ip"`
	LastLoginAt        string `json:"last_login_at"`
	Remark             string `json:"remark"`
}

type MemberEditInput struct {
	Id                 int64
	Username           string
	Phone              string
	Email              string
	Password           string
	Nickname           string
	RealName           string
	AvatarAttachmentId int64
	Gender             int
	Birthday           string
	LevelId            int64
	GroupId            int64
	Status             int
	Remark             string
}

type MemberLevelListInput struct {
	Filters     string
	CreatedFrom string
	CreatedTo   string

	Page     int
	PageSize int
	Keyword  string
	Status   int
}

type MemberLevelListOutput struct {
	Items []MemberLevelItem
	Total int
}

type MemberLevelItem struct {
	AuditInfo
	Id        int64   `json:"id"`
	Name      string  `json:"name"`
	Code      string  `json:"code"`
	PointsMin int64   `json:"points_min"`
	Discount  float64 `json:"discount"`
	Status    int     `json:"status"`
	Sort      int     `json:"sort"`
	Remark    string  `json:"remark"`
}

type MemberLevelEditInput struct {
	Id        int64
	Name      string
	Code      string
	PointsMin int64
	Discount  float64
	Status    int
	Sort      int
	Remark    string
}

type MemberPointsAdjustInput struct {
	RequestID string
	MemberId  int64
	Points    int64
	Reason    string
}

type MemberPointsAdjustOutput struct {
	LogID   int64
	Balance int64
}

type MemberPointsLogListInput struct {
	Filters     string
	Username    string
	ChangeType  string
	Reason      string
	CreatedFrom string
	CreatedTo   string

	Page     int
	PageSize int
	MemberId int64
}

type MemberPointsLogListOutput struct {
	Items []MemberPointsLogItem
	Total int
}

type MemberPointsLogItem struct {
	Id         int64  `json:"id"`
	MemberId   int64  `json:"member_id"`
	Username   string `json:"username"`
	ChangeType string `json:"change_type"`
	Points     int64  `json:"points"`
	Balance    int64  `json:"balance"`
	Reason     string `json:"reason"`
	CreatedAt  string `json:"created_at"`
}

type MemberLoginLogListInput struct {
	Filters     string
	Ip          string
	CreatedFrom string
	CreatedTo   string

	Page     int
	PageSize int
	Keyword  string
	Success  string
}

type MemberLoginLogListOutput struct {
	Items []MemberLoginLogItem
	Total int
}

type MemberLoginLogItem struct {
	Id        int64  `json:"id"`
	MemberId  int64  `json:"member_id"`
	Username  string `json:"username"`
	Ip        string `json:"ip"`
	UserAgent string `json:"user_agent"`
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	CreatedAt string `json:"created_at"`
}

type MemberPortalRegisterInput struct {
	TenantId string
	Host     string
	Username string
	Password string
	Phone    string
	Email    string
	Nickname string
	RealName string
	Birthday string
}

type MemberPortalLoginInput struct {
	TenantId string
	Host     string
	Username string
	Password string
}

type MemberPortalLoginOutput struct {
	AccessToken string
	TenantId    string
	MemberId    int64
	UserId      string
	Username    string
	Nickname    string
}

type MemberPortalProfileInput struct {
	TenantId       string
	MemberId       int64
	Username       string
	SessionId      string
	SessionVersion int64
}

type MemberPortalProfileOutput struct {
	Id                 int64  `json:"id"`
	TenantId           string `json:"tenant_id"`
	UserId             string `json:"user_id"`
	Username           string `json:"username"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	Nickname           string `json:"nickname"`
	RealName           string `json:"real_name"`
	AvatarAttachmentId int64  `json:"avatar_attachment_id"`
	AvatarUrl          string `json:"avatar_url"`
	Gender             int    `json:"gender"`
	Birthday           string `json:"birthday"`
	LevelId            int64  `json:"level_id"`
	GroupId            int64  `json:"group_id"`
	Points             int64  `json:"points"`
	Balance            int64  `json:"balance"`
	Status             int    `json:"status"`
	RegisterAt         string `json:"register_at"`
	RegisterIp         string `json:"register_ip"`
	SessionVersion     int64  `json:"-"`
}
