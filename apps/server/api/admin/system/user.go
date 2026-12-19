package system

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"
)

// GetUserInfoReq 获取用户信息请求
type GetUserInfoReq struct {
	g.Meta `path:"/info" method:"get" tags:"用户" summary:"获取当前用户信息"`
}

// GetUserInfoRes 用户信息响应
type GetUserInfoRes struct {
	UserId                         int64    `json:"userId,string"`
	TenantId                       string   `json:"tenantId"`
	Username                       string   `json:"username"`
	RealName                       string   `json:"realName"`
	Avatar                         string   `json:"avatar" dc:"头像的签名访问地址，没有头像时为空"`
	AvatarExpiresAt                int64    `json:"avatarExpiresAt" dc:"头像访问地址的过期时间（Unix 秒），前端在此之前重新读取"`
	Roles                          []string `json:"roles"`
	HomePath                       string   `json:"homePath"`
	Desc                           string   `json:"desc"`
	SessionPasswordChangeRequested bool     `json:"sessionPasswordChangeRequested" dc:"本次登录受管理员的改密要求限制，需先修改密码；要求是在本次登录之后才设的不算"`
	MustChangePassword             bool     `json:"mustChangePassword"`
	PasswordExpired                bool     `json:"passwordExpired" dc:"本地密码超过有效天数，需先修改密码"`
	MfaSetupRequired               bool     `json:"mfaSetupRequired" dc:"租户或个人策略要求开启二次验证而账号尚未绑定，需先完成绑定"`
	LocalPassword                  bool     `json:"localPassword" dc:"是否有本地登录密码，用于本人确认联系方式和关闭验证器"`
	// TenantMaintenance 不为空时租户在维护中，只能查看、不能修改：tenant 平台给这个租户设的维护，platform 平台整体维护。
	TenantMaintenance          string `json:"tenantMaintenance" dc:"维护范围：tenant 这个租户单独设的维护，platform 平台整体维护；不在维护中时为空"`
	TenantMaintenanceStartedAt string `json:"tenantMaintenanceStartedAt" dc:"租户进入维护的时间，不在维护中时为空"`
}

// UserListReq 用户列表请求
type UserListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Phone         string `json:"phone" v:"max-length:200#user.phone_filter_too_long"`
	Email         string `json:"email" v:"max-length:200#user.email_filter_too_long"`
	RoleId        int64  `json:"roleId" v:"min:0#user.role_filter_invalid"`
	LockedState   string `json:"lockedState" v:"in:locked,unlocked#user.locked_state_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"用户管理" summary:"获取用户列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Username      string `json:"username" v:"max-length:64#auth.username_too_long"`
	RealName      string `json:"realName" v:"max-length:64#user.real_name_too_long"`
	DeptId        int64  `json:"deptId"`
	Status        int    `json:"status"`
}

// UserListRes 用户列表响应
type UserListRes struct {
	SearchableFields []string   `json:"searchableFields"`
	Items            []UserItem `json:"items"`
	Total            int        `json:"total"`
}

// UserItem 用户项
type UserItem struct {
	AuditInfo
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

// UserEditReq 用户编辑请求（创建/更新）
type UserEditReq struct {
	g.Meta             `path:"/edit" method:"post" tags:"用户管理" summary:"创建或更新用户" transaction:"service"`
	OperatorCode       string      `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Id                 int64       `json:"id"`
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

// UserEditRes 用户编辑响应
type UserEditRes struct{}

// UserDeleteReq 用户删除请求
type UserDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"用户管理" summary:"删除用户" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#user.delete_ids_required|common.batch_limit"`
}

// UserDeleteRes 用户删除响应
type UserDeleteRes struct{}

// UserStatusReq 用户状态修改请求
type UserStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"用户管理" summary:"修改用户状态" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#user.ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// UserStatusRes 用户状态修改响应
type UserStatusRes struct{}

