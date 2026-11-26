// Package ratelimit 是全站统一的请求限流兜底：按路由类别和调用主体（租户、账号、IP 桶、开放接口凭据）计数，
// 在单个接口自己的并发或配额限制之外，保证任何新接口默认也有上限。
package ratelimit

import "time"

// Window 是所有计数的固定窗口长度，阈值都按“每分钟”给出。
const Window = time.Minute

// Class 是路由的限流类别，类别表见 routes.go。
type Class string

const (
	// ClassAdminRead 后台普通读（GET 默认）。
	ClassAdminRead Class = "admin.read"
	// ClassAdminWrite 后台写（非 GET 默认）。
	ClassAdminWrite Class = "admin.write"
	// ClassAdminCostlyRead 后台高成本只读：统计、监控、存储用量、预览、搜索、签名链接等 GET 或只读 POST。
	// 单次查询代价较高但结果有界，页面加载、自动刷新和防抖预览会反复调用，额度按前端真实调用频率留足余量。
	ClassAdminCostlyRead Class = "admin.costly_read"
	// ClassAdminCostlyWrite 后台高成本写和整份数据输出：导出（创建任务或同步导出）、导入、恢复/清除、重置密码、批量操作、
	// 任务触发与重试、对外连通测试、打包与文件下载。都是人工逐次触发，额度保持较低。
	ClassAdminCostlyWrite Class = "admin.costly_write"
	// ClassAdminStream 后台长连接（SSE）：只在建立连接时计一次，连接期间的消息不计数，并发由各自的上限控制。
	ClassAdminStream Class = "admin.stream"
	// ClassAdminAuth 后台未登录的认证入口（登录、刷新、退出、企业登录），按 IP 桶计数。
	ClassAdminAuth Class = "admin.auth"
	// ClassOpenAPI 开放接口（Token 或 publicKey），按凭据和 IP 桶计数，并先检查来源 IP 桶的鉴权失败次数。
	ClassOpenAPI Class = "open.api"
	// ClassOpenStream 开放接口的配置长轮询：每次建立长轮询计一次，等待期间不计数，并发由长轮询自己的上限控制。
	ClassOpenStream Class = "open.stream"
	// ClassPortal 官网和会员门户等第一方公开接口，按 IP 桶计数；登录、短信等另有各自更严格的限流。
	ClassPortal Class = "portal"
	// ClassCallback 支付渠道、第三方平台的服务端签名回调，按来源 IP 桶计数，阈值较高。
	ClassCallback Class = "callback"
	// ClassExempt 不计数：只用于负载均衡健康检查。
	ClassExempt Class = "exempt"
)

// CredentialKind 是开放接口调用携带的凭据类型。
type CredentialKind string

const (
	CredentialToken  CredentialKind = "token"
	CredentialPublic CredentialKind = "public"
	// CredentialNone 没有凭据或凭据格式不对，开放接口门禁会直接拒绝，只按 IP 桶计数。
	CredentialNone CredentialKind = "none"
)

// Limits 是一个类别在每个窗口内的上限，0 表示不按该维度计数。
type Limits struct {
	PerUser       int // 租户内单个账号
	PerTenant     int // 整个租户
	PerIP         int // 单个 IP 桶（IPv6 聚合到 /64）
	PerCredential int // 单个开放接口凭据
}

// 后台按“租户+账号”和“租户”两级计数。账号上限挡住单个会话的脚本刷接口，租户上限保证一个租户的全部账号
// 加起来也占不满整个服务；租户上限按十个左右同时操作的管理员留余量，单个账号用到上限也只占租户的十分之一。
var adminLimits = map[Class]Limits{
	// 页面切换一次约 3～10 个 GET，导出任务页 3 秒、执行详情 2 秒轮询；每秒 10 个足够连续点击，挡住脚本循环。
	ClassAdminRead: {PerUser: 600, PerTenant: 6000},
	// 人工提交很少超过每秒 1 次，批量上传图片会连续提交；每秒 2 个留出余量。
	ClassAdminWrite: {PerUser: 120, PerTenant: 1200},
	// 高成本只读按前端真实调用频率定额：服务器监控开着自动刷新时每 5 秒请求 monitor/info 和 hosts/trend（每个标签页每分钟 24 次），
	// 监控概览每次加载 4 个统计请求、请求监控每次 3 个，角色数据权限每次勾选部门防抖后预览一次范围，文件管理每次打开文件签名一次。
	// 一个管理员开两个监控标签页再连续操作其他页面约每分钟 100 次，每秒 4 次留出一倍余量，仍挡住脚本循环。
	ClassAdminCostlyRead: {PerUser: 240, PerTenant: 2400},
	// 高成本写只由人工逐次触发（逐行切换状态、逐个触发任务也很少超过每 2 秒一次），保持较低额度。
	ClassAdminCostlyWrite: {PerUser: 30, PerTenant: 300},
	// EventSource 断线约 3 秒重连一次，每分钟 30 次覆盖持续重连；正常情况下一个页面只建立一次。
	ClassAdminStream: {PerUser: 30, PerTenant: 600},
}

