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
	UserId             int64    `json:"userId,string"`
	TenantId           string   `json:"tenantId"`
	Username           string   `json:"username"`
	RealName           string   `json:"realName"`
	Avatar             string   `json:"avatar"`
	Roles              []string `json:"roles"`
	HomePath           string   `json:"homePath"`
	Desc               string   `json:"desc"`
	MustChangePassword bool     `json:"mustChangePassword"`
	PasswordExpired    bool     `json:"passwordExpired" dc:"本地密码超过有效天数，需先修改密码"`
	MfaSetupRequired   bool     `json:"mfaSetupRequired" dc:"租户要求开启二次验证而账号尚未绑定，需先到个人中心绑定"`
}

// UserListReq 用户列表请求
type UserListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	Phone       string `json:"phone" v:"max-length:200"`
	Email       string `json:"email" v:"max-length:200"`
	RoleId      int64  `json:"roleId" v:"min:0"`
	LockedState string `json:"lockedState" v:"in:locked,unlocked"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`
	g.Meta      `path:"/list" method:"get" tags:"用户管理" summary:"获取用户列表"`
	Page        int    `json:"page" d:"1" v:"min:1"`
	PageSize    int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Username    string `json:"username" v:"max-length:64#用户名不能超过64个字符"`
	RealName    string `json:"realName" v:"max-length:64#姓名不能超过64个字符"`
	DeptId      int64  `json:"deptId"`
	Status      int    `json:"status"`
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
	IdentitySourceId int64    `json:"identitySourceId,string"`
	Id               int64    `json:"id,string"`
	Username         string   `json:"username"`
	RealName         string   `json:"realName"`
	Avatar           string   `json:"avatar"`
	Email            string   `json:"email"`
	Phone            string   `json:"phone"`
	Gender           int      `json:"gender"`
	DeptId           int64    `json:"deptId,string"`
	DeptName         string   `json:"deptName"`
	PostIds          string   `json:"postIds"`
	RoleIds          []string `json:"roleIds"`
	// RoleNames 是生效的角色（含身份源授予）名称；PostNames 是岗位名称。
	RoleNames []string `json:"roleNames"`
	PostNames []string `json:"postNames"`
	// LastLoginAt 最近一次登录成功的时间
	LastLoginAt              *gtime.Time `json:"lastLoginAt"`
	IsPlatformSuperAdmin     bool        `json:"isPlatformSuperAdmin"`
	IsLastPlatformSuperAdmin bool        `json:"isLastPlatformSuperAdmin"`
	DeptScopeIds             []string    `json:"deptScopeIds"`
	ValidFrom                *gtime.Time `json:"validFrom"`
	ValidUntil               *gtime.Time `json:"validUntil"`
	LockedUntil              *gtime.Time `json:"lockedUntil"`
	IsLocked                 bool        `json:"isLocked"`
	MfaEnabled               bool        `json:"mfaEnabled" dc:"是否已开启二次验证"`
	Status                   int         `json:"status"`
	Sort                     int         `json:"sort"`
	Remark                   string      `json:"remark"`
}

// UserEditReq 用户编辑请求（创建/更新）
type UserEditReq struct {
	g.Meta       `path:"/edit" method:"post" tags:"用户管理" summary:"创建或更新用户" transaction:"service"`
	Id           int64       `json:"id"`
	Username     string      `json:"username" v:"required|max-length:64#用户名不能为空|用户名不能超过64个字符"`
	Password     string      `json:"password" v:"max-length:128#密码不能超过128个字符"`
	RealName     string      `json:"realName" v:"max-length:64#姓名不能超过64个字符"`
	Avatar       string      `json:"avatar" v:"max-length:255#头像地址不能超过255个字符"`
	Email        string      `json:"email" v:"email|max-length:128#邮箱格式不正确|邮箱不能超过128个字符"`
	Phone        string      `json:"phone" v:"regex:^[0-9+() -]*$|max-length:20#手机号格式不正确|手机号不能超过20个字符"`
	Gender       int         `json:"gender" d:"0" v:"in:0,1,2#性别值无效"`
	DeptId       int64       `json:"deptId" v:"min:0#部门无效"`
	PostIds      string      `json:"postIds" v:"max-length:255#选择的岗位过多，岗位编号合计不能超过255个字符"`
	RoleIds      []int64     `json:"roleIds" v:"max-length:1000#角色最多选择1000个"`
	DeptScopeIds []int64     `json:"deptScopeIds" v:"max-length:1000#数据范围部门最多选择1000个，请改选上级部门"`
	ValidFrom    *gtime.Time `json:"validFrom"`
	ValidUntil   *gtime.Time `json:"validUntil"`
	Status       int         `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort         int         `json:"sort" d:"0"`
	Remark       string      `json:"remark" v:"max-length:500#备注不能超过500个字符"`
}

// UserEditRes 用户编辑响应
type UserEditRes struct{}

// UserDeleteReq 用户删除请求
type UserDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"用户管理" summary:"删除用户" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的用户|单次批量操作最多支持 100 项"`
}