// UserResetPasswordReq 重置密码请求
type UserResetPasswordReq struct {
	g.Meta       `path:"/reset-password" method:"post" tags:"用户管理" summary:"重置用户密码" transaction:"service"`
	OperatorCode string  `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Ids          []int64 `json:"ids" v:"required|max-length:20#user.ids_required|user.reset_password_too_many"`
	Password     string  `json:"password" v:"required|max-length:128#user.new_password_required|user.new_password_too_long"`
}

// UserResetPasswordRes 重置密码响应
type UserResetPasswordRes struct{}

// UserPasswordChangeRequestReq 手动要求或取消下次登录改密，不重置密码。
type UserPasswordChangeRequestReq struct {
	g.Meta `path:"/password-change-request" method:"post" tags:"用户管理" summary:"设置或取消下次登录强制改密"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#user.ids_required|common.batch_limit"`
	Action string  `json:"action" v:"required|in:require,cancel#user.password_change_action_required|user.password_change_action_invalid" dc:"require 要求下次登录修改密码，cancel 只取消手动要求"`
}

type UserPasswordChangeRequestRes struct{}

// UserDeptReq 批量调整用户部门请求
type UserDeptReq struct {
	g.Meta `path:"/dept" method:"post" tags:"用户管理" summary:"批量调整用户部门" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#user.ids_required|common.batch_limit"`
	DeptId int64   `json:"deptId" v:"min:0#user.dept_invalid"`
}

// UserDeptRes 批量调整用户部门响应
type UserDeptRes struct{}

// UserLockReq 手动锁定用户请求
type UserLockReq struct {
	g.Meta      `path:"/lock" method:"post" tags:"用户管理" summary:"手动锁定用户"`
	Id          int64       `json:"id" v:"required#user.id_required"`
	LockedUntil *gtime.Time `json:"lockedUntil" v:"required#user.locked_until_required"`
}

// UserLockRes 手动锁定用户响应
type UserLockRes struct{}

// UserUnlockReq 解除用户登录锁定请求
type UserUnlockReq struct {
	g.Meta `path:"/unlock" method:"post" tags:"用户管理" summary:"解除用户登录锁定"`
	Id     int64 `json:"id" v:"required#user.id_required"`
}

// UserUnlockRes 解除用户登录锁定响应
type UserUnlockRes struct{}

// UserRestoreRenameHandledReq 把恢复备份时的自动改名标记为已处理：清掉账号上的标记，账号名不变。
type UserRestoreRenameHandledReq struct {
	g.Meta `path:"/restore-rename-handled" method:"post" tags:"用户管理" summary:"恢复时自动改名标记为已处理"`
	Id     int64 `json:"id" v:"required#user.id_required"`
}

// UserRestoreRenameHandledRes 恢复时自动改名标记为已处理的响应
type UserRestoreRenameHandledRes struct{}

type UserCSVImportReq struct {
	g.Meta `path:"/import" method:"post" tags:"用户管理" summary:"导入用户 CSV" mime:"multipart/form-data" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#user.import_file_required"`
}

type UserCSVImportRes struct {
	Imported int      `json:"imported"`
	Failed   int      `json:"failed"`
	Errors   []string `json:"errors"`
}

// UserChangePasswordReq 修改当前用户密码请求
type UserChangePasswordReq struct {
	g.Meta      `path:"/change-password" method:"post" tags:"用户" summary:"修改当前用户密码" transaction:"service"`
	OldPassword string `json:"oldPassword" v:"required|max-length:128#user.old_password_required|user.old_password_too_long"`
	NewPassword string `json:"newPassword" v:"required|length:8,64#user.new_password_required|user.new_password_length"`
}

// UserChangePasswordRes 修改当前用户密码响应
type UserChangePasswordRes struct{}

type UserProfileReq struct {
	g.Meta `path:"/profile" method:"get" tags:"用户" summary:"获取当前用户资料"`
}

