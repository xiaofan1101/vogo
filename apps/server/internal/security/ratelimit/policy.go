// Package ratelimit 是全站统一的请求限流兜底：按路由类别和调用主体（租户、账号、IP 桶、开放接口凭据）计数，
// 在单个接口自己的并发或配额限制之外，保证任何新接口默认也有上限。
package ratelimit

import (
	"time"

	"vogo/internal/security/clientip"
)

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
	// ClassAdminBulkRead 后台大结果只读：不分页、一次返回上千行或整棵树（组织单元、角色权限工作台、整份文档树）的 GET。
	// 单次响应可达数 MB，前端只在打开页面或抽屉时取一次，额度明显低于高成本只读。
	ClassAdminBulkRead Class = "admin.bulk_read"
	// ClassAdminUpload 后台文件上传（multipart）：批量上传时前端逐个文件请求，额度按一次上传数百个文件留足。
	ClassAdminUpload Class = "admin.upload"
	// ClassAdminCostlyWrite 后台高成本写和整份数据输出：导出（创建任务或同步导出）、导入、恢复/清除、重置密码、批量操作、
	// 任务触发与重试、对外连通测试、打包与文件下载。都是人工逐次触发，额度保持较低。
	ClassAdminCostlyWrite Class = "admin.costly_write"
	// ClassAdminStream 后台长连接（SSE）：只在建立连接时计一次，连接期间的消息不计数，并发由各自的上限控制。
	ClassAdminStream Class = "admin.stream"
	// ClassAdminAuth 后台未登录的认证入口（登录、刷新、退出、企业登录），按 IP 桶计数。
	ClassAdminAuth Class = "admin.auth"
	// ClassOpenAPI 开放接口（Token 或 publicKey），按凭据和 IP 桶计数（publicKey 另按“凭据 + IP 桶”和“凭据 + 网络桶”计数），
	// 并先检查来源 IP 桶和网络桶的鉴权失败次数。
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
	PerUser int // 租户内单个账号
	// PerTenant 整个租户。后台类别填的是默认倍率（DefaultTenantScale）下的额度，实际额度按租户倍率等比缩放，见 TenantLimit。
	PerTenant     int
	PerIP         int // 单个 IP 桶（IPv6 聚合到 /64）
	PerCredential int // 单个开放接口凭据（全部来源合计）
	// PerCredentialIP 单个开放接口凭据在单个 IP 桶内；只用于 publicKey，限制每个来源能占用的凭据总额度。
	PerCredentialIP int
	// PerCredentialNetwork 单个开放接口凭据在单个网络桶（IPv6 聚合到 /48）内；只用于 publicKey，
	// 限制一个 /48 换出的大量 /64 合起来能占用的凭据总额度。IPv4 的网络桶就是 IP 桶，不另外计数。
	PerCredentialNetwork int
}

