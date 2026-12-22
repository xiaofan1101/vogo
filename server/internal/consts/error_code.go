package consts

// 认证/授权错误 10xxx
const (
	CodeNotLoggedIn  = 10001 // 未登录
	CodeTokenExpired = 10002 // Token 过期
	CodeNoPermission = 10003 // 无权限
	CodeInvalidToken = 10004 // 无效 Token
)

// 参数校验错误 20xxx
const (
	CodeParamMissing    = 20001 // 参数缺失
	CodeParamInvalid    = 20002 // 参数格式错误
	CodeBodyTooLarge    = 20003 // 请求内容超过上限
	CodeTooManyRequests = 20004 // 请求过于频繁（统一限流）
)

// 业务错误 30xxx
const (
	CodeUserExists         = 30001 // 用户已存在
	CodeUserNotFound       = 30002 // 用户不存在
	CodePasswordWrong      = 30003 // 密码错误
	CodeQuotaExceeded      = 30004 // 配额超限
	CodePermissionConflict = 30005 // 权限目录或角色版本冲突
	CodeCaptchaRequired    = 30006 // 需要图形验证码（captcha_required）
	CodeCaptchaInvalid     = 30007 // 图形验证码错误或已失效（captcha_invalid）
	CodeMfaTicketInvalid   = 30008 // 二次验证票据不存在、已过期或已用完，需要重新输入密码登录
	CodeMfaSetupRequired   = 30009 // 租户要求开启二次验证而本地账号还没绑定：只能使用绑定需要的接口，前端转到绑定页
	CodeStepUpRequired     = 30010 // 受保护的账号操作需要操作人复核后重新提交
	CodeStepUpMfaRequired  = 30011 // 操作人未开启二次验证或验证服务不可用
)

// 系统错误 50xxx
const (
	CodeDbError    = 50001 // 数据库异常
	CodeRedisError = 50002 // Redis 异常
)
