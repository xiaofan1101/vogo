package consts

// 通用状态
const (
	StatusEnabled  = 1 // 启用
	StatusDisabled = 2 // 禁用
)

// 租户状态
const (
	TenantStatusEnabled  = 1 // 启用
	TenantStatusDisabled = 2 // 停用
	TenantStatusExpired  = 3 // 已过期
	TenantStatusGrace    = 4 // 宽限期
)

// 内置租户与角色编码
const (
	DefaultTenantId            = "default"
	RoleCodePlatformSuperAdmin = "superadmin"
	RoleCodePlatformAdmin      = "admin"
	RoleCodeTenantAdmin        = "tenant_admin"
)

// 响应码
const (
	CodeSuccess = 0  // 成功
	CodeError   = -1 // 通用错误
)

// 上下文 key
const (
	CtxKeyTenantId       = "tenantId"
	CtxKeyUserId         = "userId"
	CtxKeyUsername       = "username"
	CtxKeyRoleIds        = "roleIds"
	CtxKeySessionVersion = "sessionVersion"
	CtxKeySessionId      = "sessionId"
	CtxKeyTraceId        = "traceId"
)
