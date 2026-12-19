package member

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// TenantMemberListReq 会员列表请求。
type TenantMemberListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"会员管理" summary:"获取会员列表" transaction:"service"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword       string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status        int    `json:"status" d:"-1"`
	LevelId       int64  `json:"levelId"`
	GroupId       int64  `json:"groupId"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

// TenantMemberListRes 会员列表响应。
type TenantMemberListRes struct {
	SearchableFields []string           `json:"searchableFields"`
	Items            []TenantMemberItem `json:"items"`
	Total            int                `json:"total"`
	TotalCapped      bool               `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

// TenantMemberItem 会员列表项。
type TenantMemberItem struct {
	MfaEnabled              bool   `json:"mfaEnabled"`
	HasLocalPassword        bool   `json:"hasLocalPassword"`
	PasswordChangeRequested bool   `json:"passwordChangeRequested"`
	IsLocked                bool   `json:"isLocked"`
	LockedUntil             string `json:"lockedUntil"`
	ValidFrom               string `json:"validFrom"`
	ValidUntil              string `json:"validUntil"`

	AuditInfo
	Id                 int64  `json:"id,string"`
	UserId             string `json:"userId"`
	Username           string `json:"username"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	EmailVerified      bool   `json:"emailVerified" dc:"邮箱是否已由会员在会员中心用验证码验证；后台或导入改邮箱后变为未验证"`
	Nickname           string `json:"nickname"`
	RealName           string `json:"realName"`
	AvatarAttachmentId int64  `json:"avatarAttachmentId,string"`
	AvatarUrl          string `json:"avatarUrl"`
	Gender             int    `json:"gender" v:"in:0,1,2#member.gender_value_invalid"`
	Birthday           string `json:"birthday"`
	LevelId            int64  `json:"levelId,string"`
	LevelName          string `json:"levelName"`
	GroupId            int64  `json:"groupId,string"`
	GroupName          string `json:"groupName"`
	Points             int64  `json:"points"`
	Balance            int64  `json:"balance"`
	Status             int    `json:"status"`
	RegisterAt         string `json:"registerAt"`
	RegisterIp         string `json:"registerIp"`
	LastLoginAt        string `json:"lastLoginAt"`
	Remark             string `json:"remark"`
	// 注册时同意的协议版本和同意时间，只读；后台创建、导入的会员为空。
	TermsVersion    string `json:"termsVersion" dc:"注册时同意的用户协议版本"`
	PrivacyVersion  string `json:"privacyVersion" dc:"注册时同意的隐私政策版本"`
	LegalAcceptedAt string `json:"legalAcceptedAt" dc:"注册时同意用户协议和隐私政策的时间"`
}

// TenantMemberEditReq 会员编辑请求。
type TenantMemberEditReq struct {
	g.Meta             `path:"/edit" method:"post" tags:"会员管理" summary:"创建或更新会员" transaction:"service"`
	Id                 int64  `json:"id"`
	Username           string `json:"username" v:"required|max-length:100#member.username_required|member.username_too_long"`
	Phone              string `json:"phone" v:"max-length:32#member.phone_too_long"`
	Email              string `json:"email" v:"max-length:160#common.email_too_long"`
	Password           string `json:"password" v:"max-length:128#auth.password_input_too_long"`
	Nickname           string `json:"nickname" v:"max-length:100#member.nickname_too_long"`
	RealName           string `json:"realName" v:"length:0,100#member.real_name_too_long"`
	AvatarAttachmentId int64  `json:"avatarAttachmentId"`
	Gender             int    `json:"gender"`
	Birthday           string `json:"birthday" v:"length:0,10#member.birthday_invalid"`
	LevelId            int64  `json:"levelId"`
	GroupId            int64  `json:"groupId"`
	Status             int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark             string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

type TenantMemberEditRes struct{}

type TenantMemberAvatarUploadReq struct {
	g.Meta `path:"/avatar/upload" method:"post" tags:"会员管理" summary:"上传会员头像" mime:"multipart/form-data" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#member.avatar_required"`
}

type TenantMemberAvatarUploadRes struct {
	AttachmentId int64  `json:"attachmentId,string"`
	Url          string `json:"url"`
}

// TenantMemberDeleteReq 会员删除请求。
type TenantMemberDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"会员管理" summary:"删除会员" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.delete_members_required|common.batch_limit"`
}

type TenantMemberDeleteRes struct{}

// TenantMemberStatusReq 会员状态请求。
type TenantMemberStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"会员管理" summary:"修改会员状态" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.member_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type TenantMemberStatusRes struct{}

// TenantMemberResetPasswordReq 重置会员密码请求。
type TenantMemberResetPasswordReq struct {
	g.Meta   `path:"/reset-password" method:"post" tags:"会员管理" summary:"重置会员密码" transaction:"service"`
	Id       int64  `json:"id" v:"required#member.id_required"`
	Password string `json:"password" v:"required|max-length:128#member.new_password_required|member.new_password_too_long"`
}

type TenantMemberResetPasswordRes struct{}

// TenantMemberResetMfaReq 重置会员二次验证：会员丢了验证器又没有恢复码时使用，清空后会员的全部会话失效。
type TenantMemberResetMfaReq struct {
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	g.Meta       `path:"/reset-mfa" method:"post" tags:"会员管理" summary:"重置会员二次验证" transaction:"service"`
	Id           int64 `json:"id" v:"required#member.id_required"`
}

