package config

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"vogo/internal/inputerror"
	"vogo/internal/observability"
	"vogo/internal/security/antivirus"
	"vogo/internal/security/ipallowlist"
)

// Kind 是配置值的类型，决定页面控件和保存时的校验。
type Kind string

const (
	KindString Kind = "string"
	KindText   Kind = "textarea"
	KindBool   Kind = "boolean"
	KindNumber Kind = "number"
	KindSelect Kind = "select"
	// KindImage 是图片地址：https 地址或以 / 开头的站内路径，空表示使用内置图片。
	KindImage Kind = "image"
	// KindColor 是 #RRGGBB 颜色，空表示使用默认颜色。
	KindColor Kind = "color"
	// KindGalleryImage 是图库图片 ID，空表示未指定。
	KindGalleryImage Kind = "gallery-image"
	// KindMarkdown 是较长的 Markdown 正文，如用户协议和隐私政策。
	KindMarkdown Kind = "markdown"
	// KindStorageConfig 是平台「存储配置」里的一项（存配置 ID），空表示不用存储配置（例如只存本地目录）。
	KindStorageConfig Kind = "storage-config"
	// KindTimezone 是 IANA 时区名（如 Asia/Shanghai），页面从时区列表里选；保存时按服务器的时区数据校验。
	KindTimezone Kind = "timezone"
	// KindExtensions 是逗号分隔的文件后缀（如 .pdf,.docx），页面按标签录入；空表示不限制。
	KindExtensions Kind = "extensions"
	// KindMultiSelect 是逗号分隔的若干选项，只能从 Options 里选，页面逐项勾选；空表示一项都不选。
	KindMultiSelect Kind = "multi-select"
	// KindIPAllowlist 是后台登录 IP 白名单：每行「IP 或网段 # 备注」，页面逐条录入；格式由 ipallowlist.Parse 校验。
	KindIPAllowlist Kind = "ip-allowlist"
	// KindSecret 是密钥、令牌这类敏感值：加密保存，页面和变更记录只显示是否设置，不显示内容；「清除」（恢复默认）即删除。
	KindSecret Kind = "secret"
)

const (
	maxConfigStringLength = 255
	maxConfigTextLength   = 2000
	// maxConfigIPAllowlistLength 是 IP 白名单的总字符数上限：每条最长约 103 个字符（带内嵌 IPv4 写法的完整 IPv6 网段
	// 49 个、「 # 」、50 字备注、换行），按 128 留出空格余量，乘以最多条数。
	maxConfigIPAllowlistLength = ipallowlist.MaxEntries * 128
	maxRetentionDays           = 3650
	maxConfigImageLength       = 512
	// maxConfigMarkdownLength 按字符计，足够放下一份完整的用户协议或隐私政策。
	maxConfigMarkdownLength = 30000
)

// ConfigGroups 是系统配置页的分组顺序。
var ConfigGroups = []string{"basic", "brand", "footer", LegalGroup, "auth", "security", "monitor", "member", FlowGroup, CommerceGroup, "export", "upload", LockScreenGroup, "audit"}

// Definition 描述系统配置页维护的一项配置。名称由后端定义，不随界面语言写入数据库。
type Definition struct {
	Key     string
	Group   string
	Name    string
	Remark  string
	Kind    Kind
	Default string
	// Min、Max 是数字配置的取值范围。
	Min, Max int64
	// Options 是下拉配置的可选值。
	Options []string
	// Required 表示文本不能为空。
	Required bool
	// Platform 表示整个平台共用一份，只能由平台租户修改。
	Platform bool
	// Inherit 表示租户没有设置时使用平台的值；否则使用默认值。
	Inherit bool
	// TenantLimit 是租户值相对平台值的约束，只用于可继承配置。
	TenantLimit TenantLimit
	// ZeroUnlimited 表示数字 0 代表不限制，比较时视为最大值。
	ZeroUnlimited bool
	// check 是类型之外的额外校验。
	check func(string) error
}

func retention(key, name, remark, value string) Definition {
	return Definition{Key: key, Group: "audit", Name: name, Remark: remark, Kind: KindNumber, Default: value, Min: 1, Max: maxRetentionDays, Inherit: true, TenantLimit: LimitAtMostPlatform}
}

