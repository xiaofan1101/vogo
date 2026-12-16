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

// 租户续费记录的来源
const (
	TenantRenewalSourcePlatform = "platform" // 平台在租户列表里续费
	TenantRenewalSourceOrder    = "order"    // 续费订单付款后自动延长
)

// TenantDomainCondition 按访问域名找租户的查询条件，参数是小写、去掉端口的域名。唯一索引 uk_tenant_domain
// 只收非空域名，条件里也要排除空域名，PostgreSQL 才会用这个索引，否则每次都扫全表。
const TenantDomainCondition = "domain <> '' AND LOWER(domain) = ?"

// 租户订单状态
const (
	TenantOrderStatusPending = 1 // 待支付
	TenantOrderStatusPaid    = 2 // 已支付
	TenantOrderStatusClosed  = 3 // 已关闭
)

// 租户订单类型
const (
	TenantOrderTypePlatform = "platform" // 平台在商业化页面建单
	TenantOrderTypeRenewal  = "renewal"  // 租户在「我的套餐」申请续费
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

// AttachmentChunkBytes 是文件管理大文件分片上传每片的大小（8 MB），由服务器决定并在开始上传时告诉浏览器。
// S3 要求除最后一片外每片至少 5 MB、最多 10000 片：8 MB × 10000 ≈ 78 GB，远大于上传上限 5120 MB（640 片）。
const AttachmentChunkBytes int64 = 8 << 20
