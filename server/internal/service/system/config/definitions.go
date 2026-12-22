package config

import (
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"vogo/internal/library/antivirus"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/ipallowlist"
	"vogo/internal/library/observability"
	"vogo/internal/library/outboundhttp"
	"vogo/internal/library/requestorigin"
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
	// KindIPBlocklist 是全局 IP 黑名单：格式与 IP 白名单相同，页面用同一个编辑器的黑名单模式录入。
	KindIPBlocklist Kind = "ip-blocklist"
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
var ConfigGroups = []string{"basic", "brand", "footer", LegalGroup, "auth", "security", "monitor", MailGroup, JobGroup, AgentGroup, OpenAPIGroup, "member", FlowGroup, CommerceGroup, "export", "upload", LockScreenGroup, "audit"}

// Definition 描述系统配置页维护的一项配置。名称、说明、分组标题和选项名称登记在翻译表 config.json（见 NameKey 等），
// 按请求语言返回，测试检查每项配置都有。
type Definition struct {
	Key     string
	Group   string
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

func retention(key, value string) Definition {
	return Definition{Key: key, Group: "audit", Kind: KindNumber, Default: value, Min: 1, Max: maxRetentionDays, Inherit: true, TenantLimit: LimitAtMostPlatform}
}

// RetentionDays 返回清理时实际用的保留天数：没设置（不大于 0）时用 fallbackDays，低于配置下限时按下限算。存着的值不一定
// 经过设置页校验（例如从备份恢复回来的旧配置），不能让它把还在保留期内的日志删掉。
func RetentionDays(key string, stored, fallbackDays int) int {
	days := stored
	if days <= 0 {
		days = fallbackDays
	}
	if def, ok := DefinitionFor(key); ok && int64(days) < def.Min {
		days = int(def.Min)
	}
	return days
}

// logRetention 是日志（consts.LogTables）的保留天数配置：默认值也是下限。日志谁都删不掉，只由系统清理超过保留天数的部分；
// 保留天数可以调长，不能调短到默认值以下，否则调成 1 天就等于删掉了一天以前的日志。
func logRetention(key string, days int) Definition {
	def := retention(key, strconv.Itoa(days))
	def.Min = int64(days)
	return def
}

const (
	// CommerceGroup 是续费收款相关配置的分组。
	CommerceGroup = "commerce"
	// OfflinePaymentInstructionKey 是租户申请续费后看到的线下收款说明（收款账户、转账备注要求、联系人等），只有平台能修改。
	OfflinePaymentInstructionKey = "commerce.offlinePaymentInstruction"
)

const (
	// AdminMfaRequiredKey 表示本租户的所有后台账号必须开启二次验证；每个租户（含平台）各自设置，不继承平台的值。
	AdminMfaRequiredKey = "security.mfa.requireAdmin"
	// MemberMfaRequiredKey 只约束本租户会员，覆盖本地密码、手机号、扫码和第三方登录。
	MemberMfaRequiredKey = "security.mfa.requireMember"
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
	// MemberLoginOriginKey 是会员第三方登录、扫码登录统一使用的登录站点地址（https://域名，不带路径），第三方回调都回到这里；平台专属。
	MemberLoginOriginKey = "member.loginOrigin"
	// IdentityLDAPAllowedAddrsKey 是企业身份源允许连接的 LDAP 服务器，每行一个 host:port；没列在这里的 LDAP 地址一律不连。平台专属。
	IdentityLDAPAllowedAddrsKey = "security.identity.ldapAllowedAddrs"
	// IdentityHTTPAllowedOriginsKey 是企业身份源允许访问的内网 HTTP 地址，每行一个 scheme://host[:port]；公网地址不用列。平台专属。
	IdentityHTTPAllowedOriginsKey = "security.identity.httpAllowedOrigins"
	// IPBlocklistKey 是全局 IP 黑名单：每行一个 IP 或网段，名单里的地址不能访问网站和所有接口；平台专属。
	IPBlocklistKey = "security.access.ipBlocklist"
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
	FlowReturnedDaysKey    = "flow.returnedDays"
	// MemberDeletedRetentionYearsKey 是删除的会员（本人注销或后台删除）保留的年数，满期后由后台任务清除个人数据。
	MemberDeletedRetentionYearsKey = "member.deletedRetentionYears"
	// 任务中心历史数据保留天数，由任务中心的清理任务按租户读取。
	JobLogRetentionDaysKey = "audit.jobLog.retentionDays"
	// OpenAPIGroup 是开放接口分组：开发者门户开关和开发者 Token 的最长有效期。
	OpenAPIGroup = "openApi"
	// OpenAPIDeveloperPortalEnabledKey 是开发者门户开关，默认关闭；关闭时门户不显示开发者中心，开发者端接口一律拒绝。
	OpenAPIDeveloperPortalEnabledKey = "openApi.developerPortal.enabled"
	// OpenAPIDeveloperTokenMaxDaysKey 是开发者签发 Token 的最长有效期（天），默认和上限都是 3650 天（10 年，2026-12-21 定）。
	OpenAPIDeveloperTokenMaxDaysKey = "openApi.developerToken.maxDays"
	// OpenAPICallLogRetentionDaysKey 是开放接口调用日志的保留天数，默认值即下限 30 天。
	OpenAPICallLogRetentionDaysKey = "audit.openApiCallLog.retentionDays"
	// OpenAPIUsageRetentionDaysKey 是开放接口用量统计（每个应用每个接口每天一行）的保留天数，默认 400 天，能看一年以上的同比。
	OpenAPIUsageRetentionDaysKey = "audit.openApiUsage.retentionDays"
	JobExecutionRetentionDaysKey = "audit.jobExecution.retentionDays"
	JobAlertRetentionDaysKey     = "audit.jobAlert.retentionDays"
	// OperationLogModuleKey 是操作日志记录查看操作的模块（多选，选项见 OperationLogModules）。
	OperationLogModuleKey = "sys.log.module"
)

// AdminOriginKey 是本租户打开后台用的地址（https://域名[:端口]，不带路径），发到站外的消息用它拼链接；每个租户各自设置，
// 不继承平台的值：后台按访问的域名识别租户，用平台的地址会进错租户。
const AdminOriginKey = "site.adminOrigin"

var definitions = slices.Concat([]Definition{
	{Key: "site.adminEntryEnabled", Group: "basic", Kind: KindBool, Default: "true"},
	{Key: AdminOriginKey, Group: "basic", Kind: KindString, check: checkAdminOrigin},
	{Key: "tenant.defaultHomePath", Group: "basic", Kind: KindString, Default: "/analytics", Required: true, check: checkHomePath},
	{Key: "system.timezone", Group: "basic", Kind: KindTimezone, Default: "Asia/Shanghai", Required: true, Platform: true, check: checkTimezone},
	{Key: RequestMaxBodyMbKey, Group: "basic", Kind: KindNumber, Default: "8", Min: 1, Max: 100, Platform: true},

	{Key: BrandSystemNameKey, Group: BrandGroup, Kind: KindString, Default: "Vogo SaaS", Required: true, Inherit: true},
	{Key: BrandLogoKey, Group: BrandGroup, Kind: KindImage, Inherit: true},
	{Key: BrandLogoDarkKey, Group: BrandGroup, Kind: KindImage, Inherit: true},
	{Key: BrandFaviconKey, Group: BrandGroup, Kind: KindImage, Inherit: true},
	{Key: BrandPrimaryColorKey, Group: BrandGroup, Kind: KindColor, Inherit: true},
	{Key: BrandDefaultAppearanceKey, Group: BrandGroup, Kind: KindSelect, Default: "auto", Options: []string{"auto", "light", "dark"}, Inherit: true},
	{Key: BrandLoginSloganKey, Group: BrandGroup, Kind: KindString, Inherit: true},
	{Key: BrandLoginImageKey, Group: BrandGroup, Kind: KindImage, Inherit: true},

	{Key: FooterCopyrightOwnerKey, Group: FooterGroup, Kind: KindString, Inherit: true},
	{Key: FooterICPKey, Group: FooterGroup, Kind: KindString},
	{Key: FooterServicePhoneKey, Group: FooterGroup, Kind: KindString, Inherit: true},
	{Key: FooterServiceEmailKey, Group: FooterGroup, Kind: KindString, Inherit: true, check: checkEmail},

	{Key: LegalUserAgreementKey, Group: LegalGroup, Kind: KindMarkdown, Default: defaultUserAgreement, Required: true, Inherit: true},
	{Key: LegalPrivacyPolicyKey, Group: LegalGroup, Kind: KindMarkdown, Default: defaultPrivacyPolicy, Required: true, Inherit: true},
	{Key: LegalDeveloperAgreementKey, Group: LegalGroup, Kind: KindMarkdown, Default: defaultDeveloperAgreement, Required: true, Inherit: true},
	{Key: OpenAPIDeveloperPortalEnabledKey, Group: OpenAPIGroup, Kind: KindBool, Default: "false"},
	{Key: OpenAPIDeveloperTokenMaxDaysKey, Group: OpenAPIGroup, Kind: KindNumber, Default: "3650", Min: 1, Max: 3650},

	{Key: "auth.accessTokenExpireMinutes", Group: "auth", Kind: KindNumber, Default: "120", Min: 5, Max: 1440, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: "auth.singleSessionOnly", Group: "auth", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "auth.rememberAccountEnabled", Group: "auth", Kind: KindBool, Default: "true", Inherit: true},

	{Key: "security.login.maxFailedAttempts", Group: "security", Kind: KindNumber, Default: "5", Min: 0, Max: 100, Inherit: true, TenantLimit: LimitAtMostPlatform, ZeroUnlimited: true},
	{Key: "security.login.lockMinutes", Group: "security", Kind: KindNumber, Default: "30", Min: 1, Max: 1440, Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: AdminLoginCaptchaKey, Group: "security", Kind: KindSelect, Default: LoginCaptchaAfterFailures, Options: []string{LoginCaptchaOff, LoginCaptchaAfterFailures, LoginCaptchaAlways}},
	{Key: AdminMfaRequiredKey, Group: "security", Kind: KindBool, Default: "false"},
	{Key: MemberMfaRequiredKey, Group: "security", Kind: KindBool, Default: "false"},
	{Key: "security.password.forceChangeOnReset", Group: "security", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "security.password.minLength", Group: "security", Kind: KindNumber, Default: "8", Min: 8, Max: 64, Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "security.password.requireUppercase", Group: "security", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "security.password.requireLowercase", Group: "security", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "security.password.requireNumber", Group: "security", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: "security.password.requireSpecial", Group: "security", Kind: KindBool, Default: "false", Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: PasswordHistoryCountKey, Group: "security", Kind: KindNumber, Default: "0", Min: 0, Max: 24, Inherit: true, TenantLimit: LimitAtLeastPlatform},
	{Key: PasswordMaxAgeDaysKey, Group: "security", Kind: KindNumber, Default: "0", Min: 0, Max: 3650, Inherit: true, TenantLimit: LimitAtMostPlatform, ZeroUnlimited: true},
	{Key: AdminIPAllowlistKey, Group: "security", Kind: KindIPAllowlist, Default: "", check: checkIPAllowlist},
	{Key: IPBlocklistKey, Group: "security", Kind: KindIPBlocklist, Default: "", Platform: true, check: checkIPAllowlist},
	{Key: IdentityLDAPAllowedAddrsKey, Group: "security", Kind: KindText, Platform: true, check: checkIdentityLDAPAllowedAddrs},
	{Key: IdentityHTTPAllowedOriginsKey, Group: "security", Kind: KindText, Platform: true, check: checkIdentityHTTPAllowedOrigins},

	{Key: "monitor.slowRequestThresholdMs", Group: "monitor", Kind: KindNumber, Default: "1000", Min: 100, Max: 60000, Inherit: true},
	{Key: "monitor.telemetryRetentionDays", Group: "monitor", Kind: KindNumber, Default: "30", Min: 1, Max: 365, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: MetricsEnabledKey, Group: "monitor", Kind: KindBool, Default: strconv.FormatBool(observability.DefaultSettings().Metrics.Enabled), Platform: true},
	{Key: MetricsAddressKey, Group: "monitor", Kind: KindString, Default: observability.DefaultMetricsAddress, Required: true, Platform: true, check: checkMetricsAddress},
	{Key: MetricsTokenKey, Group: "monitor", Kind: KindSecret, Platform: true, check: checkMetricsToken},
	{Key: TracingEnabledKey, Group: "monitor", Kind: KindBool, Default: strconv.FormatBool(observability.DefaultSettings().Tracing.Enabled), Platform: true},
	{Key: TracingEndpointKey, Group: "monitor", Kind: KindString, Default: observability.DefaultTracingEndpoint, Required: true, Platform: true, check: checkTracingEndpoint},
	{Key: TracingSamplePercentKey, Group: "monitor", Kind: KindNumber, Default: strconv.Itoa(observability.DefaultSamplePercent), Min: 0, Max: 100, Platform: true},
	{Key: TracingServiceNameKey, Group: "monitor", Kind: KindString, Default: observability.DefaultServiceName, Required: true, Platform: true},

	{Key: "member.checkinPoints", Group: "member", Kind: KindNumber, Default: "1", Min: 0, Max: 100000, Inherit: true},
	{Key: MemberAccessTokenExpireMinutesKey, Group: "member", Kind: KindNumber, Default: "120", Min: 5, Max: 1440, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: FlowEnabledKey, Group: FlowGroup, Kind: KindBool, Default: "true"},
	{Key: FlowMaxActiveKey, Group: FlowGroup, Kind: KindNumber, Default: "50", Min: 1, Max: 500},
	{Key: FlowDefaultDueHoursKey, Group: FlowGroup, Kind: KindNumber, Default: "24", Min: 1, Max: 8760},
	{Key: FlowReminderMinutesKey, Group: FlowGroup, Kind: KindNumber, Default: "240", Min: 5, Max: 10080},
	{Key: FlowHistoryDaysKey, Group: FlowGroup, Kind: KindNumber, Default: "180", Min: 180, Max: 3650},
	{Key: FlowTimeoutEnabledKey, Group: FlowGroup, Kind: KindBool, Default: "true"},
	{Key: FlowReturnedDaysKey, Group: FlowGroup, Kind: KindNumber, Default: "30", Min: 0, Max: 365},
	{Key: MemberDeletedRetentionYearsKey, Group: "member", Kind: KindNumber, Default: "10", Min: 1, Max: 30, Platform: true},
	{Key: MemberLoginOriginKey, Group: "member", Kind: KindString, Platform: true, check: checkMemberLoginOrigin},

	{Key: OfflinePaymentInstructionKey, Group: CommerceGroup, Kind: KindText, Platform: true},

	{Key: ExportFormatKey, Group: "export", Kind: KindSelect, Default: ExportFormatCSV, Options: []string{ExportFormatCSV, ExportFormatXLSX}, Inherit: true},
	{Key: "export.retentionDays", Group: "export", Kind: KindNumber, Default: "7", Min: 1, Max: 90, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: TenantBackupStorageKey, Group: "export", Kind: KindStorageConfig, Platform: true},

	{Key: "upload.maxSizeMb", Group: "upload", Kind: KindNumber, Default: "100", Min: 1, Max: 5120, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: "upload.allowedExt", Group: "upload", Kind: KindExtensions, Default: ".jpg,.jpeg,.png,.gif,.webp,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip", Inherit: true, TenantLimit: LimitSubsetOfPlatform},
	{Key: "upload.signUrlExpireSeconds", Group: "upload", Kind: KindNumber, Default: "300", Min: 60, Max: 3600, Inherit: true, TenantLimit: LimitAtMostPlatform},
	{Key: UploadAntivirusEnabledKey, Group: "upload", Kind: KindBool, Default: "false", Platform: true},
	{Key: UploadAntivirusAddressKey, Group: "upload", Kind: KindString, Default: antivirus.DefaultAddress, Required: true, Platform: true, check: checkAntivirusAddress},
	{Key: UploadAntivirusTimeoutSecondsKey, Group: "upload", Kind: KindNumber, Default: strconv.Itoa(antivirus.DefaultTimeoutSeconds), Min: 1, Max: antivirus.MaxTimeoutSeconds, Platform: true},
	{Key: UploadAntivirusMaxSizeMbKey, Group: "upload", Kind: KindNumber, Default: strconv.Itoa(antivirus.DefaultMaxSizeMb), Min: 1, Max: antivirus.MaxSizeMbLimit, Platform: true},

	{Key: LockScreenAutoLockMinutesKey, Group: LockScreenGroup, Kind: KindSelect, Default: "0", Options: []string{"0", "5", "10", "15", "30", "60", "120", "180", "240", "300", "480"}, Inherit: true},
	{Key: LockScreenBackgroundModeKey, Group: LockScreenGroup, Kind: KindSelect, Default: LockScreenModeTheme, Options: []string{LockScreenModeTheme, LockScreenModeColor, LockScreenModeGallery}, Inherit: true},
	{Key: LockScreenBackgroundColorKey, Group: LockScreenGroup, Kind: KindColor, Inherit: true},
	{Key: LockScreenPlayModeKey, Group: LockScreenGroup, Kind: KindSelect, Default: LockScreenPlaySequential, Options: []string{LockScreenPlayFixed, LockScreenPlaySequential, LockScreenPlayRandom}, Inherit: true},
	{Key: LockScreenImageIDKey, Group: LockScreenGroup, Kind: KindGalleryImage, Inherit: true},
	{Key: LockScreenIntervalSecondsKey, Group: LockScreenGroup, Kind: KindSelect, Default: "30", Options: []string{"10", "30", "60", "300"}, Inherit: true},
	{Key: LockScreenAllowUserOverrideKey, Group: LockScreenGroup, Kind: KindBool, Default: "false", Inherit: true},

	{Key: OperationLogModuleKey, Group: "audit", Kind: KindMultiSelect, Options: OperationLogModules, Default: "auth,user,role,menu,dept,post,dict-type,dict-data,config,job-center,agent-manager,attachment,cron,notice,member,cms,monitor,online,login-log,platform,sms,export-task,queue,storage-config,identity-source", Platform: true},
	logRetention("audit.loginLog.retentionDays", 180),
	logRetention("audit.operLog.retentionDays", 180),
	logRetention("audit.cronLog.retentionDays", 180),
	logRetention("audit.memberLoginLog.retentionDays", 180),
	logRetention("audit.smsSendLog.retentionDays", 180),
	logRetention(OpenAPICallLogRetentionDaysKey, 30),
	retention(OpenAPIUsageRetentionDaysKey, "400"),
	logRetention("audit.queue.retentionDays", 30),
	logRetention(JobLogRetentionDaysKey, 30),
	logRetention(JobExecutionRetentionDaysKey, 90),
	logRetention(JobAlertRetentionDaysKey, 90),
}, platformRuntimeDefinitions)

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
			return d.invalid("config.value_must_be_bool")
		}
	case KindNumber:
		number, err := strconv.ParseInt(value, 10, 64)
		if err != nil || number < d.Min || number > d.Max {
			return d.invalid("config.value_out_of_range", i18n.Params{"min": d.Min, "max": d.Max})
		}
	case KindSelect:
		if !slices.Contains(d.Options, value) {
			return d.invalid("config.value_invalid")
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
			return d.invalid("config.value_required")
		}
		if len([]rune(value)) > limit {
			return d.invalid("config.value_too_long", i18n.Params{"max": limit})
		}
	case KindImage:
		// 与设置页输入框一样按字符数限长。
		if len([]rune(value)) > maxConfigImageLength {
			return d.invalid("config.value_too_long", i18n.Params{"max": maxConfigImageLength})
		}
		if value != "" && !isImageAddress(value) {
			return d.invalid("config.value_must_be_image_address")
		}
	case KindColor:
		if value != "" && !colorPattern.MatchString(value) {
			return d.invalid("config.value_must_be_color")
		}
	case KindExtensions:
		if len([]rune(value)) > maxConfigTextLength {
			return d.invalid("config.value_too_long", i18n.Params{"max": maxConfigTextLength})
		}
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part != "" && !extensionPattern.MatchString(normalizeExtension(part)) {
				return d.invalid("config.extension_invalid", i18n.Params{"value": part})
			}
		}
	case KindMultiSelect:
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part != "" && !slices.Contains(d.Options, part) {
				return d.invalid("config.option_invalid", i18n.Params{"value": part})
			}
		}
	case KindIPAllowlist, KindIPBlocklist:
		if len([]rune(value)) > maxConfigIPAllowlistLength {
			return d.invalid("config.value_too_long", i18n.Params{"max": maxConfigIPAllowlistLength})
		}
	case KindStorageConfig:
		if value != "" {
			if id, err := strconv.ParseInt(value, 10, 64); err != nil || id <= 0 {
				return d.invalid("config.storage_config_required")
			}
		}
	case KindSecret:
		// 页面上留空表示不修改，不会提交空值；清除走恢复默认。
		if value == "" {
			return d.invalid("config.secret_empty")
		}
		if len([]rune(value)) > maxConfigStringLength {
			return d.invalid("config.value_too_long", i18n.Params{"max": maxConfigStringLength})
		}
	case KindGalleryImage:
		if value != "" {
			if id, err := strconv.ParseInt(value, 10, 64); err != nil || id <= 0 {
				return d.invalid("config.gallery_image_invalid")
			}
		}
	}
	return nil
}