// 后台按“租户+账号”和“租户”两级计数。账号上限挡住单个会话的脚本刷接口，租户上限保证一个租户的全部账号
// 加起来也占不满整个服务。租户上限 = 账号上限 × 租户倍率：倍率相当于“能同时用满额度的管理员数”，默认按十个左右
// 同时操作的管理员留余量，单个账号用到上限也只占租户的十分之一；几十到上百人同时使用的租户由平台在租户配额里调大倍率。
// 下表的 PerTenant 是默认倍率下的值（账号上限 × DefaultTenantScale，长连接另按每人两个标签页加倍），由 TenantLimit 按倍率缩放。
var adminLimits = map[Class]Limits{
	// 页面切换一次约 3～10 个 GET，导出任务页 3 秒、执行详情 2 秒轮询；每秒 10 个足够连续点击，挡住脚本循环。
	ClassAdminRead: {PerUser: 600, PerTenant: 6000},
	// 人工提交很少超过每秒 1 次，每秒 2 个留出余量；文件上传另归 admin.upload。
	ClassAdminWrite: {PerUser: 120, PerTenant: 1200},
	// 高成本只读按前端真实调用频率定额：服务器监控开着自动刷新时每 5 秒请求 monitor/info 和 hosts/trend（每个标签页每分钟 24 次），
	// 监控概览每次加载 4 个统计请求、请求监控每次 3 个，角色数据权限每次勾选部门防抖后预览一次范围，文件管理每次打开文件签名一次。
	// 一个管理员开两个监控标签页再连续操作其他页面约每分钟 100 次，每秒 4 次留出一倍余量，仍挡住脚本循环。
	ClassAdminCostlyRead: {PerUser: 240, PerTenant: 2400},
	// 大结果只读每次响应可达数 MB（组织单元最多 2 万行、角色权限工作台含全部菜单和部门），前端在打开组织映射页、
	// 角色编辑抽屉（复制角色时 2 次）或保存后各取一次。每秒 1 次足够连续切换和编辑，同时把单个账号循环拉取压到
	// 高成本只读的四分之一；租户额度同样按十个管理员。
	ClassAdminBulkRead: {PerUser: 60, PerTenant: 600},
	// 文件管理一次选中数百个文件时，前端以 4 个并发逐个上传，小文件每个约 100 毫秒，一分钟内可以发出上千次。
	// 每秒 10 个让一次上传几百个文件不被打断，超出时前端按 Retry-After 暂停后继续；租户额度同样按十个管理员。
	ClassAdminUpload: {PerUser: 600, PerTenant: 6000},
	// 高成本写只由人工逐次触发（逐行切换状态、逐个触发任务也很少超过每 2 秒一次），保持较低额度。
	ClassAdminCostlyWrite: {PerUser: 30, PerTenant: 300},
	// EventSource 断线约 3 秒重连一次，每分钟 30 次覆盖持续重连；正常情况下一个页面只建立一次。
	// 管理员常同时开着多个后台标签页、每页一条连接，租户额度按每人两条连接计，是账号上限 × 倍率 × 2。
	ClassAdminStream: {PerUser: 30, PerTenant: 600},
}

// 租户后台额度倍率的取值，平台在租户配额（rate_limit_scale）里设置，保存时按 [MinTenantScale, MaxTenantScale] 校验。
const (
	// DefaultTenantScale 没有配置倍率时按十个左右同时用满额度的管理员计，与倍率可配置之前写死的租户额度一致。
	DefaultTenantScale = 10
	// MinTenantScale 至少 1 倍：租户额度不能小于单个账号的额度，否则一个账号还没用到自己的上限就被整租户拒绝。
	MinTenantScale = 1
	// MaxTenantScale 最多 1000 倍：后台普通读的租户额度到每分钟 60 万次（每秒 1 万次），已经超过单个服务实例的处理能力，
	// 再大就等于不限，失去“一个租户占不满整个服务”的意义。
	MaxTenantScale = 1000
)

// NormalizeTenantScale 把租户倍率归一到可用范围：未配置（0）或非法的负值按 DefaultTenantScale，超过上限按 MaxTenantScale。
// 备份恢复、手工改库等绕过保存校验的值在这里兜底。
func NormalizeTenantScale(scale int64) int {
	switch {
	case scale < MinTenantScale:
		return DefaultTenantScale
	case scale > MaxTenantScale:
		return MaxTenantScale
	default:
		return int(scale)
	}
}

