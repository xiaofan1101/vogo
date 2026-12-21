package ratelimit

import (
	"net/http"
	"strings"
)

// AdminRoutePrefix 是后台接口的路由前缀；其下未在表中列出的路由按请求方法归入普通读或写。
const AdminRoutePrefix = "/api/v1/admin/"

// routeClasses 是全站唯一的路由限流类别表，键为“方法 + GoFrame 路由模板”（与已绑定路由一致，包含 /api/v1 前缀）。
//   - 后台路由：只需列出高成本（只读或写）、大结果只读、文件上传、长连接、未登录认证入口，以及名称像高成本但实际是普通读写的路由；
//     其余按方法归类。
//     高成本只读额度较高，只能放 GET 和不写数据、不对外发送的只读 POST；归类时对照前端的实际调用频率（自动刷新、翻页、防抖预览）。
//   - 后台以外的 /api 路由：必须逐条列出。未列出的路由在运行时按最严格的匿名入口（portal）计数，不变量测试会报错。
//   - 站点根路径下动态生成的站点文件（见 siteFileRoutes）：同样逐条列出。
//
// internal/middleware/rate_limit_test.go 枚举全部已绑定路由，校验每条都有类别、表中没有失效条目，
// 要求名称含导出、导入、预览、统计、触发、下载、上传等字样的后台路由在这里显式归类，并限制高成本只读类里的 POST 只能是登记过的只读接口；
// 接受文件上传（multipart）的后台路由必须归入上传类或高成本写（导入），大结果只读类只能放 GET。
var routeClasses = map[string]Class{
	// 后台未登录认证入口。
	"POST /api/v1/admin/auth/login":              ClassAdminAuth,
	"POST /api/v1/admin/auth/mfa/verify":         ClassAdminAuth,
	"POST /api/v1/admin/auth/logout":             ClassAdminAuth,
	"GET /api/v1/admin/auth/identity/providers":  ClassAdminAuth,
	"POST /api/v1/admin/auth/identity/authorize": ClassAdminAuth,
	"POST /api/v1/admin/auth/identity/callback":  ClassAdminAuth,
	"POST /api/v1/admin/auth/identity/password":  ClassAdminAuth,
	"POST /api/v1/admin/auth/identity/saml/acs":  ClassAdminAuth,
	// 后台找回密码：未登录入口，账号级和 IP 级的发送、核对次数另由找回密码服务限制。
	"GET /api/v1/admin/auth/forgot-password/options":    ClassAdminAuth,
	"POST /api/v1/admin/auth/forgot-password/send-code": ClassAdminAuth,
	"POST /api/v1/admin/auth/forgot-password/reset":     ClassAdminAuth,

	// 后台长连接：建立连接计一次。
	"GET /api/v1/admin/notice/inbox/stream":               ClassAdminStream,
	"GET /api/v1/admin/job-center/executions/logs/stream": ClassAdminStream,

	// 高成本写：导出（创建任务或同步导出整份数据）、导出与备份下载。
	"POST /api/v1/admin/export-task/preview":       ClassAdminCostlyRead,
	"POST /api/v1/admin/export-task/create":        ClassAdminCostlyWrite,
	"POST /api/v1/admin/export-task/retry":         ClassAdminCostlyWrite,
	"GET /api/v1/admin/export-task/download":       ClassAdminCostlyWrite,
	"GET /api/v1/admin/config-center/items/export": ClassAdminCostlyWrite,
	"POST /api/v1/admin/dict-type/export":          ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/backup/export":    ClassAdminCostlyWrite,
	"GET /api/v1/admin/platform/backup/download":   ClassAdminCostlyWrite,
	"POST /api/v1/admin/data-export/create":        ClassAdminCostlyWrite,
	"GET /api/v1/admin/data-export/download":       ClassAdminCostlyWrite,
	// 列表导出：把当前页或勾选的行生成 CSV、XLSX 文件。
	"POST /api/v1/admin/table-export/file": ClassAdminCostlyWrite,
	// 性能诊断：采集让目标进程做一次剖析，下载输出整份打包文件。
	"POST /api/v1/admin/profiling/collect":               ClassAdminCostlyWrite,
	"GET /api/v1/admin/profiling/download":               ClassAdminCostlyWrite,
	"POST /api/v1/admin/agent-manager/profiling/collect": ClassAdminCostlyWrite,
	"GET /api/v1/admin/agent-manager/profiling/download": ClassAdminCostlyWrite,
	// 高成本写：导入、恢复与清除。
	"POST /api/v1/admin/config-center/items/import":            ClassAdminCostlyWrite,
	"POST /api/v1/admin/dict-type/import":                      ClassAdminCostlyWrite,
	"POST /api/v1/admin/member/import":                         ClassAdminCostlyWrite,
	"POST /api/v1/admin/user/import":                           ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/backup/restore":               ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/backup/member-restore/create": ClassAdminCostlyWrite,
	"POST /api/v1/admin/deleted-data/restore":                  ClassAdminCostlyWrite,
	"POST /api/v1/admin/deleted-data/purge":                    ClassAdminCostlyWrite,
	// 高成本写：重置密码（bcrypt）。
	"POST /api/v1/admin/user/reset-password":   ClassAdminCostlyWrite,
	"POST /api/v1/admin/member/reset-password": ClassAdminCostlyWrite,
	"POST /api/v1/admin/member/reset-mfa":      ClassAdminCostlyWrite,
	// 平台重置租户管理员密码：bcrypt 并撤销该用户全部会话。
	"POST /api/v1/admin/platform/tenant/admin-password/reset": ClassAdminCostlyWrite,
	// 高成本写：重置他人的二次验证，要撤销会话、写审计并发站内信。
	"POST /api/v1/admin/user/mfa/reset": ClassAdminCostlyWrite,
	// 高成本写：批量操作，每个目标都要做权限检查、撤销会话或重算授权。
	"POST /api/v1/admin/user/delete":                  ClassAdminCostlyWrite,
	"POST /api/v1/admin/user/status":                  ClassAdminCostlyWrite,
	"POST /api/v1/admin/user/dept":                    ClassAdminCostlyWrite,
	"POST /api/v1/admin/member/delete":                ClassAdminCostlyWrite,
	"POST /api/v1/admin/member/status":                ClassAdminCostlyWrite,
	"POST /api/v1/admin/member/group/set-members":     ClassAdminCostlyWrite,
	"POST /api/v1/admin/role/members/add":             ClassAdminCostlyWrite,
	"POST /api/v1/admin/role/members/remove":          ClassAdminCostlyWrite,
	"POST /api/v1/admin/config-center/items/sync":     ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/package/sync":        ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/tenant/batch-status": ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/tenant/create":       ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/tenant/update":       ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/tenant/delete":       ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/tenant/archive":      ClassAdminCostlyWrite,
	"POST /api/v1/admin/identity-source/apply":        ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/gen/execute":         ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/gen/sync-columns":    ClassAdminCostlyWrite,
	"POST /api/v1/admin/storage-config/migrate":       ClassAdminCostlyWrite,
	// 高成本写：重试创建失败的租户，和新增租户一样让后台建一个租户。
	"POST /api/v1/admin/platform/tenant/provision/retry": ClassAdminCostlyWrite,
	// 高成本写：身份源预览会登记一次后台同步预演，连接外部目录。
	"POST /api/v1/admin/identity-source/preview": ClassAdminCostlyWrite,
	// 高成本写：任务触发、重试和对外连通测试。
	"POST /api/v1/admin/job-center/jobs/trigger":                 ClassAdminCostlyWrite,
	"POST /api/v1/admin/job-center/executions/retry":             ClassAdminCostlyWrite,
	"POST /api/v1/admin/job-center/alert-events/retry":           ClassAdminCostlyWrite,
	"POST /api/v1/admin/cron/run":                                ClassAdminCostlyWrite,
	"POST /api/v1/admin/cron/log/retry":                          ClassAdminCostlyWrite,
	"POST /api/v1/admin/notification-center/deliveries/retry":    ClassAdminCostlyWrite,
	"POST /api/v1/admin/queue/retry":                             ClassAdminCostlyWrite,
	"POST /api/v1/admin/member/oauth/revoke/retry":               ClassAdminCostlyWrite,
	"POST /api/v1/admin/sms/send":                                ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/commerce/order/close":           ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/commerce/contract/batch-review": ClassAdminCostlyWrite,
	"POST /api/v1/admin/platform/commerce/order/batch-close":     ClassAdminCostlyWrite,
	"POST /api/v1/admin/monitor/alert-rules/test-channel":        ClassAdminCostlyWrite,
	// 测试日志外发目标会连外部的 Kafka、ES、Splunk 或 HTTP 地址。
	"POST /api/v1/admin/log-forward/test":                ClassAdminCostlyWrite,
	"POST /api/v1/admin/storage-config/test":             ClassAdminCostlyWrite,
	"POST /api/v1/admin/server-center/encryption/update": ClassAdminCostlyWrite,
	"POST /api/v1/admin/server-center/encryption/rewrap": ClassAdminCostlyWrite,
	// 同步本地主密钥：核对密码，按每个目标节点做一次 ML-KEM 封装，最多等 10 秒回报。
	"POST /api/v1/admin/server-center/nodes/sync-master-keys": ClassAdminCostlyWrite,
	"POST /api/v1/admin/identity-source/test":                 ClassAdminCostlyWrite,
	// 高成本写：打包下载，读取并压缩整批文件。
	"POST /api/v1/admin/agent-manager/configurations/package": ClassAdminCostlyWrite,
	"GET /api/v1/admin/attachment/download":                   ClassAdminCostlyWrite,
	// 高成本写：配置发布、审批、回滚和停止灰度，每次都在事务里复制整份命名空间快照（最多 8MiB）并解码比对。
	"POST /api/v1/admin/config-center/releases/publish":   ClassAdminCostlyWrite,
	"POST /api/v1/admin/config-center/releases/review":    ClassAdminCostlyWrite,
	"POST /api/v1/admin/config-center/releases/rollback":  ClassAdminCostlyWrite,
	"POST /api/v1/admin/config-center/releases/gray/stop": ClassAdminCostlyWrite,

	// 高成本只读：模板、影响和范围预览（只读 POST 只渲染或计算，不写数据、不对外发送）。
	"POST /api/v1/admin/notification-center/templates/preview": ClassAdminCostlyRead,
	"POST /api/v1/admin/notification-center/channels/simulate": ClassAdminCostlyRead,
	"POST /api/v1/admin/sms/preview":                           ClassAdminCostlyRead,
	"POST /api/v1/admin/job-center/jobs/match-agents":          ClassAdminCostlyRead,
	"POST /api/v1/admin/role/scope-preview":                    ClassAdminCostlyRead,
	"GET /api/v1/admin/reference/options":                      ClassAdminCostlyRead,
	"POST /api/v1/admin/deleted-data/preview":                  ClassAdminCostlyRead,
	// 性能剖析解析：读一份不超过 32 MB 的剖析并汇总，切换剖析类型或取值类型时重新调用。
	"GET /api/v1/admin/profiling/analysis":               ClassAdminCostlyRead,
	"GET /api/v1/admin/agent-manager/profiling/analysis": ClassAdminCostlyRead,
	"GET /api/v1/admin/platform/gen/preview":             ClassAdminCostlyRead,
	"GET /api/v1/admin/platform/package/sync-preview":    ClassAdminCostlyRead,
	// 高成本只读：仪表盘、统计、监控和跨命名空间搜索；服务器监控页每 5 秒自动刷新 monitor/info 和 hosts/trend。
	"GET /api/v1/admin/dashboard/stats":          ClassAdminCostlyRead,
	"GET /api/v1/admin/platform/tenant/stats":    ClassAdminCostlyRead,
	"GET /api/v1/admin/storage-config/usage":     ClassAdminCostlyRead,
	"GET /api/v1/admin/monitor/info":             ClassAdminCostlyRead,
	"GET /api/v1/admin/monitor/overview":         ClassAdminCostlyRead,
	"GET /api/v1/admin/monitor/requests/trend":   ClassAdminCostlyRead,
	"GET /api/v1/admin/monitor/requests/modules": ClassAdminCostlyRead,
	"GET /api/v1/admin/monitor/requests/slow":    ClassAdminCostlyRead,
	"GET /api/v1/admin/monitor/hosts/trend":      ClassAdminCostlyRead,
	"GET /api/v1/admin/job-center/overview":      ClassAdminCostlyRead,
	"GET /api/v1/admin/queue/overview":           ClassAdminCostlyRead,
	// 我的套餐概要要统计本租户用户数和附件存储用量，与平台租户统计同类。
	"GET /api/v1/admin/subscription/overview": ClassAdminCostlyRead,
	"GET /api/v1/admin/flow-center/health":    ClassAdminCostlyRead,
	"GET /api/v1/admin/config-center/search":  ClassAdminCostlyRead,
	// 高成本只读：签名链接，文件管理和发票每次打开文件时签一次。
	"GET /api/v1/admin/attachment/sign-url": ClassAdminCostlyRead,

	// 大结果只读：不分页、一次返回上千行或整棵树。组织单元最多 2 万行；部门列表返回整棵部门树（每个租户最多 2 万个部门）；
	// 角色权限工作台含全部菜单、部门和字段权限目录。
	"GET /api/v1/admin/identity-source/organization-units": ClassAdminBulkRead,
	"GET /api/v1/admin/dept/list":                          ClassAdminBulkRead,
	"GET /api/v1/admin/role/workspace":                     ClassAdminBulkRead,
	// 发布详情一次解码本次与上一版两份完整快照（各最多 8MiB）并计算差异。
	"GET /api/v1/admin/config-center/releases/detail": ClassAdminBulkRead,

	// 整文件上传和合并共享扫描额度。CSV 导入同时扣扫描和高成本写额度。
	"POST /api/v1/admin/attachment/upload":       ClassAdminUpload,
	"POST /api/v1/admin/attachment/chunk/merge":  ClassAdminUpload,
	"POST /api/v1/admin/attachment/chunk/upload": ClassAdminChunk,
	"POST /api/v1/admin/member/avatar/upload":    ClassAdminUpload,
	"POST /api/v1/admin/user/avatar/upload":      ClassAdminUpload,
	"POST /api/v1/admin/gallery/create":          ClassAdminUpload,

	// 名称像高成本、实际只是普通读写的后台路由（显式列出，避免被不变量测试当作漏归类）。
	// 文件管理每次翻页都会同时取存储用量，按普通读计数。
	"GET /api/v1/admin/attachment/usage": ClassAdminRead,
	// 开放接口用量统计：按应用、接口、天汇总好的小表，最多查 400 天，是普通读。
	"GET /api/v1/admin/open-api/usage":     ClassAdminRead,
	"GET /api/v1/admin/export-task/list":   ClassAdminRead,
	"GET /api/v1/admin/export-task/detail": ClassAdminRead,
	// 会员资料恢复任务的列表和详情只读任务表，不读备份文件。
	"GET /api/v1/admin/platform/backup/member-restore/list":            ClassAdminRead,
	"GET /api/v1/admin/platform/backup/restore/list":                   ClassAdminRead,
	"GET /api/v1/admin/platform/backup/member-restore/detail":          ClassAdminRead,
	"GET /api/v1/admin/data-export/list":                               ClassAdminRead,
	"POST /api/v1/admin/export-task/cancel":                            ClassAdminWrite,
	"GET /api/v1/admin/config-center/items/sync-targets":               ClassAdminRead,
	"GET /api/v1/admin/job-center/jobs/preview-cron":                   ClassAdminRead,
	"GET /api/v1/admin/cron/preview":                                   ClassAdminRead,
	"GET /api/v1/admin/member/oauth/health":                            ClassAdminRead,
	"GET /api/v1/admin/agent-manager/configurations/package-readiness": ClassAdminCostlyRead,
	"POST /api/v1/admin/notice/inbox/read-batch":                       ClassAdminWrite,
	"POST /api/v1/admin/notice/inbox/clear":                            ClassAdminWrite,
	"POST /api/v1/admin/platform/commerce/invoice/apply":               ClassAdminWrite,
	// 恢复时自动改名标记为已处理只清掉一个账号上的标记，不读备份。
	"POST /api/v1/admin/user/restore-rename-handled": ClassAdminWrite,

	// 开放接口。
	"GET /api/v1/configs/{appId}/{cluster}/{namespace}":              ClassOpenAPI,
	"GET /api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}": ClassOpenAPI,
	"POST /api/v1/job/trigger":                                       ClassOpenAPI,
	"GET /api/v1/notifications/v2":                                   ClassOpenStream,

	// 服务端签名回调。
	"POST /api/v1/payment/callback":                            ClassCallback,
	"POST /api/v1/payment/alipay/callback":                     ClassCallback,
	"POST /api/v1/payment/wechat-pay/callback":                 ClassCallback,
	"POST /api/v1/member/oauth/events/alipay/{appRef}/{scope}": ClassCallback,
	"POST /api/v1/member/oauth/events/apple/{appRef}/{scope}":  ClassCallback,

	// 健康检查（就绪、存活）。就绪检查在 1 秒内复用结果，不计数也不会放大成对数据库和 Redis 的压力。
	"GET /api/v1/health":      ClassExempt,
	"GET /api/v1/health/live": ClassExempt,

	// 官网与会员门户。
	"GET /api/v1/attachment/download":            ClassPortal,
	"GET /api/v1/captcha":                        ClassPortal,
	"GET /api/v1/tenant/config":                  ClassPortal,
	"GET /api/v1/site/config":                    ClassPortal,
	"GET /api/v1/site/legal":                     ClassPortal,
	"GET /api/v1/site/legal/versions":            ClassPortal,
	"GET /api/v1/cms/home":                       ClassPortal,
	"GET /api/v1/cms/articles":                   ClassPortal,
	"GET /api/v1/cms/article/detail":             ClassPortal,
	"GET /api/v1/docs/tree":                      ClassPortal,
	"GET /api/v1/docs/documents":                 ClassPortal,
	"GET /api/v1/docs/search":                    ClassPortal,
	"GET /api/v1/docs/detail":                    ClassPortal,
	"POST /api/v1/member/register":               ClassPortal,
	"POST /api/v1/member/login":                  ClassPortal,
	"POST /api/v1/member/logout":                 ClassPortal,
	"GET /api/v1/member/profile":                 ClassPortal,
	"POST /api/v1/member/profile/update":         ClassPortal,
	"POST /api/v1/member/password/change":        ClassPortal,
	"POST /api/v1/member/password/set":           ClassPortal,
	"GET /api/v1/member/password/forgot/options": ClassPortal,
	"POST /api/v1/member/password/forgot/send":   ClassPortal,
	"POST /api/v1/member/password/forgot/reset":  ClassPortal,
	"POST /api/v1/member/checkin":                ClassPortal,
	// 开发者中心：接口文档不用登录，其余要会员登录态，按门户类计数。
	"GET /api/v1/developer/docs":                            ClassPortal,
	"GET /api/v1/developer/docs/detail":                     ClassPortal,
	"GET /api/v1/developer/profile":                         ClassPortal,
	"POST /api/v1/developer/profile/save":                   ClassPortal,
	"GET /api/v1/developer/apps":                            ClassPortal,
	"GET /api/v1/developer/apps/detail":                     ClassPortal,
	"POST /api/v1/developer/apps/create":                    ClassPortal,
	"POST /api/v1/developer/apps/update":                    ClassPortal,
	"POST /api/v1/developer/apps/request":                   ClassPortal,
	"POST /api/v1/developer/apps/delete":                    ClassPortal,
	"GET /api/v1/developer/apps/tokens":                     ClassPortal,
	"POST /api/v1/developer/apps/tokens/create":             ClassPortal,
	"POST /api/v1/developer/apps/tokens/rotate":             ClassPortal,
	"POST /api/v1/developer/apps/tokens/delete":             ClassPortal,
	"GET /api/v1/developer/apps/logs":                       ClassPortal,
	"GET /api/v1/developer/apps/usage":                      ClassPortal,
	"GET /api/v1/member/checkin/status":                     ClassPortal,
	"GET /api/v1/member/points/logs":                        ClassPortal,
	"GET /api/v1/member/balance/logs":                       ClassPortal,
	"GET /api/v1/member/notices":                            ClassPortal,
	"POST /api/v1/member/notices/read":                      ClassPortal,
	"GET /api/v1/member/menus":                              ClassPortal,
	"GET /api/v1/member/auth/options":                       ClassPortal,
	"POST /api/v1/member/oauth/start":                       ClassPortal,
	"GET /api/v1/member/oauth/entry":                        ClassPortal,
	"GET /api/v1/member/oauth/resume":                       ClassPortal,
	"POST /api/v1/member/oauth/jsapi/code":                  ClassPortal,
	"POST /api/v1/member/oauth/complete":                    ClassPortal,
	"POST /api/v1/member/oauth/register/confirm":            ClassPortal,
	"GET /api/v1/member/oauth/callback/{provider}/{appRef}": ClassPortal,
	"POST /api/v1/member/oauth/callback/apple/{appRef}":     ClassPortal,
	"GET /api/v1/member/security":                           ClassPortal,
	"GET /api/v1/member/mfa":                                ClassPortal,
	"POST /api/v1/member/mfa/setup":                         ClassPortal,
	"POST /api/v1/member/mfa/enable":                        ClassPortal,
	"POST /api/v1/member/mfa/disable":                       ClassPortal,
	"POST /api/v1/member/mfa/recovery-codes":                ClassPortal,
	"POST /api/v1/member/mfa/verify":                        ClassPortal,
	"POST /api/v1/member/security/reauth/password":          ClassPortal,
	"POST /api/v1/member/identities/bind/confirm":           ClassPortal,
	"POST /api/v1/member/identities/unbind":                 ClassPortal,
	"POST /api/v1/member/sms/send":                          ClassPortal,
	"POST /api/v1/member/sms/verify":                        ClassPortal,
	"POST /api/v1/member/sms/register/confirm":              ClassPortal,
	"POST /api/v1/member/phone/bind":                        ClassPortal,
	"POST /api/v1/member/phone/change":                      ClassPortal,
	"POST /api/v1/member/phone/unbind":                      ClassPortal,
	"POST /api/v1/member/email/code":                        ClassPortal,
	"POST /api/v1/member/email/change":                      ClassPortal,
	"POST /api/v1/member/email/unbind":                      ClassPortal,
	"POST /api/v1/member/account/delete":                    ClassPortal,
	"POST /api/v1/member/qr/start":                          ClassPortal,
	"POST /api/v1/member/qr/mobile/start":                   ClassPortal,
	"GET /api/v1/member/qr/scan":                            ClassPortal,
	"GET /api/v1/member/qr/confirm":                         ClassPortal,
	"POST /api/v1/member/qr/approve":                        ClassPortal,
	"GET /api/v1/member/qr/status":                          ClassPortal,
	"POST /api/v1/member/qr/cancel":                         ClassPortal,
	"POST /api/v1/member/qr/complete":                       ClassPortal,
	"POST /api/v1/member/qr/register/confirm":               ClassPortal,

	// 站点根路径下由 Server 按请求域名动态生成的站点文件：要解析租户，sitemap.xml 还要查询全部公开内容，
	// 与官网接口同样按 portal 计数。GET 和 HEAD 由同一个处理器响应。
	"GET /robots.txt":   ClassPortal,
	"HEAD /robots.txt":  ClassPortal,
	"GET /sitemap.xml":  ClassPortal,
	"HEAD /sitemap.xml": ClassPortal,
}