// checkIPAllowlist 校验 IP 白名单、黑名单的格式，报错是 ipallowlist 按编码创建的提示；与保存人当前 IP 的关系由保存配置时检查。
// checkMemberLoginOrigin 要求会员登录站点是 https://域名[:端口]，不带路径、查询和账号；留空表示还没配置（会员第三方登录不可用）。
func checkMemberLoginOrigin(value string) error {
	if _, err := MemberLoginOriginFromValue(value); err != nil && strings.TrimSpace(value) != "" {
		return err
	}
	return nil
}

// MemberLoginOriginFromValue 校验并规范会员登录站点地址（去掉结尾的 /）；空值或格式不对时返回错误。
func MemberLoginOriginFromValue(value string) (string, error) {
	raw := strings.TrimRight(strings.TrimSpace(value), "/")
	u, err := url.Parse(raw)
	if raw == "" || err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", inputerror.Invalid("config.member_login_origin_invalid")
	}
	return raw, nil
}

func checkAdminOrigin(value string) error {
	_, err := adminOriginFromValue(value)
	return err
}

// adminOriginPattern 只收域名、IP 和端口用得到的字符：地址会拼进站外消息的链接标签，引号、尖括号能改掉标签的内容。
var adminOriginPattern = regexp.MustCompile(`^https?://([a-z0-9.-]+|\[[0-9a-f:.]+\])(:[0-9]{1,5})?$`)

