package middleware

import (
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"
)

// 租户在维护中（平台给它单独设了维护，或平台整体维护）只能看、不能改：后台管理员、会员门户、开放接口的写请求都拒绝，提示 tenancy.tenant_in_maintenance。
// 这里只判断「这次请求是不是写」，结果放进业务上下文（bizctx.WriteRequest）；拒绝发生在每个请求本来就读租户信息的地方：
// 后台的请求事务在 TenantResolver，会员门户、开放接口和后台不走请求事务的接口在开租户事务的 tenancy.GetTenantScope，
// 见 tenancy.RejectMaintenanceWrite。
//
// 写请求按 HTTP 方法判断：GET、HEAD 是读，其余都是写，下面两张表是例外。表里的键是路由登记的方法和模板。

// restoreAllowedWrites 是不按写对待的非 GET 接口：登录、退出、登录过程中的验证（会员第三方登录、短信验证码、扫码、二次验证、
// 敏感操作前的再验证），第三方平台推来的授权撤销通知（丢掉就撤销不了，且会员的登录方式不随恢复回滚），以及用 POST 提交筛选条件的只读接口。
// 后台的登录、二次验证、企业身份源登录和退出在 /admin/auth 组，不经过租户中间件，本来就不受影响，这里列出是为了说明它们照常。
// 第三方登录、扫码登录在完成时可能顺带注册新会员，注册在建会员的地方另外拦（memberCreatePasswordlessTx）。
var restoreAllowedWrites = map[string]string{
	"POST /api/v1/admin/auth/login":                            "后台登录",
	"POST /api/v1/admin/auth/mfa/verify":                       "后台登录的二次验证",
	"POST /api/v1/admin/auth/identity/authorize":               "企业身份源登录",
	"POST /api/v1/admin/auth/identity/callback":                "企业身份源登录",
	"POST /api/v1/admin/auth/identity/saml/acs":                "企业身份源登录",
	"POST /api/v1/admin/auth/identity/password":                "企业身份源登录",
	"POST /api/v1/admin/auth/logout":                           "后台退出",
	"POST /api/v1/admin/auth/unlock":                           "锁屏后输入密码解锁，只核对密码",
	"POST /api/v1/admin/export-task/preview":                   "校验导出权限并统计可导出条数，只读",
	"POST /api/v1/admin/table-export/file":                     "按列表的筛选条件导出当前页面看到的数据，只读",
	"POST /api/v1/admin/dict-type/export":                      "导出字典，只读",
	"POST /api/v1/admin/notification-center/templates/preview": "预览通知模板，只读",
	"POST /api/v1/admin/role/scope-preview":                    "预览角色的数据范围，只读",
	"POST /api/v1/admin/notice/publish-preview":                "预览发布通知公告的发送量，只读",
	"POST /api/v1/member/login":                                "会员登录",
	"POST /api/v1/member/logout":                               "会员退出",
	"POST /api/v1/member/oauth/start":                          "会员第三方登录",
	"POST /api/v1/member/oauth/complete":                       "会员第三方登录",
	"POST /api/v1/member/oauth/jsapi/code":                     "会员第三方登录",
	"POST /api/v1/member/oauth/callback/apple/{appRef}":        "会员第三方登录",
	"POST /api/v1/member/oauth/events/apple/{appRef}/{scope}":  "第三方平台推来的授权撤销通知",
	"POST /api/v1/member/oauth/events/alipay/{appRef}/{scope}": "第三方平台推来的授权撤销通知",
	"POST /api/v1/member/sms/send":                             "会员短信登录、敏感操作再验证的验证码",
	"POST /api/v1/member/sms/verify":                           "会员短信登录",
	"POST /api/v1/member/mfa/verify":                           "会员登录的二次验证",
	"POST /api/v1/member/qr/start":                             "会员扫码登录",
	"POST /api/v1/member/qr/mobile/start":                      "会员扫码登录",
	"POST /api/v1/member/qr/approve":                           "会员扫码登录",
	"POST /api/v1/member/qr/cancel":                            "会员扫码登录",
	"POST /api/v1/member/qr/complete":                          "会员扫码登录",
	"POST /api/v1/member/security/reauth/password":             "会员敏感操作前的再验证，只核对密码",
}

// restoreWriteGETRoutes 是会改租户数据的 GET 接口，按写对待：查询分片上传进度时会接手中断的合并，合并完成写附件表。
// 其余写数据的 GET 都是登录过程（会员第三方登录的 oauth/entry、oauth/callback、oauth/resume）或请求的附带记录
// （操作日志、开放接口令牌的最近使用时间，维护期间不写，见 systemopenapi），照常。
var restoreWriteGETRoutes = map[string]string{
	"GET /api/v1/admin/attachment/chunk/progress": "接手中断的分片合并，写附件表",
}

// isRestoreWriteRequest 判断这次请求在租户维护中时要不要拒绝；没有匹配到路由的请求不会执行处理器，按读对待。
func isRestoreWriteRequest(r *ghttp.Request) bool {
	method, route, ok := boundRoute(r)
	if !ok {
		return false
	}
	return restoreWriteRoute(method, route)
}

// restoreWriteRoute 按路由登记的方法和模板判断是不是写请求。
func restoreWriteRoute(method, route string) bool {
	key := method + " " + route
	if method == http.MethodGet || method == http.MethodHead {
		_, write := restoreWriteGETRoutes[key]
		return write
	}
	_, allowed := restoreAllowedWrites[key]
	return !allowed
}