const (
	// CommerceGroup 是续费收款相关配置的分组。
	CommerceGroup = "commerce"
	// OfflinePaymentInstructionKey 是租户申请续费后看到的线下收款说明（收款账户、转账备注要求、联系人等），只有平台能修改。
	OfflinePaymentInstructionKey = "commerce.offlinePaymentInstruction"
)

const (
	// AdminMfaRequiredKey 表示本租户的本地后台账号必须开启二次验证；每个租户（含平台）各自设置，不继承平台的值。
	AdminMfaRequiredKey = "security.mfa.requireAdmin"
	// AdminLoginCaptchaKey 是后台账号密码登录的图形验证码：关闭、失败多次后要求（默认）、每次都要求；与二次验证互不影响。
	// 每个租户（含平台）各自设置，不继承平台的值。
	AdminLoginCaptchaKey = "security.login.captchaMode"
	// LoginCaptchaOff 不要求图形验证码（失败锁定和频率限制照常生效）。
	LoginCaptchaOff = "off"
	// LoginCaptchaAfterFailures 同一 IP 对同一账号或在本租户内失败满 3 次后要求图形验证码。
	LoginCaptchaAfterFailures = "failures"
	// LoginCaptchaAlways 每次登录都要求图形验证码。
	LoginCaptchaAlways = "always"
	// AdminIPAllowlistKey 是后台登录 IP 白名单：每行一个 IP 或网段，只有这些地址能登录和使用后台；每个租户（含平台）各自设置。
	AdminIPAllowlistKey = "security.login.adminIpAllowlist"
	// PasswordHistoryCountKey 是历史密码检查个数：自己设置新密码时不能与最近这么多个用过的密码（含当前密码）相同。
	PasswordHistoryCountKey = "security.password.historyCount"
	// PasswordMaxAgeDaysKey 是后台账号本地密码的有效天数，满期后下次登录要先修改密码；0 表示不过期。
	PasswordMaxAgeDaysKey = "security.password.maxAgeDays"
	// MemberAccessTokenExpireMinutesKey 是官网会员登录令牌和会话的有效分钟数。
	MemberAccessTokenExpireMinutesKey = "member.accessTokenExpireMinutes"
	// FlowGroup 是流程中心运行参数的分组，每个租户各自设置，不继承平台的值。
	FlowGroup = "flow"
	// 流程中心运行参数，由流程引擎在流程事务里按租户读取。
	FlowEnabledKey         = "flow.enabled"
	FlowMaxActiveKey       = "flow.maxActive"
	FlowDefaultDueHoursKey = "flow.defaultDueHours"
	FlowReminderMinutesKey = "flow.reminderMinutes"
	FlowHistoryDaysKey     = "flow.historyDays"
	FlowTimeoutEnabledKey  = "flow.timeoutEnabled"
	// MemberDeletedRetentionYearsKey 是删除的会员（本人注销或后台删除）保留的年数，满期后由后台任务清除个人数据。
	MemberDeletedRetentionYearsKey = "member.deletedRetentionYears"
	// 任务中心历史数据保留天数，由任务中心的清理任务按租户读取。
	JobLogRetentionDaysKey       = "audit.jobLog.retentionDays"
	JobExecutionRetentionDaysKey = "audit.jobExecution.retentionDays"
	JobAlertRetentionDaysKey     = "audit.jobAlert.retentionDays"
)