// siteFileRoutes 是站点根路径下动态生成的站点文件。它们不在 /api 下，全局限流同样按类别表计数；
// internal/router 的契约测试核对这里与实际绑定的站点文件一致。
var siteFileRoutes = map[string]bool{"/robots.txt": true, "/sitemap.xml": true}

// IsSiteFileRoute 判断路由是否是站点根路径下动态生成的站点文件（robots.txt、sitemap.xml）。
func IsSiteFileRoute(route string) bool {
	return siteFileRoutes[route]
}

// routeKey 拼出类别表的键。
func routeKey(method, route string) string {
	return strings.ToUpper(method) + " " + route
}

// Listed 返回路由在类别表中的显式类别。
func Listed(method, route string) (Class, bool) {
	class, ok := routeClasses[routeKey(method, route)]
	return class, ok
}

// ClassFor 返回路由的限流类别：表中列出的按表；未列出的后台路由按方法归入普通读或写；
// 其他未列出的 /api 路由按 portal 计数（最严格的匿名入口阈值之一），并由不变量测试要求补充归类。
// method 必须是匹配到的路由注册的方法，不能用请求方法：GoFrame 按 Access-Control-Request-Method 为 OPTIONS 选路由，
// 用请求方法归类会让同一个处理器落进别的类别。
func ClassFor(method, route string) Class {
	if class, ok := Listed(method, route); ok {
		return class
	}
	if IsAdminRoute(route) {
		if strings.EqualFold(method, http.MethodGet) || strings.EqualFold(method, http.MethodHead) {
			return ClassAdminRead
		}
		return ClassAdminWrite
	}
	return ClassPortal
}

// IsAdminRoute 判断路由是否属于后台接口。
func IsAdminRoute(route string) bool {
	return strings.HasPrefix(route, AdminRoutePrefix)
}

// ListedRoutes 返回类别表的全部键（方法 + 路由模板），供不变量测试核对表中没有失效条目。
func ListedRoutes() []string {
	keys := make([]string, 0, len(routeClasses))
	for key := range routeClasses {
		keys = append(keys, key)
	}
	return keys
}
