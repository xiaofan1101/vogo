package config

import (
	"context"
	"maps"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/consts"
	"vogo/internal/library/clientip"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/ipallowlist"
	"vogo/internal/library/outboundhttp"
	"vogo/internal/library/requestorigin"
	"vogo/internal/model"
)

// 平台运行参数：已删除数据打开方式、任务中心、Agent中心、邮件发送，以及跨域、可信代理、入口页 CSP、外连 HTTP 这些部署级安全设置
// （「系统配置」里只有平台能改的几组）。原来写在配置文件里，现在放后台，不填用定义里的默认值。
//
// 各模块通过 PlatformRuntimeInt 等读进程内快照，或用 OnPlatformRuntimeChange 在值变化时重新应用。快照在启动时
// （ApplyRuntime）、每分钟定时刷新时和本机保存这些配置后重新读取：本机保存立即生效，其他服务器最迟一分钟后生效。
// 读不到数据库时沿用上一次的值，从未读到时用默认值，数据库出问题时程序照常按默认值运行。
const (
	DeletedDataViewModeKey = "system.deletedDataViewMode"

	JobGroup   = "job"
	AgentGroup = "agent"
	MailGroup  = "mail"
	// ConfigCenterGroup 是配置中心（Apollo 等客户端拉取配置）的运行参数分组。
	ConfigCenterGroup = "configCenter"

	JobSchedulerIntervalMsKey       = "jobCenter.schedulerIntervalMs"
	JobMisfireGraceMsKey            = "jobCenter.misfireGraceMs"
	JobSchedulerBatchSizeKey        = "jobCenter.schedulerBatchSize"
	JobLeaseSecondsKey              = "jobCenter.leaseSeconds"
	JobHeartbeatTimeoutSecondsKey   = "jobCenter.heartbeatTimeoutSeconds"
	JobLongPollTimeoutSecondsKey    = "jobCenter.longPollTimeoutSeconds"
	JobMisfireCatchUpLimitKey       = "jobCenter.misfireCatchUpLimit"
	JobLogChunkMaxBytesKey          = "jobCenter.logChunkMaxBytes"
	JobTerminalLogGraceSecondsKey   = "jobCenter.terminalLogGraceSeconds"
	JobCleanupIntervalMinutesKey    = "jobCenter.cleanup.intervalMinutes"
	JobCleanupBatchSizeKey          = "jobCenter.cleanup.batchSize"
	JobAlertBatchSizeKey            = "jobCenter.alert.batchSize"
	JobAlertMaxAttemptsKey          = "jobCenter.alert.maxAttempts"
	JobAlertBaseRetrySecondsKey     = "jobCenter.alert.baseRetrySeconds"
	JobAlertMaxRetrySecondsKey      = "jobCenter.alert.maxRetrySeconds"
	JobAlertTimeoutSecondsKey       = "jobCenter.alert.timeoutSeconds"
	JobAlertResponseMaxBytesKey     = "jobCenter.alert.responseMaxBytes"
	JobAlertMaxRedirectsKey         = "jobCenter.alert.maxRedirects"
	ConfigLongPollTimeoutSecondsKey = "configCenter.longPollTimeoutSeconds"

	AgentReadTimeoutSecondsKey      = "agentManager.readTimeoutSeconds"
	AgentWriteTimeoutSecondsKey     = "agentManager.writeTimeoutSeconds"
	AgentPingIntervalSecondsKey     = "agentManager.pingIntervalSeconds"
	AgentShutdownTimeoutSecondsKey  = "agentManager.shutdownTimeoutSeconds"
	AgentConnectionRatePerMinuteKey = "agentManager.connection.rateLimitPerMinute"
	AgentMaxConnectionsKey          = "agentManager.connection.maxConnections"
	AgentEnrollmentRatePerMinuteKey = "agentManager.enrollment.rateLimitPerMinute"
	AgentPendingLimitPerTenantKey   = "agentManager.enrollment.pendingLimitPerTenant"

	MailSMTPHostKey       = "mail.smtp.host"
	MailSMTPPortKey       = "mail.smtp.port"
	MailSMTPUsernameKey   = "mail.smtp.username"
	MailSMTPPasswordKey   = "mail.smtp.password"
	MailSMTPFromKey       = "mail.smtp.from"
	MailSMTPTLSModeKey    = "mail.smtp.tlsMode"
	MailSMTPServerNameKey = "mail.smtp.serverName"
	// MailSMTPTLSStartTLS 先明文连接再升级到 TLS（常用 587 端口）；MailSMTPTLSImplicit 一连上就是 TLS（常用 465 端口）。
	MailSMTPTLSStartTLS = "starttls"
	MailSMTPTLSImplicit = "tls"

	CORSAllowedOriginsKey     = "security.cors.allowedOrigins"
	TrustedProxyCIDRsKey      = "security.network.trustedProxyCidrs"
	ContentSecurityPolicyKey  = "security.headers.contentSecurityPolicy"
	OutboundPrivateOriginsKey = "security.outboundHttp.allowedPrivateOrigins"
	OutboundPrivateCIDRsKey   = "security.outboundHttp.allowedPrivateCidrs"
	OutboundTimeoutSecondsKey = "security.outboundHttp.timeoutSeconds"
)