// TenantLimit 返回后台类别在租户倍率 scale 下的租户额度：表里默认倍率下的额度按 scale / DefaultTenantScale 等比缩放，
// 普通类别正好是账号额度 × 倍率。表里的租户额度都是 DefaultTenantScale 的整数倍，缩放没有取整误差。
func TenantLimit(limits Limits, scale int) int {
	return limits.PerTenant / DefaultTenantScale * NormalizeTenantScale(int64(scale))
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
// Token 是秘密凭据，只有持有者能用它计数，维持按凭据计数。
//
// publicKey 任何人都能拿到（租户网页里就有），只按凭据总数计数时，几个 IP 各按单 IP 上限刷同一个 publicKey 就能占满凭据额度，
// 让这个租户的全部公开客户端被 429。公开凭据因此按“凭据 + 来源 IP 桶”计数，每个来源最多占用 publicCredentialPerIP，
// 被拒绝的请求不消耗凭据总额度；凭据总额度放宽到每个来源额度的 publicCredentialSources 倍，只作为单个公开凭据的总负载上限。
// 攻击者要占满一个公开凭据，需要同时控制 publicCredentialSources 个 IP 桶（原来是 5 个）。
// IP 桶按 /64 计，拿到一个 /48 就能换出 65536 个 /64，因此“凭据 + 网络桶（/48）”再计一层：一个 /48 合起来最多占
// clientip.NetworkBucketIPShares 个 IP 桶的份额，要占满一个公开凭据需要 publicCredentialSources / NetworkBucketIPShares
// 向上取整（13）个 /48。IPv4 的网络桶就是 IP 桶本身，行为不变。
// 没有有效凭据的请求会被门禁直接拒绝，只给很小的额度。
const (
	// publicCredentialPerIP 同一出口 IP 桶读取同一份公开配置每秒 10 次，与公开凭据原来的单 IP 额度相同：办公室 NAT、
	// 运营商 CGNAT、集群节点 SNAT 后面的大量客户端共用一个出口，不能比原来更紧。
	publicCredentialPerIP = 600
	// publicCredentialSources 公开凭据总额度能容纳的满额来源数：总额度每分钟 3 万次（每秒 500 次），远高于公开发布的正常读取量。
	publicCredentialSources = 50
	// publicStreamCredentialPerIP 公开长轮询每个来源 IP 桶的连接额度，与长轮询的单 IP 额度一致（每分钟 300 次重连）。
	publicStreamCredentialPerIP = 300
)

var openLimits = map[Class]map[CredentialKind]Limits{
	ClassOpenAPI: {
		CredentialToken: {PerCredential: 3000, PerIP: 3000},
		CredentialPublic: {
			PerCredential: publicCredentialPerIP * publicCredentialSources, PerCredentialIP: publicCredentialPerIP,
			PerCredentialNetwork: publicCredentialPerIP * clientip.NetworkBucketIPShares, PerIP: 600,
		},
		CredentialNone: {PerIP: 60},
	},
	ClassOpenStream: {
		CredentialToken: {PerCredential: 3000, PerIP: 3000},
		// 公开长轮询每个 IP 最多并发 50 条，每分钟约 100 次重连，发布时突发翻倍；同时受长轮询自己的并发上限约束。
		CredentialPublic: {
			PerCredential: publicStreamCredentialPerIP * publicCredentialSources, PerCredentialIP: publicStreamCredentialPerIP,
			PerCredentialNetwork: publicStreamCredentialPerIP * clientip.NetworkBucketIPShares, PerIP: publicStreamCredentialPerIP,
		},
		CredentialNone: {PerIP: 60},
	},
}

// InvalidOpenAPICredentialsPerIP 是单个 IP 桶每分钟允许的开放接口鉴权失败次数（凭据不存在、停用、过期、不匹配或格式不对）。
// 限流按凭据计数之前只能按格式判断凭据，伪造格式合法的 Token 或 publicKey 就能拿到有效凭据的额度，每次换一个随机 Key ID
// 还能分散凭据维度，让门禁持续查库。门禁每次鉴权失败按来源 IP 桶计一次，达到上限后该 IP 桶在窗口结束前的开放接口请求
// 由限流中间件直接返回 429，不再进入门禁查库。正常客户端的凭据错误会持续失败、需要修正配置，每分钟 60 次足够发现问题；
// 代价是同一出口 IP 后凭据失效的客户端过多时，同一出口的有效凭据也会被暂时拒绝，应尽快修正失效的配置。
const InvalidOpenAPICredentialsPerIP = 60

// InvalidOpenAPICredentialsPerNetwork 是单个网络桶（IPv6 /48）每分钟允许的开放接口鉴权失败次数。只按 /64 封禁时，
// 拿到一个 /48 的攻击者被封一个 /64 就换下一个，门禁照样持续查库；同一 /48 合计到 clientip.NetworkBucketIPShares 个 IP 桶的
// 失败额度后，整个 /48 在窗口结束前被拒绝。代价同上：同一站点凭据失效的客户端分布在多个子网时，整个站点会被暂时拒绝。
// IPv4 的网络桶就是 IP 桶本身，不另外计数。
const InvalidOpenAPICredentialsPerNetwork = InvalidOpenAPICredentialsPerIP * clientip.NetworkBucketIPShares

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
