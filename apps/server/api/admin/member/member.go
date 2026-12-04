package member

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// TenantMemberListReq 会员列表请求。
type TenantMemberListReq struct {
	Filters  string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	g.Meta   `path:"/list" method:"get" tags:"会员管理" summary:"获取会员列表" transaction:"service"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword  string `json:"keyword" v:"max-length:100#关键字不能超过100个字符"`
	Status   int    `json:"status" d:"-1"`
	LevelId  int64  `json:"levelId"`
	GroupId  int64  `json:"groupId"`
}

// TenantMemberListRes 会员列表响应。
type TenantMemberListRes struct {
	SearchableFields []string           `json:"searchableFields"`
	Items            []TenantMemberItem `json:"items"`
	Total            int                `json:"total"`
}

// TenantMemberItem 会员列表项。
type TenantMemberItem struct {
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
	Gender             int    `json:"gender" v:"in:0,1,2#性别值无效"`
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
	Username           string `json:"username" v:"required|max-length:100#会员账号不能为空|会员账号不能超过100个字符"`
	Phone              string `json:"phone" v:"max-length:32#手机号不能超过32个字符"`
	Email              string `json:"email" v:"max-length:160#邮箱不能超过160个字符"`
	Password           string `json:"password" v:"max-length:128#密码不能超过128个字符"`
	Nickname           string `json:"nickname" v:"max-length:100#昵称不能超过100个字符"`
	RealName           string `json:"realName" v:"length:0,100#真实姓名不能超过100个字符"`
	AvatarAttachmentId int64  `json:"avatarAttachmentId"`
	Gender             int    `json:"gender"`
	Birthday           string `json:"birthday" v:"length:0,10#出生日期格式无效"`
	LevelId            int64  `json:"levelId"`
	GroupId            int64  `json:"groupId"`
	Status             int    `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Remark             string `json:"remark" v:"max-length:500#备注不能超过500个字符"`
}

type TenantMemberEditRes struct{}

type TenantMemberAvatarUploadReq struct {
	g.Meta `path:"/avatar/upload" method:"post" tags:"会员管理" summary:"上传会员头像" mime:"multipart/form-data" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#请选择头像图片"`
}

type TenantMemberAvatarUploadRes struct {
	AttachmentId int64  `json:"attachmentId,string"`
	Url          string `json:"url"`
}

// TenantMemberDeleteReq 会员删除请求。
type TenantMemberDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"会员管理" summary:"删除会员" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的会员|单次批量操作最多支持100项"`
}

type TenantMemberDeleteRes struct{}

// TenantMemberStatusReq 会员状态请求。
type TenantMemberStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"会员管理" summary:"修改会员状态" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择会员|单次批量操作最多支持100项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

type TenantMemberStatusRes struct{}

// TenantMemberResetPasswordReq 重置会员密码请求。
type TenantMemberResetPasswordReq struct {
	g.Meta   `path:"/reset-password" method:"post" tags:"会员管理" summary:"重置会员密码" transaction:"service"`
	Id       int64  `json:"id" v:"required#会员ID不能为空"`
	Password string `json:"password" v:"required|max-length:128#新密码不能为空|新密码不能超过128个字符"`
}

type TenantMemberResetPasswordRes struct{}

// TenantMemberResetMfaReq 重置会员二次验证：会员丢了验证器又没有恢复码时使用，清空后会员的全部会话失效。
type TenantMemberResetMfaReq struct {
	g.Meta `path:"/reset-mfa" method:"post" tags:"会员管理" summary:"重置会员二次验证" transaction:"service"`
	Id     int64 `json:"id" v:"required#会员ID不能为空"`
}

type TenantMemberResetMfaRes struct{}

type TenantMemberCSVImportReq struct {
	g.Meta `path:"/import" method:"post" tags:"会员管理" summary:"导入会员 CSV" mime:"multipart/form-data" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#请选择 CSV 文件"`
}