// UserDeleteRes 用户删除响应
type UserDeleteRes struct{}

// UserStatusReq 用户状态修改请求
type UserStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"用户管理" summary:"修改用户状态" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择用户|单次批量操作最多支持 100 项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// UserStatusRes 用户状态修改响应
type UserStatusRes struct{}

// UserResetPasswordReq 重置密码请求
type UserResetPasswordReq struct {
	g.Meta   `path:"/reset-password" method:"post" tags:"用户管理" summary:"重置用户密码" transaction:"service"`
	Ids      []int64 `json:"ids" v:"required|max-length:20#请选择用户|一次最多重置 20 个账号的密码"`
	Password string  `json:"password" v:"required|max-length:128#新密码不能为空|新密码不能超过128个字符"`
}

// UserResetPasswordRes 重置密码响应
type UserResetPasswordRes struct{}

// UserDeptReq 批量调整用户部门请求
type UserDeptReq struct {
	g.Meta `path:"/dept" method:"post" tags:"用户管理" summary:"批量调整用户部门" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择用户|单次批量操作最多支持 100 项"`
	DeptId int64   `json:"deptId" v:"min:0#部门无效"`
}

// UserDeptRes 批量调整用户部门响应
type UserDeptRes struct{}

// UserLockReq 手动锁定用户请求
type UserLockReq struct {
	g.Meta      `path:"/lock" method:"post" tags:"用户管理" summary:"手动锁定用户"`
	Id          int64       `json:"id" v:"required#用户ID不能为空"`
	LockedUntil *gtime.Time `json:"lockedUntil" v:"required#锁定截止时间不能为空"`
}

// UserLockRes 手动锁定用户响应
type UserLockRes struct{}

// UserUnlockReq 解除用户登录锁定请求
type UserUnlockReq struct {
	g.Meta `path:"/unlock" method:"post" tags:"用户管理" summary:"解除用户登录锁定"`
	Id     int64 `json:"id" v:"required#用户ID不能为空"`
}

// UserUnlockRes 解除用户登录锁定响应
type UserUnlockRes struct{}

type UserCSVImportReq struct {
	g.Meta `path:"/import" method:"post" tags:"用户管理" summary:"导入用户 CSV" mime:"multipart/form-data" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#请选择 CSV 文件"`
}

type UserCSVImportRes struct {
	Imported int      `json:"imported"`
	Failed   int      `json:"failed"`
	Errors   []string `json:"errors"`
}

// UserChangePasswordReq 修改当前用户密码请求
type UserChangePasswordReq struct {
	g.Meta      `path:"/change-password" method:"post" tags:"用户" summary:"修改当前用户密码" transaction:"service"`
	OldPassword string `json:"oldPassword" v:"required|max-length:128#旧密码不能为空|旧密码不能超过128个字符"`
	NewPassword string `json:"newPassword" v:"required|length:8,64#新密码不能为空|新密码长度必须为8到64位"`
}

// UserChangePasswordRes 修改当前用户密码响应
type UserChangePasswordRes struct{}

type UserProfileReq struct {
	g.Meta `path:"/profile" method:"get" tags:"用户" summary:"获取当前用户资料"`
}

type UserProfileRes struct {
	IdentitySourceId int64  `json:"identitySourceId,string"`
	UserId           int64  `json:"userId,string"`
	Username         string `json:"username"`
	RealName         string `json:"realName"`
	Avatar           string `json:"avatar"`
	Email            string `json:"email"`
	Phone            string `json:"phone"`
	Gender           int    `json:"gender"`
}

type UserProfileUpdateReq struct {
	g.Meta   `path:"/profile" method:"post" tags:"用户" summary:"更新当前用户资料"`
	RealName string `json:"realName" v:"max-length:64#姓名不能超过64个字符"`
	Avatar   string `json:"avatar" v:"max-length:255#头像地址不能超过255个字符"`
	Email    string `json:"email" v:"email|max-length:128#邮箱格式不正确|邮箱不能超过128个字符"`
	Phone    string `json:"phone" v:"regex:^[0-9+() -]*$|max-length:20#手机号格式不正确|手机号不能超过20个字符"`
	Gender   int    `json:"gender" v:"in:0,1,2#性别值无效"`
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
