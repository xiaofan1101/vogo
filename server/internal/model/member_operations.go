package model

import "github.com/gogf/gf/v2/os/gtime"

type MemberGroupListInput struct {
	Filters     string
	CreatedFrom string
	CreatedTo   string

	Page     int
	PageSize int
	Keyword  string
	Status   int
}

type MemberGroupItem struct {
	AuditInfo
	Id      int64
	Name    string
	Code    string
	Status  int
	Sort    int
	Remark  string
	MenuIds []int64
}

type MemberGroupListOutput struct {
	Items []MemberGroupItem
	Total int
}

type MemberGroupCreateInput struct {
	Name    string
	Code    string
	Status  int
	Sort    *int
	Remark  string
	MenuIds []int64
}

type MemberGroupUpdateInput struct {
	Id int64
	MemberGroupCreateInput
}

type MemberMenuItem struct {
	AuditInfo
	Id       int64
	Pid      int64
	Name     string
	Path     string
	Icon     string
	MenuType string
	External bool
	Status   int
	Sort     int
	Remark   string
}

type MemberMenuCreateInput struct {
	Pid      int64
	Name     string
	Path     string
	Icon     string
	MenuType string
	External bool
	Status   int
	Remark   string
}

type MemberMenuUpdateInput struct {
	Id int64
	MemberMenuCreateInput
}

type MemberBalanceAdjustInput struct {
	MemberId int64
	Amount   int64
	BizNo    string
	Reason   string
}

type MemberBalanceLogListInput struct {
	Filters     string
	Username    string
	BizNo       string
	CreatedFrom string
	CreatedTo   string

	Page       int
	PageSize   int
	MemberId   int64
	ChangeType string
}

type MemberBalanceLogItem struct {
	Id            int64
	MemberId      int64
	Username      string
	ChangeType    string
	Amount        int64
	BeforeBalance int64
	AfterBalance  int64
	BizNo         string
	Reason        string
	CreatedBy     int64
	CreatedAt     *gtime.Time
}

type MemberBalanceLogListOutput struct {
	Items       []MemberBalanceLogItem
	Total       int
	TotalCapped bool
}

type MemberCheckinListInput struct {
	Filters     string
	CreatedFrom string
	CreatedTo   string
	Page        int
	PageSize    int
	MemberId    int64
	BeginDate   string
	EndDate     string
}

type MemberCheckinItem struct {
	Id           int64
	MemberId     int64
	Username     string
	CheckinDate  string
	RewardPoints int64
	CreatedAt    *gtime.Time
}

type MemberCheckinListOutput struct {
	Items       []MemberCheckinItem
	Total       int
	TotalCapped bool
}

type MemberNoticeListInput struct {
	Filters     string
	CreatedFrom string
	CreatedTo   string

	Page       int
	PageSize   int
	Keyword    string
	Status     int
	TargetType string
}

type MemberNoticeCreateInput struct {
	Title      string
	Content    string
	TargetType string
	TargetIds  []int64
	Status     int
	Remark     string
}

type MemberNoticeUpdateInput struct {
	Id int64
	MemberNoticeCreateInput
}

type MemberNoticeItem struct {
	AuditInfo
	Id             int64
	Title          string
	Content        string
	TargetType     string
	TargetIds      []int64
	Status         int
	PublishedAt    string
	Remark         string
	RecipientCount int
	ReadCount      int
}

type MemberNoticeListOutput struct {
	Items []MemberNoticeItem
	Total int
}

type MemberNoticeRecipientInput struct {
	Page     int
	PageSize int
	NoticeId int64
	IsRead   string
}

type MemberNoticeRecipientItem struct {
	Id        int64
	MemberId  int64
	Username  string
	IsRead    bool
	ReadAt    *gtime.Time
	CreatedAt *gtime.Time
}

type MemberNoticeRecipientOutput struct {
	TotalCapped bool
	Items       []MemberNoticeRecipientItem
	Total       int
}

type MemberPortalAuthenticatedInput struct {
	MustChangePassword, MfaSetupRequired bool
	TenantId                             string
	MemberId                             int64
	Username                             string
	SessionId                            string
	SessionVersion                       int64
}

// MemberPortalUpdateProfileInput 是会员在门户可改的资料。联系手机号不在其中：它由后台录入，
// 会员的登录手机号经短信验证后单独绑定（见短信认证）；邮箱也不在其中，要在账号安全里用验证码更换。
type MemberPortalUpdateProfileInput struct {
	MemberPortalAuthenticatedInput
	Nickname           string
	RealName           string
	AvatarAttachmentId int64
	Gender             int
	Birthday           string
}

type MemberPortalChangePasswordInput struct {
	MemberPortalAuthenticatedInput
	OldPassword string
	NewPassword string
}

type MemberPortalCheckinOutput struct {
	CheckedIn    bool
	CheckinDate  string
	RewardPoints int64
	Points       int64
}

type MemberPortalCheckinStatusOutput struct {
	CheckedIn    bool
	CheckinDate  string
	RewardPoints int64
	Points       int64
}

type MemberPortalPointsLogOutput struct {
	Items []MemberPointsLogItem
	Total int
}

type MemberPortalBalanceLogOutput struct {
	Balance int64
	Items   []MemberBalanceLogItem
	Total   int
}

type MemberPortalNoticeItem struct {
	Id          int64
	Title       string
	Content     string
	IsRead      bool
	ReadAt      *gtime.Time
	PublishedAt *gtime.Time
}

type MemberPortalNoticeOutput struct {
	Items []MemberPortalNoticeItem
	Total int
}