type UserProfileRes struct {
	IdentitySourceId int64    `json:"identitySourceId,string"`
	UserId           int64    `json:"userId,string"`
	Username         string   `json:"username"`
	RealName         string   `json:"realName"`
	Email            string   `json:"email"`
	Phone            string   `json:"phone"`
	Gender           int      `json:"gender"`
	DeptName         string   `json:"deptName" dc:"所属部门，只读"`
	PostNames        []string `json:"postNames" dc:"岗位名称，只读"`
	RoleNames        []string `json:"roleNames" dc:"角色名称，只读"`
	LastLoginAt      string   `json:"lastLoginAt" dc:"最近一次登录成功的时间（UTC，RFC3339），从未登录为空"`
	CreatedAt        string   `json:"createdAt" dc:"账号创建时间（UTC，RFC3339）"`
}

// UserAvatarUploadReq 上传头像图片：只保存图片，不改任何账号的头像。
type UserAvatarUploadReq struct {
	g.Meta `path:"/avatar/upload" method:"post" tags:"用户" summary:"上传头像图片" mime:"multipart/form-data" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#user.avatar_required"`
}

type UserAvatarUploadRes struct {
	AttachmentId int64  `json:"attachmentId,string"`
	Url          string `json:"url"`
	ExpiresAt    int64  `json:"expiresAt" dc:"访问地址的过期时间（Unix 秒）"`
}

// UserProfileAvatarReq 设置当前账号的头像。
type UserProfileAvatarReq struct {
	g.Meta             `path:"/profile/avatar" method:"post" tags:"用户" summary:"设置当前用户头像"`
	AvatarAttachmentId int64 `json:"avatarAttachmentId,string" v:"min:0#user.avatar_attachment_invalid" dc:"刚上传的头像附件；0 表示移除头像"`
}

type UserProfileAvatarRes struct{}

type UserProfileUpdateReq struct {
	g.Meta       `path:"/profile" method:"post" tags:"用户" summary:"更新当前用户资料"`
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	RealName     string `json:"realName" v:"max-length:64#user.real_name_too_long"`
	Email        string `json:"email" v:"email|max-length:128#common.email_invalid|user.email_too_long"`
	Phone        string `json:"phone" v:"regex:^[0-9+() -]*$|max-length:20#common.phone_invalid|user.phone_too_long"`
	Gender       int    `json:"gender" v:"in:0,1,2#user.gender_invalid"`
}

type UserProfileUpdateRes struct{}

type NotificationPreferencesReq struct {
	g.Meta `path:"/notification-preferences" method:"get" tags:"用户" summary:"获取通知偏好"`
}

type NotificationPreferencesRes struct {
	AccountSecurity bool `json:"accountSecurity"`
	SystemMessage   bool `json:"systemMessage"`
	TodoTask        bool `json:"todoTask"`
}

type NotificationPreferencesUpdateReq struct {
	g.Meta          `path:"/notification-preferences" method:"post" tags:"用户" summary:"更新通知偏好"`
	AccountSecurity bool `json:"accountSecurity"`
	SystemMessage   bool `json:"systemMessage"`
	TodoTask        bool `json:"todoTask"`
}

type NotificationPreferencesUpdateRes struct{}

// UserPreferencesReq 当前用户的偏好设置（外观、布局、语言等）
type UserPreferencesReq struct {
	g.Meta `path:"/preferences" method:"get" tags:"用户" summary:"获取偏好设置"`
}

// UserPreferencesRes 偏好设置只含与默认值不同的项，内容由前端定义；为空表示全部使用默认值
type UserPreferencesRes struct {
	Preferences map[string]any `json:"preferences"`
}

// UserPreferencesSaveReq 保存偏好设置；为空表示全部恢复默认值
type UserPreferencesSaveReq struct {
	g.Meta      `path:"/preferences" method:"post" tags:"用户" summary:"保存偏好设置"`
	Preferences map[string]any `json:"preferences" dc:"与默认值不同的项，JSON 不超过 16KB"`
}

type UserPreferencesSaveRes struct{}