func platformNumber(key, group string, value, minimum, maximum int64) Definition {
	return Definition{Key: key, Group: group, Kind: KindNumber, Default: strconv.FormatInt(value, 10), Min: minimum, Max: maximum, Platform: true}
}

// platformRuntimeDefinitions 是平台运行参数的定义，取值范围沿用原来配置文件的校验。
var platformRuntimeDefinitions = []Definition{
	{Key: DeletedDataViewModeKey, Group: "basic", Kind: KindSelect, Default: "right", Options: []string{"inline", "right", "bottom"}, Platform: true},
	platformNumber(JobSchedulerIntervalMsKey, JobGroup, 1000, 100, 60000),
	platformNumber(JobMisfireGraceMsKey, JobGroup, 2000, 100, 300000),
	platformNumber(JobSchedulerBatchSizeKey, JobGroup, 50, 1, 1000),
	platformNumber(JobLeaseSecondsKey, JobGroup, 60, 5, 3600),
	platformNumber(JobHeartbeatTimeoutSecondsKey, JobGroup, 45, 5, 3600),
	platformNumber(JobLongPollTimeoutSecondsKey, JobGroup, 25, 0, 60),
	platformNumber(JobMisfireCatchUpLimitKey, JobGroup, 20, 1, 1000),
	platformNumber(JobLogChunkMaxBytesKey, JobGroup, 65536, 1024, 1048576),
	platformNumber(JobTerminalLogGraceSecondsKey, JobGroup, 300, 0, 3600),
	platformNumber(JobCleanupIntervalMinutesKey, JobGroup, 10, 1, 1440),
	platformNumber(JobCleanupBatchSizeKey, JobGroup, 1000, 1, 5000),
	platformNumber(JobAlertBatchSizeKey, JobGroup, 20, 1, 500),
	platformNumber(JobAlertMaxAttemptsKey, JobGroup, 5, 1, 20),
	platformNumber(JobAlertBaseRetrySecondsKey, JobGroup, 10, 1, 3600),
	platformNumber(JobAlertMaxRetrySecondsKey, JobGroup, 900, 1, 86400),
	platformNumber(JobAlertTimeoutSecondsKey, JobGroup, 10, 1, 60),
	platformNumber(JobAlertResponseMaxBytesKey, JobGroup, 65536, 1024, 1048576),
	platformNumber(JobAlertMaxRedirectsKey, JobGroup, 3, 1, 10),

	platformNumber(ConfigLongPollTimeoutSecondsKey, ConfigCenterGroup, 30, 1, 60),
	platformNumber(AgentReadTimeoutSecondsKey, AgentGroup, 75, 10, 600),
	platformNumber(AgentWriteTimeoutSecondsKey, AgentGroup, 10, 1, 120),
	platformNumber(AgentPingIntervalSecondsKey, AgentGroup, 25, 5, 300),
	platformNumber(AgentShutdownTimeoutSecondsKey, AgentGroup, 10, 1, 300),
	platformNumber(AgentConnectionRatePerMinuteKey, AgentGroup, 600, 1, 1000000),
	platformNumber(AgentMaxConnectionsKey, AgentGroup, 10000, 1, 1000000),
	platformNumber(AgentEnrollmentRatePerMinuteKey, AgentGroup, 60, 1, 100000),
	platformNumber(AgentPendingLimitPerTenantKey, AgentGroup, 100, 1, 1000000),

	{Key: MailSMTPHostKey, Group: MailGroup, Kind: KindString, Platform: true, check: checkSMTPHost},
	platformNumber(MailSMTPPortKey, MailGroup, 587, 1, 65535),
	{Key: MailSMTPUsernameKey, Group: MailGroup, Kind: KindString, Platform: true},
	{Key: MailSMTPPasswordKey, Group: MailGroup, Kind: KindSecret, Platform: true},
	{Key: MailSMTPFromKey, Group: MailGroup, Kind: KindString, Platform: true, check: checkSMTPFrom},
	{Key: MailSMTPTLSModeKey, Group: MailGroup, Kind: KindSelect, Default: MailSMTPTLSStartTLS, Options: []string{MailSMTPTLSStartTLS, MailSMTPTLSImplicit}, Platform: true},
	{Key: MailSMTPServerNameKey, Group: MailGroup, Kind: KindString, Platform: true, check: checkSMTPServerName},

	{Key: CORSAllowedOriginsKey, Group: "security", Kind: KindText, Platform: true, check: checkCORSAllowedOrigins},
	{Key: TrustedProxyCIDRsKey, Group: "security", Kind: KindText, Platform: true, check: checkTrustedProxyCIDRs},
	{Key: ContentSecurityPolicyKey, Group: "security", Kind: KindText, Platform: true, check: checkContentSecurityPolicy},
	{Key: OutboundPrivateOriginsKey, Group: "security", Kind: KindText, Platform: true, check: checkOutboundPrivateOrigins},
	{Key: OutboundPrivateCIDRsKey, Group: "security", Kind: KindText, Platform: true, check: checkOutboundPrivateCIDRs},
	platformNumber(OutboundTimeoutSecondsKey, "security", 30, 1, 120),
}