// 匿名入口只能按来源 IP 桶计数。
var anonymousLimits = map[Class]Limits{
	// 登录、刷新、企业登录：登录本身另有按 IP 和账号的失败限流（每分钟 10～30 次），这里只是总上限。
	// 早高峰同一出口 IP 后的员工集中登录，每人至少打开登录页取一次登录方式、提交一次登录；每分钟 300 次容纳 150 人同时登录，
	// 已登录的人每 15 分钟刷新一次令牌，分摊到每分钟很少。
	ClassAdminAuth: {PerIP: 300},
	// 官网浏览和会员接口：普通访问者远低于每秒 20 次，公司出口 IP 后的多人共用也有余量。
	ClassPortal: {PerIP: 1200},
	// 支付和第三方回调来自渠道的少量出口 IP，按业务量同比增长，只挡住明显的洪泛。
	ClassCallback: {PerIP: 3000},
}

// 开放接口按凭据和 IP 桶计数。Apollo 客户端每个实例保持一条约 30 秒的长轮询，配置变化时立即重新拉取；
// 一个 Token 由同一服务的全部实例共用，长轮询并发上限是每凭据 500 条（每分钟约 1000 次重连），按 3 倍留出发布时的突发。
// publicKey 任何人都能拿到，单个 IP 的上限明显更低；没有有效凭据的请求会被门禁直接拒绝，只给很小的额度。
var openLimits = map[Class]map[CredentialKind]Limits{
	ClassOpenAPI: {
		CredentialToken:  {PerCredential: 3000, PerIP: 3000},
		CredentialPublic: {PerCredential: 3000, PerIP: 600},
		CredentialNone:   {PerIP: 60},
	},
	ClassOpenStream: {
		CredentialToken: {PerCredential: 3000, PerIP: 3000},
		// 公开长轮询每个 IP 最多并发 50 条，每分钟约 100 次重连，发布时突发翻倍。
		CredentialPublic: {PerCredential: 3000, PerIP: 300},
		CredentialNone:   {PerIP: 60},
	},
}

// InvalidOpenAPICredentialsPerIP 是单个 IP 桶每分钟允许的开放接口鉴权失败次数（凭据不存在、停用、过期、不匹配或格式不对）。
// 限流按凭据计数之前只能按格式判断凭据，伪造格式合法的 Token 或 publicKey 就能拿到有效凭据的额度，每次换一个随机 Key ID
// 还能分散凭据维度，让门禁持续查库。门禁每次鉴权失败按来源 IP 桶计一次，达到上限后该 IP 桶在窗口结束前的开放接口请求
// 由限流中间件直接返回 429，不再进入门禁查库。正常客户端的凭据错误会持续失败、需要修正配置，每分钟 60 次足够发现问题；
// 代价是同一出口 IP 后凭据失效的客户端过多时，同一出口的有效凭据也会被暂时拒绝，应尽快修正失效的配置。
const InvalidOpenAPICredentialsPerIP = 60

// LimitsFor 返回类别在给定凭据类型下的上限；ok 为 false 表示该类别不计数。
func LimitsFor(class Class, kind CredentialKind) (Limits, bool) {
	if limits, ok := adminLimits[class]; ok {
		return limits, true
	}
	if limits, ok := anonymousLimits[class]; ok {
		return limits, true
	}
	if byKind, ok := openLimits[class]; ok {
		if limits, ok := byKind[kind]; ok {
			return limits, true
		}
		return byKind[CredentialNone], true
	}
	return Limits{}, false
}