var definitions = []Definition{
	{Key: "site.adminEntryEnabled", Group: "basic", Name: "显示后台入口", Remark: "官网是否展示后台入口", Kind: KindBool, Default: "true"},
	{Key: "tenant.defaultHomePath", Group: "basic", Name: "默认首页路径", Remark: "后台登录后的默认首页", Kind: KindString, Default: "/analytics", Required: true, check: checkHomePath},
	{Key: TenantMaintenanceEnabledKey, Group: "basic", Name: "维护模式", Remark: "开启后只有本租户进入维护，管理员仍可进入系统参数关闭", Kind: KindBool, Default: "false"},
	{Key: TenantMaintenanceMessageKey, Group: "basic", Name: "维护提示文案", Remark: "本租户维护时对用户展示的提示", Kind: KindText, Default: defaultMaintenanceMessage},
	{Key: PlatformMaintenanceEnabledKey, Group: "basic", Name: "全局维护模式", Remark: "开启后平台租户以外的所有租户都进入维护，只有平台能关闭", Kind: KindBool, Default: "false", Platform: true},
	{Key: PlatformMaintenanceMessageKey, Group: "basic", Name: "全局维护提示文案", Remark: "全局维护时对租户用户展示的提示", Kind: KindText, Default: defaultMaintenanceMessage, Platform: true},
	{Key: "system.timezone", Group: "basic", Name: "系统时区", Remark: "系统默认时区", Kind: KindTimezone, Default: "Asia/Shanghai", Required: true, Platform: true, check: checkTimezone},
	{Key: RequestMaxBodyMbKey, Group: "basic", Name: "接口请求大小上限 MB", Remark: "上传以外的接口单次请求的大小上限；上传接口跟随上传大小上限", Kind: KindNumber, Default: "8", Min: 1, Max: 100, Platform: true},

	{Key: BrandSystemNameKey, Group: BrandGroup, Name: "系统名称", Remark: "登录页和官网显示的名称，未设置时使用平台的名称", Kind: KindString, Default: "Vogo SaaS 平台", Required: true, Inherit: true},
	{Key: BrandLogoKey, Group: BrandGroup, Name: "Logo", Remark: "https 地址或以 / 开头的站内路径，留空使用内置 Logo", Kind: KindImage, Inherit: true},
	{Key: BrandLogoDarkKey, Group: BrandGroup, Name: "暗色 Logo", Remark: "暗色外观下使用，留空使用 Logo", Kind: KindImage, Inherit: true},
	{Key: BrandFaviconKey, Group: BrandGroup, Name: "浏览器标签图标", Remark: "https 地址或以 / 开头的站内路径，留空使用内置图标", Kind: KindImage, Inherit: true},
	{Key: BrandPrimaryColorKey, Group: BrandGroup, Name: "品牌主色", Remark: "后台和官网共用，留空使用默认颜色", Kind: KindColor, Inherit: true},
	{Key: BrandDefaultAppearanceKey, Group: BrandGroup, Name: "默认外观", Remark: "用户自己没有切换过外观时使用", Kind: KindSelect, Default: "auto", Options: []string{"auto", "light", "dark"}, Inherit: true},
	{Key: BrandLoginSloganKey, Group: BrandGroup, Name: "登录页标语", Remark: "留空使用内置标语", Kind: KindString, Inherit: true},
	{Key: BrandLoginImageKey, Group: BrandGroup, Name: "登录页配图", Remark: "显示在登录页标语上方，https 地址或以 / 开头的站内路径，留空使用内置配图", Kind: KindImage, Inherit: true},

	{Key: FooterCopyrightOwnerKey, Group: FooterGroup, Name: "版权所有方", Remark: "登录页和官网页脚的版权行，留空使用系统名称", Kind: KindString, Inherit: true},
	{Key: FooterICPKey, Group: FooterGroup, Name: "备案号", Remark: "绑定了自有域名的租户需填写该域名的备案号；没有绑定自有域名时，未填写则显示平台的备案号", Kind: KindString},
	{Key: FooterServicePhoneKey, Group: FooterGroup, Name: "客服电话", Remark: "显示在官网页脚", Kind: KindString, Inherit: true},
	{Key: FooterServiceEmailKey, Group: FooterGroup, Name: "客服邮箱", Remark: "显示在官网页脚", Kind: KindString, Inherit: true, check: checkEmail},

	{Key: LegalUserAgreementKey, Group: LegalGroup, Name: "用户协议", Remark: "官网注册时会员需要同意的用户协议，显示在 /legal/terms。" + legalRemarkSuffix, Kind: KindMarkdown, Default: defaultUserAgreement, Required: true, Inherit: true},
	{Key: LegalPrivacyPolicyKey, Group: LegalGroup, Name: "隐私政策", Remark: "官网注册时会员需要同意的隐私政策，显示在 /legal/privacy。" + legalRemarkSuffix, Kind: KindMarkdown, Default: defaultPrivacyPolicy, Required: true, Inherit: true},

	{Key: "auth.accessTokenExpireMinutes", Group: "auth", Name: "访问令牌有效分钟数", Remark: "后台访问令牌有效时间", Kind: KindNumber, Default: "120", Min: 5, Max: 1440, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: "auth.singleSessionOnly", Group: "auth", Name: "单账号仅保留一个会话", Remark: "启用后同一账号新登录会挤下旧会话", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "auth.rememberAccountEnabled", Group: "auth", Name: "允许记住账号", Remark: "后台登录页是否允许记住账号，永不保存密码", Kind: KindBool, Default: "true", Inherit: true},

	{Key: "security.login.maxFailedAttempts", Group: "security", Name: "登录失败锁定次数", Remark: "后台账号和会员的密码登录共用：同一 IP 对同一账号在锁定时长内失败达到该次数后，暂停该 IP 登录该账号，0 表示不锁定", Kind: KindNumber, Default: "5", Min: 0, Max: 100, Inherit: true, TenantLimit: LimitAtMostPlatform, ZeroUnlimited: true},
	{Key: "security.login.lockMinutes", Group: "security", Name: "登录失败锁定分钟数", Remark: "统计登录失败次数的时间范围，也是暂停登录的时长", Kind: KindNumber, Default: "30", Min: 1, Max: 1440, Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: AdminLoginCaptchaKey, Group: "security", Name: "后台登录图形验证码", Remark: "后台账号密码登录时的图形验证码：关闭、失败多次后要求（同一 IP 对同一账号或在本租户内失败满 3 次）或每次都要求；与二次验证互不影响，可以都开、只开一个或都不开；关闭后失败锁定和频率限制照常生效；平台和每个租户分别设置", Kind: KindSelect, Default: LoginCaptchaAfterFailures, Options: []string{LoginCaptchaOff, LoginCaptchaAfterFailures, LoginCaptchaAlways}},
	{Key: AdminMfaRequiredKey, Group: "security", Name: "要求后台账号开启二次验证", Remark: "开启后本租户使用本地密码登录的后台账号必须先绑定二次验证（TOTP）才能使用其他功能；企业身份源账号不受影响。平台和每个租户分别设置", Kind: KindBool, Default: "false"},
	{Key: "security.password.forceChangeOnReset", Group: "security", Name: "重置后强制改密", Remark: "管理员重置密码后要求用户首次登录修改密码", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "security.password.minLength", Group: "security", Name: "密码最小长度", Remark: "后台用户和会员密码最少字符数，最低为8", Kind: KindNumber, Default: "8", Min: 8, Max: 64, Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "security.password.requireUppercase", Group: "security", Name: "密码包含大写字母", Remark: "密码必须包含至少一个大写字母", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "security.password.requireLowercase", Group: "security", Name: "密码包含小写字母", Remark: "密码必须包含至少一个小写字母", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "security.password.requireNumber", Group: "security", Name: "密码包含数字", Remark: "密码必须包含至少一个数字", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "security.password.requireSpecial", Group: "security", Name: "密码包含特殊字符", Remark: "密码必须包含至少一个特殊字符", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: PasswordHistoryCountKey, Group: "security", Name: "历史密码检查个数", Remark: "后台用户和会员自己设置新密码（修改密码、首次改密、找回密码）时，不能与最近这么多个用过的密码相同，含当前密码；管理员设置的临时密码不检查；0 表示不检查", Kind: KindNumber, Default: "0", Min: 0, Max: 24, Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: PasswordMaxAgeDaysKey, Group: "security", Name: "密码有效天数", Remark: "后台账号的本地密码设置满这么多天后，下次登录要先修改密码；企业身份源账号和会员不受影响；0 表示不过期", Kind: KindNumber, Default: "0", Min: 0, Max: 3650, Inherit: true, TenantLimit: LimitAtMostPlatform, ZeroUnlimited: true},
	{Key: AdminIPAllowlistKey, Group: "security", Name: "后台登录 IP 白名单", Remark: "只有名单里的 IP 或网段（如 203.0.113.0/24）能登录和使用后台，为空表示不限制；每条可写备注；会员和开放接口不受影响；保存时必须包含你当前的 IP；平台和每个租户分别设置", Kind: KindIPAllowlist, Default: "", check: checkIPAllowlist},

	{Key: "monitor.slowRequestThresholdMs", Group: "monitor", Name: "慢请求阈值毫秒", Remark: "服务监控中判定慢请求的耗时阈值", Kind: KindNumber, Default: "1000", Min: 100, Max: 60000, Inherit: true},
	{Key: "monitor.telemetryRetentionDays", Group: "monitor", Name: "遥测保留天数", Remark: "请求聚合桶和宿主机采样保留天数", Kind: KindNumber, Default: "30", Min: 1, Max: 365, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: MetricsEnabledKey, Group: "monitor", Name: "开启指标端点", Remark: "供 Prometheus 抓取请求数、耗时、Go 运行时和进程指标（路径 /metrics），保存后立即生效", Kind: KindBool, Default: strconv.FormatBool(observability.DefaultSettings().Metrics.Enabled), Platform: true},
	{Key: MetricsAddressKey, Group: "monitor", Name: "指标端点监听地址", Remark: "host:port。只让本机 Prometheus 抓取时用 127.0.0.1；让其他机器抓取时填内网地址，并设置指标访问令牌", Kind: KindString, Default: observability.DefaultMetricsAddress, Required: true, Platform: true, check: checkMetricsAddress},
	{Key: MetricsTokenKey, Group: "monitor", Name: "指标访问令牌", Remark: "抓取时带 Authorization: Bearer <令牌>，至少 32 个字符；监听地址不是本机时必填。加密保存，页面不显示内容；留空表示不修改，点「清除」删除", Kind: KindSecret, Platform: true, check: checkMetricsToken},
	{Key: TracingEnabledKey, Group: "monitor", Name: "开启链路追踪", Remark: "把抽样到的请求链路发给本机的 OpenTelemetry Collector 或 Jaeger，保存后立即生效", Kind: KindBool, Default: strconv.FormatBool(observability.DefaultSettings().Tracing.Enabled), Platform: true},
	{Key: TracingEndpointKey, Group: "monitor", Name: "链路上报地址", Remark: "OTLP/HTTP 地址，http:// 或 https:// 开头", Kind: KindString, Default: observability.DefaultTracingEndpoint, Required: true, Platform: true, check: checkTracingEndpoint},
	{Key: TracingSamplePercentKey, Group: "monitor", Name: "链路采样百分比", Remark: "按请求抽样的比例，100 表示记录全部请求；比例越高越容易查到问题，收集程序的存储和服务开销也越大", Kind: KindNumber, Default: strconv.Itoa(observability.DefaultSamplePercent), Min: 0, Max: 100, Platform: true},
	{Key: TracingServiceNameKey, Group: "monitor", Name: "链路追踪服务名", Remark: "在链路追踪和指标里标识本服务；指标里的服务名在第一次开启指标端点后要重启服务才会更新", Kind: KindString, Default: observability.DefaultServiceName, Required: true, Platform: true},

	{Key: "member.checkinPoints", Group: "member", Name: "每日签到积分", Remark: "会员每日首次签到奖励积分", Kind: KindNumber, Default: "1", Min: 0, Max: 100000, Inherit: true},
	{Key: MemberAccessTokenExpireMinutesKey, Group: "member", Name: "会员登录有效分钟数", Remark: "官网会员登录后的有效时间", Kind: KindNumber, Default: "120", Min: 5, Max: 1440, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: FlowEnabledKey, Group: FlowGroup, Name: "允许发起流程", Remark: "关闭后不能发起新流程，进行中的流程照常处理", Kind: KindBool, Default: "true"},
	{Key: FlowMaxActiveKey, Group: FlowGroup, Name: "每人进行中的流程上限", Remark: "同一个人发起的、还在审批中（含退回、阻塞）的流程数达到上限后不能再发起", Kind: KindNumber, Default: "50", Min: 1, Max: 500},
	{Key: FlowDefaultDueHoursKey, Group: FlowGroup, Name: "默认处理时限小时数", Remark: "节点没有单独设置时限时，待办的处理时限", Kind: KindNumber, Default: "24", Min: 1, Max: 8760},
	{Key: FlowReminderMinutesKey, Group: FlowGroup, Name: "催办间隔分钟数", Remark: "同一个待办两次提醒（手动催办或超时提醒）之间的最短间隔", Kind: KindNumber, Default: "240", Min: 5, Max: 10080},
	{Key: FlowHistoryDaysKey, Group: FlowGroup, Name: "已结束流程保留天数", Remark: "已结束的流程实例、待办和处理记录的保留天数", Kind: KindNumber, Default: "180", Min: 30, Max: 3650},
	{Key: FlowTimeoutEnabledKey, Group: FlowGroup, Name: "超时提醒", Remark: "开启后定时检查超过处理时限的待办并提醒处理人；关闭时不做超时提醒", Kind: KindBool, Default: "true"},
	{Key: MemberDeletedRetentionYearsKey, Group: "member", Name: "删除会员保留年数", Remark: "本人注销或后台删除的会员保留这么多年，期间资料完整，可以恢复（本人注销的用原来的登录方式重新登录即恢复）；满期后清除个人数据：资料匿名化、积分清零、释放登录手机号和第三方账号，不能再恢复", Kind: KindNumber, Default: "10", Min: 1, Max: 30, Platform: true},

	{Key: OfflinePaymentInstructionKey, Group: CommerceGroup, Name: "线下收款说明", Remark: "租户在「我的套餐」申请续费后看到的付款方式，例如收款账户、转账备注要求和联系人；纯文本，留空时提示联系平台", Kind: KindText, Platform: true},

	{Key: "export.retentionDays", Group: "export", Name: "导出保留天数", Remark: "成功导出文件的保留天数", Kind: KindNumber, Default: "7", Min: 1, Max: 90, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: TenantBackupStorageKey, Group: "export", Name: "租户备份和数据导出存放位置", Remark: "默认只存服务器上的租户备份目录；选一个启用的对象存储配置后，新的租户备份和数据导出同时上传到那里。已有文件仍按各自创建时的位置下载和清理；被选中的存储配置不能停用或删除", Kind: KindStorageConfig, Platform: true},

	{Key: "upload.maxSizeMb", Group: "upload", Name: "上传大小上限 MB", Remark: "单文件上传大小上限；S3、OSS 单次上传最大 5 GB", Kind: KindNumber, Default: "100", Min: 1, Max: 5120, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: "upload.allowedExt", Group: "upload", Name: "允许文件后缀", Remark: "只能上传这些后缀的文件，留空表示不限制", Kind: KindExtensions, Default: ".jpg,.jpeg,.png,.gif,.webp,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip", Inherit: true, TenantLimit: LimitSubsetOfPlatform},
	{Key: "upload.signUrlExpireSeconds", Group: "upload", Name: "签名链接有效秒数", Remark: "私有文件临时访问链接有效时间，最长 1 小时", Kind: KindNumber, Default: "300", Min: 60, Max: 3600, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: UploadAntivirusEnabledKey, Group: "upload", Name: "开启上传病毒扫描", Remark: "用户上传的文件写入存储前交给 ClamAV（clamd）扫描，有病毒的拒绝；开启后拿不到扫描结论（clamd 连不上、超时、文件超过扫描上限）时一律拒绝上传。开启或改 clamd 地址时会先测试连接，连不上不能保存", Kind: KindBool, Default: "false", Platform: true},
	{Key: UploadAntivirusAddressKey, Group: "upload", Name: "clamd 地址", Remark: "TCP 写 host:port，unix socket 写 unix:/path/clamd.ctl。clamd 与服务在同一台主机时用 127.0.0.1:3310；Docker 部署按部署文档加 clamav 服务时写 clamav:3310", Kind: KindString, Default: antivirus.DefaultAddress, Required: true, Platform: true, check: checkAntivirusAddress},
	{Key: UploadAntivirusTimeoutSecondsKey, Group: "upload", Name: "病毒扫描超时秒数", Remark: "单次扫描的总时限，包括连接、发送文件和等待结果；超时的上传被拒绝", Kind: KindNumber, Default: strconv.Itoa(antivirus.DefaultTimeoutSeconds), Min: 1, Max: antivirus.MaxTimeoutSeconds, Platform: true},
	{Key: UploadAntivirusMaxSizeMbKey, Group: "upload", Name: "病毒扫描文件上限 MB", Remark: "能扫描的最大文件，必须与服务器上 clamd 的 StreamMaxLength 相同（clamd 默认 100M）；超过的文件直接拒绝上传，所以不要小于上传大小上限", Kind: KindNumber, Default: strconv.Itoa(antivirus.DefaultMaxSizeMb), Min: 1, Max: antivirus.MaxSizeMbLimit, Platform: true},

	{Key: LockScreenAutoLockMinutesKey, Group: LockScreenGroup, Name: "无操作自动锁屏", Remark: "超过这段时间没有操作就自动锁屏；用户可以在个人中心改成更短的时间", Kind: KindSelect, Default: "0", Options: []string{"0", "5", "10", "15", "30", "60", "120", "180", "240", "300", "480"}, Inherit: true},
	{Key: LockScreenBackgroundModeKey, Group: LockScreenGroup, Name: "锁屏背景", Remark: "跟随主题色、使用下方的颜色，或播放图库图片", Kind: KindSelect, Default: LockScreenModeTheme, Options: []string{LockScreenModeTheme, LockScreenModeColor, LockScreenModeGallery}, Inherit: true},
	{Key: LockScreenBackgroundColorKey, Group: LockScreenGroup, Name: "锁屏背景色", Remark: "锁屏背景为颜色时使用，留空跟随主题色", Kind: KindColor, Inherit: true},
	{Key: LockScreenPlayModeKey, Group: LockScreenGroup, Name: "图库播放方式", Remark: "固定一张、按顺序或随机播放图库中启用的图片", Kind: KindSelect, Default: LockScreenPlaySequential, Options: []string{LockScreenPlayFixed, LockScreenPlaySequential, LockScreenPlayRandom}, Inherit: true},
	{Key: LockScreenImageIDKey, Group: LockScreenGroup, Name: "固定显示的图片", Remark: "播放方式为固定一张时使用；图片停用或删除后改为按顺序播放", Kind: KindGalleryImage, Inherit: true},
	{Key: LockScreenIntervalSecondsKey, Group: LockScreenGroup, Name: "图片切换间隔秒数", Remark: "按顺序或随机播放时每张图片停留的时间", Kind: KindSelect, Default: "30", Options: []string{"10", "30", "60", "300"}, Inherit: true},
	{Key: LockScreenAllowUserOverrideKey, Group: LockScreenGroup, Name: "允许用户自行设置背景", Remark: "开启后用户可以在个人中心选择自己的锁屏背景，关闭后统一使用这里的背景", Kind: KindBool, Default: "false", Inherit: true},

	{Key: "sys.log.module", Group: "audit", Name: "操作日志模块", Remark: "勾选的模块连查看操作也记操作日志；所有模块的新增、修改、删除和文件下载，以及已删除数据、通知中心的全部操作始终记录", Kind: KindMultiSelect, Options: OperationLogModules, Default: "auth,user,role,menu,dept,post,dict-type,dict-data,config,config-center,job-center,agent-manager,attachment,cron,notice,member,cms,monitor,sms,export-task,queue,storage-config,identity-source", Platform: true},
	retention("audit.loginLog.retentionDays", "登录日志保留天数", "登录日志清理任务参考值", "180"),
	retention("audit.operLog.retentionDays", "操作日志保留天数", "操作日志清理任务参考值", "180"),
	retention("audit.cronLog.retentionDays", "任务日志保留天数", "定时任务日志清理任务参考值", "180"),
	retention("audit.memberLoginLog.retentionDays", "会员登录日志保留天数", "会员登录日志清理任务参考值", "180"),
	retention("audit.smsSendLog.retentionDays", "短信发送日志保留天数", "仅清理已结束的短信发送记录", "180"),
	retention("audit.queue.retentionDays", "终态队列保留天数", "清理已完成或已取消的附件与告警投递队列，以及已结束且文件已清理的导出任务记录", "30"),
	retention("audit.configInstance.retentionDays", "离线配置实例保留天数", "清理超过保留期未上报心跳的配置客户端实例", "7"),
	retention(JobLogRetentionDaysKey, "任务日志保留天数", "任务中心执行日志的保留天数", "30"),
	retention(JobExecutionRetentionDaysKey, "任务执行记录保留天数", "已结束的任务执行记录及分片、尝试记录的保留天数", "90"),
	retention(JobAlertRetentionDaysKey, "任务告警保留天数", "已结束的任务告警事件保留天数", "90"),
}