type TenantMemberCSVImportRes struct {
	Imported int      `json:"imported"`
	Failed   int      `json:"failed"`
	Errors   []string `json:"errors"`
}

// TenantMemberLevelListReq 会员等级列表请求。
type TenantMemberLevelListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta   `path:"/level/list" method:"get" tags:"会员等级" summary:"获取会员等级列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"50" v:"min:1|max:100"`
	Keyword  string `json:"keyword" v:"max-length:100#关键字不能超过100个字符"`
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
	Sort      int     `json:"sort"`
	Remark    string  `json:"remark"`
}

type TenantMemberLevelEditReq struct {
	g.Meta    `path:"/level/edit" method:"post" tags:"会员等级" summary:"创建或更新会员等级"`
	Id        int64   `json:"id"`
	Name      string  `json:"name" v:"required|max-length:100#等级名称不能为空|等级名称不能超过100个字符"`
	Code      string  `json:"code" v:"required|max-length:64#等级编码不能为空|等级编码不能超过64个字符"`
	PointsMin int64   `json:"pointsMin" v:"min:0#最低积分不能小于0"`
	Discount  float64 `json:"discount" d:"1"`
	Status    int     `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort      int     `json:"sort"`
	Remark    string  `json:"remark" v:"max-length:500#备注不能超过500个字符"`
}

type TenantMemberLevelEditRes struct{}

type TenantMemberLevelDeleteReq struct {
	g.Meta `path:"/level/delete" method:"post" tags:"会员等级" summary:"删除会员等级"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的会员等级|单次批量操作最多支持100项"`
}

type TenantMemberLevelDeleteRes struct{}

type TenantMemberLevelStatusReq struct {
	g.Meta `path:"/level/status" method:"post" tags:"会员等级" summary:"修改会员等级状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择会员等级|单次批量操作最多支持100项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

type TenantMemberLevelStatusRes struct{}

type TenantMemberPointsAdjustReq struct {
	g.Meta    `path:"/points/adjust" method:"post" tags:"会员积分" summary:"调整会员积分"`
	RequestID string `json:"requestId" v:"required|max-length:64|regex:^[A-Za-z0-9_-]{16,64}$#请提供调整幂等标识|调整幂等标识不能超过64个字符|调整幂等标识须为16到64位字母、数字、下划线或短横线" dc:"本次调整的幂等标识；重试必须保留，不能用于另一笔调整"`
	MemberId  int64  `json:"memberId" v:"required#会员ID不能为空"`
	Points    int64  `json:"points" v:"required#积分不能为空"`
	Reason    string `json:"reason" v:"required|max-length:255#调整原因不能为空|调整原因不能超过255个字符"`
}

type TenantMemberPointsAdjustRes struct {
	LogID   int64 `json:"logId,string"`
	Balance int64 `json:"balance"`
}

type TenantMemberPointsLogListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	Username    string `json:"username" v:"max-length:200"`
	ChangeType  string `json:"changeType" v:"max-length:200"`
	Reason      string `json:"reason" v:"max-length:200"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta   `path:"/points-log/list" method:"get" tags:"会员积分" summary:"获取会员积分流水"`
	Page     int   `json:"page" d:"1" v:"min:1"`
	PageSize int   `json:"pageSize" d:"10" v:"min:1|max:100"`
	MemberId int64 `json:"memberId"`
}

type TenantMemberPointsLogListRes struct {
	Items []TenantMemberPointsLogItem `json:"items"`
	Total int                         `json:"total"`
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
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	Ip          string `json:"ip" v:"max-length:200"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`

	g.Meta   `path:"/login-log/list" method:"get" tags:"会员登录日志" summary:"获取会员登录日志"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Keyword  string `json:"keyword" v:"max-length:100#关键字不能超过100个字符"`
	Success  string `json:"success" v:"max-length:8#登录结果筛选值无效"`
}

type TenantMemberLoginLogListRes struct {
	Items []TenantMemberLoginLogItem `json:"items"`
	Total int                        `json:"total"`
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
