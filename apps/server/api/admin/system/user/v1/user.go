package v1

import "github.com/gogf/gf/v2/os/gtime"

import (
	systemapi "vogo/api/admin/system"
)

type SecurityDevice struct {
	Key       string `json:"key"`
	IP        string `json:"ip"`
	Agent     string `json:"agent"`
	LoginTime string `json:"loginTime"`
	Method    string `json:"method"`
}

type SecurityBinding struct {
	Provider string `json:"provider"`
	Status   string `json:"status"`
	BoundAt  string `json:"boundAt"`
}

type SecurityEvent struct {
	Action      string `json:"action"`
	CreatedAt   string `json:"createdAt"`
	Actor       string `json:"actor"`
	Destination string `json:"destination"`
	Result      string `json:"result"`
}

// Item 用户项
type Item struct {
	systemapi.AuditInfo
	IdentitySourceId   int64    `json:"identitySourceId,string"`
	Id                 int64    `json:"id,string"`
	Username           string   `json:"username"`
	RealName           string   `json:"realName"`
	Avatar             string   `json:"avatar" dc:"头像的签名访问地址"`
	AvatarAttachmentId int64    `json:"avatarAttachmentId,string" dc:"头像附件，编辑时原样提交表示不换头像"`
	Email              string   `json:"email"`
	Phone              string   `json:"phone"`
	Gender             int      `json:"gender"`
	DeptId             int64    `json:"deptId,string"`
	DeptName           string   `json:"deptName"`
	PostIds            string   `json:"postIds"`
	RoleIds            []string `json:"roleIds"`
	// RoleNames 是生效的角色（含身份源授予）名称；PostNames 是岗位名称。
	RoleNames []string `json:"roleNames"`
	PostNames []string `json:"postNames"`
	// LastLoginAt 最近一次登录成功的时间
	LastLoginAt              string   `json:"lastLoginAt" dc:"最近一次登录成功的时间（UTC，RFC3339），从未登录为空"`
	IsPlatformSuperAdmin     bool     `json:"isPlatformSuperAdmin"`
	IsLastPlatformSuperAdmin bool     `json:"isLastPlatformSuperAdmin"`
	DeptScopeIds             []string `json:"deptScopeIds"`
	ValidFrom                string   `json:"validFrom" dc:"账号生效时间（UTC，RFC3339），空表示不限"`
	ValidUntil               string   `json:"validUntil" dc:"账号失效时间（UTC，RFC3339），空表示不限"`
	LockedUntil              string   `json:"lockedUntil" dc:"手动锁定截止时间（UTC，RFC3339），空表示未锁定"`
	IsLocked                 bool     `json:"isLocked"`
	PasswordChangeRequested  bool     `json:"passwordChangeRequested" dc:"是否已设置下次登录强制改密"`
	MfaEnabled               bool     `json:"mfaEnabled" dc:"是否已开启二次验证"`
	RestoreRenamedFrom       string   `json:"restoreRenamedFrom" dc:"恢复租户备份时账号名撞上、被自动改名前的账号名；空表示没有待处理的自动改名"`
	RestoreRenamedAt         string   `json:"restoreRenamedAt" dc:"恢复租户备份时自动改名的时间（UTC，RFC3339），没有时为空"`
	Status                   int      `json:"status"`
	Remark                   string   `json:"remark"`
}

type Fields struct {
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`

	Username           string      `json:"username" v:"required|max-length:64#auth.username_empty|auth.username_too_long"`
	Password           string      `json:"password" v:"max-length:128#auth.password_input_too_long"`
	RealName           string      `json:"realName" v:"max-length:64#user.real_name_too_long"`
	AvatarAttachmentId int64       `json:"avatarAttachmentId,string" v:"min:0#user.avatar_attachment_invalid" dc:"头像附件：0 表示没有头像；换头像时先调用上传头像接口"`
	Email              string      `json:"email" v:"email|max-length:128#common.email_invalid|user.email_too_long"`
	Phone              string      `json:"phone" v:"regex:^[0-9+() -]*$|max-length:20#common.phone_invalid|user.phone_too_long"`
	Gender             int         `json:"gender" d:"0" v:"in:0,1,2#user.gender_invalid"`
	DeptId             int64       `json:"deptId" v:"min:0#user.dept_invalid"`
	PostIds            string      `json:"postIds" v:"max-length:255#user.post_ids_too_long"`
	RoleIds            []int64     `json:"roleIds" v:"max-length:1000#user.roles_too_many"`
	DeptScopeIds       []int64     `json:"deptScopeIds" v:"max-length:1000#user.scope_depts_too_many"`
	ValidFrom          *gtime.Time `json:"validFrom"`
	ValidUntil         *gtime.Time `json:"validUntil"`
	Status             int         `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark             string      `json:"remark" v:"max-length:500#common.remark_too_long"`
}
