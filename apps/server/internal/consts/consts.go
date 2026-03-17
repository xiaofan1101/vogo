package consts

// 通用状态
const (
	StatusEnabled  = 1 // 启用
	StatusDisabled = 2 // 禁用
)

// 响应码
const (
	CodeSuccess = 0  // 成功
	CodeError   = -1 // 通用错误
)

// 上下文 key
const (
	CtxKeyTenantId = "tenantId"
	CtxKeyUserId   = "userId"
	CtxKeyUsername  = "username"
	CtxKeyRoleIds  = "roleIds"
	CtxKeyTraceId  = "traceId"
)