var definitionByKey = func() map[string]Definition {
	byKey := make(map[string]Definition, len(definitions))
	for _, def := range definitions {
		byKey[def.Key] = def
	}
	return byKey
}()

// Definitions 按页面顺序返回全部配置定义。
func Definitions() []Definition {
	return slices.Clone(definitions)
}

func DefinitionFor(key string) (Definition, bool) {
	def, ok := definitionByKey[key]
	return def, ok
}

// Validate 按定义校验配置值，错误信息带上配置名称。
func (d Definition) Validate(value string) error {
	if err := d.validateKind(value); err != nil {
		return err
	}
	if d.check != nil {
		return d.check(value)
	}
	return nil
}

func (d Definition) validateKind(value string) error {
	switch d.Kind {
	case KindBool:
		if value != "true" && value != "false" {
			return inputerror.Invalid(d.Name + "只能是开启或关闭")
		}
	case KindNumber:
		number, err := strconv.ParseInt(value, 10, 64)
		if err != nil || number < d.Min || number > d.Max {
			return inputerror.Invalid(d.Name + "必须是 " + strconv.FormatInt(d.Min, 10) + " 到 " + strconv.FormatInt(d.Max, 10) + " 之间的整数")
		}
	case KindSelect:
		if !slices.Contains(d.Options, value) {
			return inputerror.Invalid(d.Name + "的取值无效")
		}
	case KindString, KindText, KindMarkdown, KindTimezone:
		limit := maxConfigStringLength
		switch d.Kind {
		case KindText:
			limit = maxConfigTextLength
		case KindMarkdown:
			limit = maxConfigMarkdownLength
		}
		if d.Required && strings.TrimSpace(value) == "" {
			return inputerror.Invalid(d.Name + "不能为空")
		}
		if len([]rune(value)) > limit {
			return inputerror.Invalid(d.Name + "不能超过 " + strconv.Itoa(limit) + " 个字符")
		}
	case KindImage:
		// 与设置页输入框一样按字符数限长。
		if len([]rune(value)) > maxConfigImageLength {
			return inputerror.Invalid(d.Name + "不能超过 " + strconv.Itoa(maxConfigImageLength) + " 个字符")
		}
		if value != "" && !isImageAddress(value) {
			return inputerror.Invalid(d.Name + "只能是 https 地址或以 / 开头的站内路径")
		}
	case KindColor:
		if value != "" && !colorPattern.MatchString(value) {
			return inputerror.Invalid(d.Name + "必须是 #RRGGBB 格式的颜色")
		}
	case KindExtensions:
		if len([]rune(value)) > maxConfigTextLength {
			return inputerror.Invalid(d.Name + "不能超过 " + strconv.Itoa(maxConfigTextLength) + " 个字符")
		}
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part != "" && !extensionPattern.MatchString(normalizeExtension(part)) {
				return inputerror.Invalid(d.Name + "里的「" + part + "」不是有效的后缀：只能是 1 到 16 个字母或数字，如 .pdf")
			}
		}
	case KindMultiSelect:
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part != "" && !slices.Contains(d.Options, part) {
				return inputerror.Invalid(d.Name + "的取值无效：" + part)
			}
		}
	case KindIPAllowlist:
		if len([]rune(value)) > maxConfigIPAllowlistLength {
			return inputerror.Invalid(d.Name + "不能超过 " + strconv.Itoa(maxConfigIPAllowlistLength) + " 个字符")
		}
	case KindStorageConfig:
		if value != "" {
			if id, err := strconv.ParseInt(value, 10, 64); err != nil || id <= 0 {
				return inputerror.Invalid(d.Name + "必须选择一个存储配置")
			}
		}
	case KindSecret:
		// 页面上留空表示不修改，不会提交空值；清除走恢复默认。
		if value == "" {
			return inputerror.Invalid(d.Name + "不能保存为空；要删除请点「清除」")
		}
		if len([]rune(value)) > maxConfigStringLength {
			return inputerror.Invalid(d.Name + "不能超过 " + strconv.Itoa(maxConfigStringLength) + " 个字符")
		}
	case KindGalleryImage:
		if value != "" {
			if id, err := strconv.ParseInt(value, 10, 64); err != nil || id <= 0 {
				return inputerror.Invalid(d.Name + "无效，请重新选择图片")
			}
		}
	}
	return nil
}

// checkIPAllowlist 校验后台登录 IP 白名单的格式；是否包含保存人当前的 IP 由保存配置时检查。
func checkIPAllowlist(value string) error {
	if _, err := ipallowlist.Parse(value); err != nil {
		return inputerror.Invalid(err.Error())
	}
	return nil
}

func checkTimezone(value string) error {
	if _, err := time.LoadLocation(value); err != nil {
		return inputerror.Invalid("系统时区无效")
	}
	return nil
}

func checkEmail(value string) error {
	if value != "" && !emailPattern.MatchString(value) {
		return inputerror.Invalid("客服邮箱格式不正确")
	}
	return nil
}

// checkHomePath 要求默认首页是站内路径，规则与品牌图片的站内路径相同。
func checkHomePath(value string) error {
	if !isSitePath(value) {
		return inputerror.Invalid("默认首页路径必须是以 / 开头的站内路径，不能以 // 开头，不能含反斜杠或空白")
	}
	return nil
}
