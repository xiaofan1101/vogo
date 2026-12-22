package model

import (
	"mime/multipart"

	"github.com/gogf/gf/v2/os/gtime"
)

type CmsCategoryListInput struct {
	Page     int
	PageSize int
	Keyword  string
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
	Status int    `json:"status"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

type CmsCategoryCreateInput struct {
	Pid    int64
	Name   string
	Slug   string
	Status int
	Sort   *int
	Remark string
}

type CmsCategoryUpdateInput struct {
	Id int64
	CmsCategoryCreateInput
}

type CmsArticleListInput struct {
	Filters     string
	CreatedFrom string
	CreatedTo   string

	Page       int
	PageSize   int
	Keyword    string
	CategoryId int64
	Status     int
}

type CmsArticleListOutput struct {
	Items       []CmsArticleItem
	Total       int
	TotalCapped bool
}

type CmsArticleItem struct {
	AuditInfo
	Id             int64       `json:"id"`
	CategoryId     int64       `json:"category_id"`
	CategoryName   string      `json:"category_name"`
	Title          string      `json:"title"`
	Slug           string      `json:"slug"`
	Summary        string      `json:"summary"`
	Content        string      `json:"content"`
	Cover          string      `json:"cover"`
	Type           string      `json:"type"`
	Status         int         `json:"status"`
	Sort           int         `json:"sort"`
	SeoTitle       string      `json:"seo_title"`
	SeoKeywords    string      `json:"seo_keywords"`
	SeoDescription string      `json:"seo_description"`
	PublishedAt    *gtime.Time `json:"published_at"`
}

type CmsArticleCreateInput struct {
	CategoryId     int64
	Title          string
	Slug           string
	Summary        string
	Content        string
	Cover          string
	Status         int
	Sort           *int
	SeoTitle       string
	SeoKeywords    string
	SeoDescription string
}

type CmsArticleUpdateInput struct {
	Id int64
	CmsArticleCreateInput
}

// CmsBlockItem 是官网首页的一个板块，按板块编码存在租户的系统配置里。
type CmsBlockItem struct {
	Code     string                 `json:"code"`
	Title    string                 `json:"title"`
	Subtitle string                 `json:"subtitle"`
	Content  string                 `json:"content"`
	Image    string                 `json:"image"`
	LinkUrl  string                 `json:"link_url"`
	Extra    map[string]interface{} `json:"extra"`
	Status   int                    `json:"status"`
}

type CmsPortalHomeInput struct {
	TenantId string
	Host     string
}

type CmsPortalHomeOutput struct {
	Site     TenantPublicConfigOutput
	Seo      CmsSiteSeoInput
	Blocks   []CmsBlockItem
	Articles []CmsArticleItem
	// HasDocs 表示有公开的文档：启用的文档分类下有已发布的文档。
	HasDocs bool
}

type CmsPortalArticleListInput struct {
	TenantId string
	Host     string
	Page     int
	PageSize int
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
	TotalCapped      bool
}

type MemberItem struct {
	MfaEnabled              bool        `json:"mfa_enabled"`
	HasLocalPassword        bool        `json:"has_local_password"`
	PasswordChangeRequested bool        `json:"password_change_requested"`
	IsLocked                bool        `json:"is_locked"`
	LockedUntil             *gtime.Time `json:"locked_until"`
	ValidFrom               *gtime.Time `json:"valid_from"`
	ValidUntil              *gtime.Time `json:"valid_until"`

	AuditInfo
	Id                 int64       `json:"id"`
	UserId             string      `json:"user_id"`
	Username           string      `json:"username"`
	Phone              string      `json:"phone"`
	Email              string      `json:"email"`
	EmailVerified      bool        `json:"email_verified"`
	Nickname           string      `json:"nickname"`
	RealName           string      `json:"real_name"`
	AvatarAttachmentId int64       `json:"avatar_attachment_id"`
	AvatarUrl          string      `json:"avatar_url"`
	Gender             int         `json:"gender"`
	Birthday           string      `json:"birthday"`
	LevelId            int64       `json:"level_id"`
	LevelName          string      `json:"level_name"`
	GroupId            int64       `json:"group_id"`
	GroupName          string      `json:"group_name"`
	Points             int64       `json:"points"`
	Balance            int64       `json:"balance"`
	Status             int         `json:"status"`
	RegisterAt         *gtime.Time `json:"register_at"`
	RegisterIp         string      `json:"register_ip"`
	LastLoginAt        *gtime.Time `json:"last_login_at"`
	Remark             string      `json:"remark"`
	TermsVersion       string      `json:"terms_version"`
	PrivacyVersion     string      `json:"privacy_version"`
	LegalAcceptedAt    *gtime.Time `json:"legal_accepted_at"`
}

type MemberCreateInput struct {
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

type MemberUpdateInput struct {
	Id int64
	MemberCreateInput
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
	Remark    string  `json:"remark"`
}

type MemberLevelCreateInput struct {
	Name      string
	Code      string
	PointsMin int64
	Discount  float64
	Status    int
	Remark    string
}

type MemberLevelUpdateInput struct {
	Id int64
	MemberLevelCreateInput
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
	Items       []MemberPointsLogItem
	Total       int
	TotalCapped bool
}

type MemberPointsLogItem struct {
	Id         int64       `json:"id"`
	MemberId   int64       `json:"member_id"`
	Username   string      `json:"username"`
	ChangeType string      `json:"change_type"`
	Points     int64       `json:"points"`
	Balance    int64       `json:"balance"`
	Reason     string      `json:"reason"`
	CreatedAt  *gtime.Time `json:"created_at"`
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
	Items       []MemberLoginLogItem
	Total       int
	TotalCapped bool
}

type MemberLoginLogItem struct {
	Id        int64       `json:"id"`
	MemberId  int64       `json:"member_id"`
	Username  string      `json:"username"`
	Ip        string      `json:"ip"`
	UserAgent string      `json:"user_agent"`
	Success   bool        `json:"success"`
	Message   string      `json:"message"`
	CreatedAt *gtime.Time `json:"created_at"`
}

type MemberPortalRegisterInput struct {
	TenantId string
	Host     string
	Username string
	Password string
	Nickname string
	RealName string
	Birthday string
	// Agreed 表示已勾选同意《用户协议》《隐私政策》；两个版本是页面展示协议时取得的版本。
	Agreed         bool
	TermsVersion   string
	PrivacyVersion string
}

type MemberPortalLoginInput struct {
	TenantId      string
	Host          string
	Username      string
	Password      string
	CaptchaId     string
	CaptchaAnswer string
}

type MemberPortalLoginOutput struct {
	AccessToken string `json:"-"`
	TenantId    string
	MemberId    int64
	UserId      string
	Username    string
	Nickname    string
	// Restored 表示这次登录恢复了本人注销的账号。
	Restored bool
	// MfaRequired 表示密码正确但会员开启了二次验证：没有签发令牌，凭 MfaTicket 和动态码完成登录。
	MfaRequired bool
	MfaTicket   string
}

type MemberPortalProfileInput struct {
	TenantId       string
	MemberId       int64
	Username       string
	SessionId      string
	SessionVersion int64
}

type MemberPortalProfileOutput struct {
	Id                 int64       `json:"id"`
	TenantId           string      `json:"tenant_id"`
	UserId             string      `json:"user_id"`
	Username           string      `json:"username"`
	Phone              string      `json:"phone"`
	Email              string      `json:"email"`
	EmailVerified      bool        `json:"email_verified"`
	Nickname           string      `json:"nickname"`
	RealName           string      `json:"real_name"`
	AvatarAttachmentId int64       `json:"avatar_attachment_id"`
	AvatarUrl          string      `json:"avatar_url"`
	Gender             int         `json:"gender"`
	Birthday           string      `json:"birthday"`
	LevelId            int64       `json:"level_id"`
	GroupId            int64       `json:"group_id"`
	Points             int64       `json:"points"`
	Balance            int64       `json:"balance"`
	Status             int         `json:"status"`
	RegisterAt         *gtime.Time `json:"register_at"`
	RegisterIp         string      `json:"register_ip"`
	SessionVersion     int64       `json:"-"`
	// EmailChangeAvailable 表示平台邮件服务可用，会员中心可以更换邮箱。
	EmailChangeAvailable bool `json:"-"`
	// DeletedRetentionYears 是注销后账号保留的年数，注销说明里告诉会员。
	DeletedRetentionYears int `json:"-"`
	// DeletedReleaseDays 是注销后的冷静期天数：期间登录即恢复，满期释放账号名、手机号和第三方账号。
	DeletedReleaseDays int `json:"-"`
	// TenantInMaintenance 是租户在维护中：会员只能看、不能改。
	TenantInMaintenance bool `json:"-"`
}