// platformRuntimeKeys 是快照里的全部配置项。
var platformRuntimeKeys = func() []string {
	keys := make([]string, 0, len(platformRuntimeDefinitions))
	for _, def := range platformRuntimeDefinitions {
		keys = append(keys, def.Key)
	}
	return keys
}()

func isPlatformRuntimeKey(key string) bool {
	return slices.Contains(platformRuntimeKeys, key)
}

type platformRuntimeListener struct {
	id   uint64
	keys []string
	fn   func(ctx context.Context)
}

var platformRuntime struct {
	sync.RWMutex
	// values 是库里存的值（密钥是密文）；没有的键用定义里的默认值。
	values         map[string]string
	listeners      []platformRuntimeListener
	nextListenerID uint64
}

// platformRuntimeValue 返回快照里的值，没有保存过的用默认值。
func platformRuntimeValue(key string) string {
	platformRuntime.RLock()
	defer platformRuntime.RUnlock()
	return effectiveValue(platformRuntime.values, key)
}

// PlatformRuntimeInt 返回数字参数的当前值；存着的值不在定义的范围里（例如从旧备份恢复）时用默认值。
func (s *Service) PlatformRuntimeInt(key string) int {
	return runtimeInt(key, platformRuntimeValue(key))
}

// PlatformRuntimeInts 从同一份快照读几个数字参数，给要求彼此一致的参数用（例如心跳间隔必须小于读超时）：
// 分开读可能正好赶上快照更新，拿到新旧混合的值。
func (s *Service) PlatformRuntimeInts(keys ...string) []int {
	platformRuntime.RLock()
	raw := make([]string, len(keys))
	for i, key := range keys {
		raw[i] = effectiveValue(platformRuntime.values, key)
	}
	platformRuntime.RUnlock()
	values := make([]int, len(keys))
	for i, key := range keys {
		values[i] = runtimeInt(key, raw[i])
	}
	return values
}

func runtimeInt(key, raw string) int {
	def, _ := DefinitionFor(key)
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value < def.Min || value > def.Max {
		value, _ = strconv.ParseInt(def.Default, 10, 64)
	}
	return int(value)
}

// PlatformRuntimeString 返回文本参数的当前值（去掉首尾空白）。
func (s *Service) PlatformRuntimeString(key string) string {
	return strings.TrimSpace(platformRuntimeValue(key))
}

// DeletedDataViewMode 只下发平台选定的打开方式，不接受租户或用户覆盖。
func (s *Service) DeletedDataViewMode() string {
	def, _ := DefinitionFor(DeletedDataViewModeKey)
	return validOr(def, s.PlatformRuntimeString(def.Key), def.Default)
}

// PlatformRuntimeLines 返回多行参数（每行一项）的当前值，去掉空行。
func (s *Service) PlatformRuntimeLines(key string) []string {
	return ConfigLines(platformRuntimeValue(key))
}

// PlatformRuntimeSecret 解密密钥参数的当前值；没有设置时返回空。
func (s *Service) PlatformRuntimeSecret(ctx context.Context, key string) (string, error) {
	platformRuntime.RLock()
	cipher := platformRuntime.values[key]
	platformRuntime.RUnlock()
	if cipher == "" {
		return "", nil
	}
	return decryptConfigSecret(ctx, consts.DefaultTenantId, key, cipher)
}