// adminOriginFromValue 校验并规范后台访问地址，留空返回空串。后台登录要求 HTTPS，只有本机地址能用 HTTP。
func adminOriginFromValue(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	origin, ok := requestorigin.NormalizeOrigin(value)
	if !ok || !adminOriginPattern.MatchString(origin) || (!strings.HasPrefix(origin, "https://") && !requestorigin.IsLoopback(origin)) {
		return "", inputerror.Invalid("config.admin_origin_invalid")
	}
	return origin, nil
}

// ConfigLines 把多行配置拆成去掉首尾空白的非空行。
func ConfigLines(value string) []string {
	var lines []string
	for _, line := range strings.Split(value, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func checkIdentityLDAPAllowedAddrs(value string) error {
	for _, address := range ConfigLines(value) {
		host, port, err := net.SplitHostPort(address)
		if number, convErr := strconv.Atoi(port); err != nil || host == "" || convErr != nil || number < 1 || number > 65535 {
			return inputerror.Invalid("config.identity_ldap_addrs_invalid")
		}
	}
	return nil
}

func checkIdentityHTTPAllowedOrigins(value string) error {
	if _, err := outboundhttp.NewPolicy(ConfigLines(value), nil); err != nil {
		return inputerror.Invalid("config.identity_http_origins_invalid")
	}
	return nil
}

func checkIPAllowlist(value string) error {
	_, err := ipallowlist.Parse(value)
	return err
}

func checkTimezone(value string) error {
	if _, err := time.LoadLocation(value); err != nil {
		return inputerror.Invalid("config.timezone_invalid")
	}
	return nil
}

func checkEmail(value string) error {
	if value != "" && !emailPattern.MatchString(value) {
		return inputerror.Invalid("config.service_email_invalid")
	}
	return nil
}

// checkHomePath 要求默认首页是站内路径，规则与品牌图片的站内路径相同。
func checkHomePath(value string) error {
	if !isSitePath(value) {
		return inputerror.Invalid("config.home_path_invalid")
	}
	return nil
}

// NameKey、RemarkKey、GroupKey、OptionKey 是配置项名称、说明、分组标题和选项名称在翻译表里的编码。
func NameKey(key string) string { return "config.items." + key + ".name" }

func RemarkKey(key string) string { return "config.items." + key + ".remark" }

func GroupKey(group string) string { return "config.groups." + group }

// OptionKey 返回下拉、多选配置一个选项的名称编码；操作日志模块用操作日志的模块名。
func OptionKey(key, value string) string {
	if key == OperationLogModuleKey {
		return "operlog.modules." + value
	}
	return "config.options." + key + "." + value
}

// invalid 返回这项配置的取值不合格的报错，提示里带上配置项名称。
func (d Definition) invalid(key string, params ...i18n.Params) error {
	return inputerror.Invalid(key, append([]i18n.Params{{"name": i18n.M(NameKey(d.Key))}}, params...)...)
}