type TenantMemberResetMfaRes struct{}

type TenantMemberCSVImportReq struct {
	g.Meta `path:"/import" method:"post" tags:"会员管理" summary:"导入会员 CSV" mime:"multipart/form-data" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#member.csv_file_required"`
}

type TenantMemberCSVImportRes struct {
	Imported int      `json:"imported"`
	Failed   int      `json:"failed"`
	Errors   []string `json:"errors"`
}

// TenantMemberLevelListReq 会员等级列表请求。
type TenantMemberLevelListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta   `path:"/level/list" method:"get" tags:"会员等级" summary:"获取会员等级列表"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"50" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status   int    `json:"status" d:"-1"`
}

type TenantMemberLevelListRes struct {
	Items []TenantMemberLevelItem `json:"items"`
	Total int                     `json:"total"`
}

type TenantMemberLevelItem struct {
	AuditInfo
	Id        int64   `json:"id,string"`
	Name      string  `json:"name"`
	Code      string  `json:"code"`
	PointsMin int64   `json:"pointsMin"`
	Discount  float64 `json:"discount"`
	Status    int     `json:"status"`
	Remark    string  `json:"remark"`
}

type TenantMemberLevelEditReq struct {
	g.Meta    `path:"/level/edit" method:"post" tags:"会员等级" summary:"创建或更新会员等级"`
	Id        int64   `json:"id"`
	Name      string  `json:"name" v:"required|max-length:100#member.level_name_required|member.level_name_too_long"`
	Code      string  `json:"code" v:"required|max-length:64#member.level_code_required|member.level_code_too_long"`
	PointsMin int64   `json:"pointsMin" v:"min:0#member.points_min_negative"`
	Discount  float64 `json:"discount" d:"1"`
	Status    int     `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark    string  `json:"remark" v:"max-length:500#common.remark_too_long"`
}

type TenantMemberLevelEditRes struct{}

type TenantMemberLevelDeleteReq struct {
	g.Meta `path:"/level/delete" method:"post" tags:"会员等级" summary:"删除会员等级"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.delete_levels_required|common.batch_limit"`
}

type TenantMemberLevelDeleteRes struct{}

type TenantMemberLevelStatusReq struct {
	g.Meta `path:"/level/status" method:"post" tags:"会员等级" summary:"修改会员等级状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.levels_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type TenantMemberLevelStatusRes struct{}

type TenantMemberPointsAdjustReq struct {
	g.Meta    `path:"/points/adjust" method:"post" tags:"会员积分" summary:"调整会员积分"`
	RequestID string `json:"requestId" v:"required|max-length:64|regex:^[A-Za-z0-9_-]{16,64}$#member.points_request_id_required|member.points_request_id_too_long|member.points_request_id_invalid" dc:"本次调整的幂等标识；重试必须保留，不能用于另一笔调整"`
	MemberId  int64  `json:"memberId" v:"required#member.id_required"`
	Points    int64  `json:"points" v:"required#member.points_required"`
	Reason    string `json:"reason" v:"required|max-length:255#member.adjust_reason_required|member.adjust_reason_too_long"`
}

type TenantMemberPointsAdjustRes struct {
	LogID   int64 `json:"logId,string"`
	Balance int64 `json:"balance"`
}

type TenantMemberPointsLogListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Username      string `json:"username" v:"max-length:200#member.filter_too_long"`
	ChangeType    string `json:"changeType" v:"max-length:200#member.filter_too_long"`
	Reason        string `json:"reason" v:"max-length:200#member.filter_too_long"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta     `path:"/points-log/list" method:"get" tags:"会员积分" summary:"获取会员积分流水"`
	Page       int   `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int   `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	MemberId   int64 `json:"memberId"`
	ExactTotal bool  `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type TenantMemberPointsLogListRes struct {
	Items       []TenantMemberPointsLogItem `json:"items"`
	Total       int                         `json:"total"`
	TotalCapped bool                        `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

type TenantMemberPointsLogItem struct {
	Id         int64  `json:"id,string"`
	MemberId   int64  `json:"memberId,string"`
	Username   string `json:"username"`
	ChangeType string `json:"changeType"`
	Points     int64  `json:"points"`
	Balance    int64  `json:"balance"`
	Reason     string `json:"reason"`
	CreatedAt  string `json:"createdAt"`
}

type TenantMemberLoginLogListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Ip            string `json:"ip" v:"max-length:200#member.filter_too_long"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta     `path:"/login-log/list" method:"get" tags:"会员登录日志" summary:"获取会员登录日志"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword    string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Success    string `json:"success" v:"max-length:8#member.login_result_filter_invalid"`
	ExactTotal bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type TenantMemberLoginLogListRes struct {
	Items       []TenantMemberLoginLogItem `json:"items"`
	Total       int                        `json:"total"`
	TotalCapped bool                       `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

type TenantMemberLoginLogItem struct {
	Id        int64  `json:"id,string"`
	MemberId  int64  `json:"memberId,string"`
	Username  string `json:"username"`
	Ip        string `json:"ip"`
	UserAgent string `json:"userAgent"`
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	CreatedAt string `json:"createdAt"`
}