// OnPlatformRuntimeChange 登记 keys 中任意一项的值变化后要执行的 fn，登记时先按当前值执行一次；返回的函数取消登记。
// 给需要把参数交给下层组件（库、监听器）的地方用；直接读当前值的地方用 PlatformRuntimeInt 等即可。
func (s *Service) OnPlatformRuntimeChange(ctx context.Context, keys []string, fn func(ctx context.Context)) (cancel func()) {
	platformRuntime.Lock()
	platformRuntime.nextListenerID++
	id := platformRuntime.nextListenerID
	platformRuntime.listeners = append(platformRuntime.listeners, platformRuntimeListener{id: id, keys: slices.Clone(keys), fn: fn})
	platformRuntime.Unlock()
	fn(ctx)
	return func() {
		platformRuntime.Lock()
		platformRuntime.listeners = slices.DeleteFunc(platformRuntime.listeners, func(listener platformRuntimeListener) bool { return listener.id == id })
		platformRuntime.Unlock()
	}
}

// refreshPlatformRuntime 重新读取快照，值有变化的监听者重新应用；读取失败时沿用当前快照。
func (s *Service) refreshPlatformRuntime(ctx context.Context) error {
	values, err := s.platformValues(ctx, platformRuntimeKeys)
	if err != nil {
		return err
	}
	setPlatformRuntime(ctx, values)
	return nil
}

// setPlatformRuntime 换上新快照，值有变化的监听者重新应用。
func setPlatformRuntime(ctx context.Context, values map[string]string) {
	platformRuntime.Lock()
	previous := platformRuntime.values
	platformRuntime.values = values
	listeners := slices.Clone(platformRuntime.listeners)
	platformRuntime.Unlock()
	for _, listener := range listeners {
		if slices.ContainsFunc(listener.keys, func(key string) bool { return effectiveValue(previous, key) != effectiveValue(values, key) }) {
			listener.fn(ctx)
		}
	}
}

func effectiveValue(values map[string]string, key string) string {
	if value, ok := values[key]; ok {
		return value
	}
	def, _ := DefinitionFor(key)
	return def.Default
}

// checkPlatformRuntimeSettings 按保存后的整体取值检查几项之间的关系（单项范围由定义检查），并防止改可信代理把自己锁在后台外面。
func (s *Service) checkPlatformRuntimeSettings(ctx context.Context, tenant string, in model.ConfigUpdateInput) error {
	submitted := append(slices.Collect(maps.Keys(in.Values)), in.Reset...)
	if tenant != consts.DefaultTenantId || !slices.ContainsFunc(submitted, isPlatformRuntimeKey) {
		return nil
	}
	stored, err := s.platformValues(ctx, append(slices.Clone(platformRuntimeKeys), AdminIPAllowlistKey, IPBlocklistKey))
	if err != nil {
		return err
	}
	for _, key := range in.Reset {
		delete(stored, key)
	}
	maps.Copy(stored, in.Values)
	number := func(key string) int64 {
		value, _ := strconv.ParseInt(strings.TrimSpace(effectiveValue(stored, key)), 10, 64)
		return value
	}
	if number(JobMisfireGraceMsKey) < number(JobSchedulerIntervalMsKey) {
		return inputerror.Invalid("config.job_misfire_grace_too_small")
	}
	if number(JobAlertMaxRetrySecondsKey) < number(JobAlertBaseRetrySecondsKey) {
		return inputerror.Invalid("config.job_alert_retry_range_invalid")
	}
	if number(AgentPingIntervalSecondsKey) >= number(AgentReadTimeoutSecondsKey) {
		return inputerror.Invalid("config.agent_ping_interval_too_long")
	}
	if err := checkSMTPSettings(stored); err != nil {
		return err
	}
	return checkTrustedProxyLockout(in, stored)
}

// checkSMTPSettings 填了 SMTP 服务器时必须填发件人；账号和密码要么都填，要么都不填。
func checkSMTPSettings(values map[string]string) error {
	if strings.TrimSpace(effectiveValue(values, MailSMTPHostKey)) == "" {
		return nil
	}
	if strings.TrimSpace(effectiveValue(values, MailSMTPFromKey)) == "" {
		return inputerror.Invalid("config.mail_from_required")
	}
	hasUsername := strings.TrimSpace(effectiveValue(values, MailSMTPUsernameKey)) != ""
	hasPassword := effectiveValue(values, MailSMTPPasswordKey) != ""
	if hasUsername != hasPassword {
		return inputerror.Invalid("config.mail_credentials_incomplete")
	}
	return nil
}

// checkTrustedProxyLockout 改可信代理后，保存人这次请求的 IP 会按新代理重新识别；识别出的 IP 不在平台的后台登录 IP 白名单里、
// 或在全局 IP 黑名单里时拒绝保存，否则保存后自己马上就进不了后台。调用方没提供重新识别的办法（不是 HTTP 请求）时不检查。
func checkTrustedProxyLockout(in model.ConfigUpdateInput, values map[string]string) error {
	_, changed := in.Values[TrustedProxyCIDRsKey]
	if (!changed && !slices.Contains(in.Reset, TrustedProxyCIDRsKey)) || in.ResolveClientIPWithProxies == nil {
		return nil
	}
	return trustedProxyLockout(in.ResolveClientIPWithProxies, ConfigLines(effectiveValue(values, TrustedProxyCIDRsKey)), values[AdminIPAllowlistKey], values[IPBlocklistKey])
}

// trustedProxyLockout 按可信代理 cidrs 重新识别这次请求的 IP，再看平台的后台登录 IP 白名单和全局 IP 黑名单是否放行它。
func trustedProxyLockout(resolve func(cidrs []string) (string, error), cidrs []string, allowlistValue, blocklistValue string) error {
	ip, err := resolve(cidrs)
	if err != nil {
		return inputerror.Invalid("config.trusted_proxy_invalid")
	}
	allowlist, err := ipallowlist.Parse(allowlistValue)
	if err != nil {
		return err
	}
	blocklist, err := ipallowlist.Parse(blocklistValue)
	if err != nil {
		return err
	}
	if !allowlist.Allows(ip) || blocklist.Contains(ip) {
		return inputerror.Invalid("config.trusted_proxy_locks_out", i18n.Params{"ip": ip})
	}
	return nil
}

func checkSMTPHost(value string) error {
	host := strings.TrimSpace(value)
	if host == "" {
		return nil
	}
	if strings.ContainsAny(host, " /:@") {
		return inputerror.Invalid("config.mail_host_invalid")
	}
	return nil
}

func checkSMTPServerName(value string) error {
	return checkSMTPHost(value)
}

func checkSMTPFrom(value string) error {
	from := strings.TrimSpace(value)
	if from == "" {
		return nil
	}
	if address, err := mail.ParseAddress(from); err != nil || address.Name != "" || address.Address != from {
		return inputerror.Invalid("config.mail_from_invalid")
	}
	return nil
}

// checkCORSAllowedOrigins 每行一个 http(s)://域名[:端口]；生产模式不能有本机地址（本机来源只在开发模式自动放行）。
func checkCORSAllowedOrigins(value string) error {
	origins := ConfigLines(value)
	for _, origin := range origins {
		if _, ok := requestorigin.NormalizeOrigin(origin); !ok {
			return inputerror.Invalid("config.cors_origin_invalid", i18n.Params{"origin": origin})
		}
	}
	if err := requestorigin.ValidateOriginsForMode(gmode.Mode(), origins); err != nil {
		return inputerror.Invalid("config.cors_origin_loopback")
	}
	return nil
}

// checkTrustedProxyCIDRs 每行一个 IP 或网段；不能信任所有地址（/0）。
func checkTrustedProxyCIDRs(value string) error {
	if _, err := clientip.New(ConfigLines(value)); err != nil {
		return inputerror.Invalid("config.trusted_proxy_invalid")
	}
	return nil
}

// checkContentSecurityPolicy CSP 写在一行里，不能有换行或其他控制字符；留空用内置默认值。
func checkContentSecurityPolicy(value string) error {
	for _, char := range value {
		if (char < 0x20 && char != '\t') || char == 0x7f {
			return inputerror.Invalid("config.csp_invalid")
		}
	}
	return nil
}

func checkOutboundPrivateOrigins(value string) error {
	if _, err := outboundhttp.NewPolicy(ConfigLines(value), nil); err != nil {
		return inputerror.Invalid("config.outbound_origins_invalid")
	}
	return nil
}

func checkOutboundPrivateCIDRs(value string) error {
	if _, err := outboundhttp.NewPolicy(nil, ConfigLines(value)); err != nil {
		return inputerror.Invalid("config.outbound_cidrs_invalid")
	}
	return nil
}

// SetPlatformRuntimeValuesForTest 把平台运行参数快照换成 values（库里存的值，没有的键用默认值），登记的组件按新值重新应用；
// 返回的函数恢复原来的快照。只给其他包的测试用，业务代码改参数要走保存配置。
func SetPlatformRuntimeValuesForTest(ctx context.Context, values map[string]string) (restore func()) {
	platformRuntime.RLock()
	previous := platformRuntime.values
	platformRuntime.RUnlock()
	setPlatformRuntime(ctx, maps.Clone(values))
	return func() { setPlatformRuntime(ctx, previous) }
}
