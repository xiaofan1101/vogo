package encryption

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/kms"
	"vogo/internal/library/operlog"
	"vogo/internal/library/safelog"
	"vogo/internal/library/servernode"
	"vogo/internal/library/tenancy"
	"vogo/internal/service/notification/inbox"
	systemcredential "vogo/internal/service/system/credential"
	systemguard "vogo/internal/service/system/guard"
)

// 各数值的取值范围（拟）：复用和缓存最长 30 天；加密次数上限低于 AES-GCM 随机 nonce 的 2³² 次安全上限。
const (
	minWindowSeconds = 60
	maxWindowSeconds = 30 * 24 * 60 * 60
	maxUsesLimit     = 1_000_000_000
	maxEntriesLimit  = 1_000_000
	selfTestPurpose  = "encryption.self_test"
)

var fingerprintPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Start 注册加密配置的读取函数，没配置主密钥时打警告日志，启动主密钥探测、上报本地持有情况，并接收别的节点同步来的主密钥。
func Start(ctx context.Context) {
	envelope.SetLoader(loadSettings)
	initializeReadiness(ctx)
	startHeartbeat(ctx)
	startSyncListener(ctx)
}

// 在服务接收请求前建立就绪快照。仅记录配置标识，首次实测仍由后台任务完成。
func initializeReadiness(ctx context.Context) {
	ref, err := envelope.CurrentMasterKeyRef(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "启动时读取主密钥配置失败 error=%s", safelog.DiagnosticError(err))
		return
	}
	if ref == "" {
		g.Log().Warning(ctx, "未配置加密主密钥：需要加密的功能（短信、存储、支付、身份源等的密钥保存、二次验证、手机号登录、找回密码、开放接口凭据签发等）不可用，请在后台「Server中心 → 加密主密钥」配置")
		return
	}
	lastProbe.Store(&envelope.ProbeResult{Ref: ref})
	refreshReadinessPeers(ctx)
}

// Status 是「Server中心 → 加密主密钥」页显示的状态。
type Status struct {
	Settings   envelope.Settings
	Configured bool
	// SigningKeyState 是签名密钥状态，见 SigningKeyMissing 等。
	SigningKeyState string
	// NodeProbes 是在线节点最近的主密钥探测结果。
	NodeProbes []NodeProbe
	// OnlineNodes 是在线 Server 节点数；MasterKeys 是每把本地主密钥在在线节点上的持有情况，缺的在「Server中心 → 节点管理」同步。
	OnlineNodes int
	MasterKeys  []LocalKeyHolding
	LocalKeys   []envelope.LocalKey
	// LocalKeyDir 是处理本次请求的节点的本地主密钥目录（绝对路径），页面提示运维把主密钥文件放在哪里。
	LocalKeyDir string
}

// GetStatus 返回当前配置、各节点持有的本地主密钥和本节点的本地主密钥（不含密钥内容）。
func GetStatus(ctx context.Context) (Status, error) {
	settings, err := loadSettings(ctx)
	if err != nil {
		return Status{}, err
	}
	// 重新扫描本节点的主密钥目录并马上上报：刚生成或同步进来的主密钥，刷新页面就能选到，节点汇总也是最新的。
	localKeys := envelope.ReloadLocalKeys(ctx)
	report(ctx)
	nodes, err := servernode.List(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "读取 Server 节点失败 error=%s", safelog.DiagnosticError(err))
	}
	_, known, err := MasterKeyOverview(ctx, nodes)
	if err != nil {
		return Status{}, err
	}
	online, holdings := localKeyHoldings(known, nodes)
	ref := ""
	if settings.Current != nil {
		ref = settings.Current.Ref().String()
	}
	return Status{Settings: settings, Configured: settings.Current != nil, SigningKeyState: signingKeyState(ctx, settings),
		NodeProbes: nodeProbes(ref, nodes), OnlineNodes: online, MasterKeys: holdings, LocalKeys: localKeys, LocalKeyDir: envelope.LocalKeyDir()}, nil
}

// UpdateInput 是保存加密配置的输入；Password、Code 是当前账号的密码和两步验证码（开了两步验证才需要）。
type UpdateInput struct {
	Master              envelope.MasterKeyConfig
	ReuseSeconds        int64
	MaxUses             int64
	CacheInitialSeconds int64
	CacheExtendSeconds  int64
	CacheMaxAgeSeconds  int64
	CacheMaxEntries     int
	// ResetSigningKey 表示原来的主密钥已经找不回来、签名密钥解不开，确认生成新的签名密钥（见 signingKeyFor）。
	ResetSigningKey bool
	Password        string
	Code            string
}

// Update 校验、自检后保存加密配置。主密钥变了：旧的进历史主密钥（继续用来解开旧信封），签名密钥改用新主密钥加密；
// 第一次配置时生成签名密钥。保存后给全部平台管理员发站内信。
func Update(ctx context.Context, in UpdateInput) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	if err := VerifyOperator(ctx, in.Password, in.Code); err != nil {
		return err
	}
	master, err := normalizeMaster(ctx, in.Master)
	if err != nil {
		return err
	}
	if err := checkNumbers(in); err != nil {
		return err
	}
	before, err := loadSettings(ctx)
	if err != nil {
		return err
	}
	after := before
	after.ReuseSeconds, after.MaxUses = in.ReuseSeconds, in.MaxUses
	after.CacheInitialSeconds, after.CacheExtendSeconds = in.CacheInitialSeconds, in.CacheExtendSeconds
	after.CacheMaxAgeSeconds, after.CacheMaxEntries = in.CacheMaxAgeSeconds, in.CacheMaxEntries
	changed := before.Current == nil || before.Current.Ref() != master.Ref() || before.Current.Endpoint != master.Endpoint
	if changed && master.Mode == envelope.ModeLocal {
		if err := requireAllNodesHold(ctx, master.Fingerprint); err != nil {
			return err
		}
	}
	if changed {
		master.AddedAt = time.Now().UTC().Format(time.RFC3339)
		after.Current, after.History = &master, historyAfterChange(before, master)
	}
	if err := selfTest(ctx, after); err != nil {
		return err
	}
	signingKey, reset, err := signingKeyFor(ctx, before, after, in.ResetSigningKey)
	if err != nil {
		return err
	}
	after.SigningKey = signingKey
	userID := bizctx.UserID(ctx)
	err = tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		return saveSettingsTx(ctx, tx, after, userID)
	})
	if err != nil {
		return err
	}
	envelope.Invalidate()
	select {
	case probeRequested <- struct{}{}:
	default:
	}
	afterView := auditView(after)
	if reset {
		afterView["signingKeyReset"] = true
		g.Log().Warningf(ctx, "签名密钥已重置（原主密钥解不开） user=%d key=%s", userID, master.Ref())
	}
	operlog.Record(ctx, "encryption_settings", "save", settingsKey, auditView(before), afterView)
	if changed || reset {
		g.Log().Infof(ctx, "加密主密钥已修改 user=%d key=%s", userID, master.Ref())
		notifyPlatformAdmins(ctx, master, userID, reset)
	}
	return nil
}

// normalizeMaster 校验主密钥配置：本地模式的主密钥文件必须在本节点上；KMS 只接受默认凭据链（云厂商角色）。
func normalizeMaster(ctx context.Context, in envelope.MasterKeyConfig) (envelope.MasterKeyConfig, error) {
	switch in.Mode {
	case envelope.ModeLocal:
		fingerprint := strings.ToLower(strings.TrimSpace(in.Fingerprint))
		if !fingerprintPattern.MatchString(fingerprint) {
			return in, inputerror.Invalid("encryption.fingerprint_invalid")
		}
		for _, key := range envelope.ReloadLocalKeys(ctx) {
			if key.Fingerprint == fingerprint {
				return envelope.MasterKeyConfig{Mode: envelope.ModeLocal, Fingerprint: fingerprint}, nil
			}
		}
		return in, inputerror.Invalid("encryption.local_key_missing_on_node", i18n.Params{"fingerprint": fingerprint})
	case envelope.ModeKMS:
		master := envelope.MasterKeyConfig{Mode: envelope.ModeKMS, Provider: strings.TrimSpace(in.Provider), Region: strings.TrimSpace(in.Region),
			KeyID: strings.TrimSpace(in.KeyID), KeyVersion: strings.TrimSpace(in.KeyVersion), Endpoint: strings.TrimSpace(in.Endpoint)}
		if _, ok := envelope.ProviderByName(master.Provider); !ok {
			return in, inputerror.Invalid("encryption.provider_invalid")
		}
		config := kms.Config{Provider: master.Provider, KeyID: master.KeyID, Region: master.Region, Endpoint: master.Endpoint, KeyVersion: master.KeyVersion}
		if master.Provider == "azure" {
			config.VaultURL, config.Region = master.Region, ""
		}
		if err := kms.ValidatePlatformConfig(config); err != nil {
			return in, inputerror.Invalid("encryption.kms_config_invalid", i18n.Params{"reason": err.Error()})
		}
		return master, nil
	default:
		return in, inputerror.Invalid("encryption.mode_invalid")
	}
}

func checkNumbers(in UpdateInput) error {
	checks := []struct {
		name          string
		value, lo, hi int64
	}{
		{"reuseSeconds", in.ReuseSeconds, minWindowSeconds, maxWindowSeconds},
		{"maxUses", in.MaxUses, 1, maxUsesLimit},
		{"cacheMaxAgeSeconds", in.CacheMaxAgeSeconds, minWindowSeconds, maxWindowSeconds},
		{"cacheInitialSeconds", in.CacheInitialSeconds, 1, in.CacheMaxAgeSeconds},
		{"cacheExtendSeconds", in.CacheExtendSeconds, 0, in.CacheMaxAgeSeconds},
		{"cacheMaxEntries", int64(in.CacheMaxEntries), 1, maxEntriesLimit},
	}
	for _, check := range checks {
		if check.value < check.lo || check.value > check.hi {
			return inputerror.Invalid("encryption.number_out_of_range", i18n.Params{
				"name": i18n.M("encryption.fields." + check.name), "min": check.lo, "max": check.hi,
			})
		}
	}
	return nil
}

// historyAfterChange 把原来的主密钥放进历史（去重），新的主密钥若在历史里就移出。
func historyAfterChange(before envelope.Settings, current envelope.MasterKeyConfig) []envelope.MasterKeyConfig {
	var history []envelope.MasterKeyConfig
	seen := map[string]bool{current.Ref().String(): true}
	add := func(config envelope.MasterKeyConfig) {
		if ref := config.Ref().String(); !seen[ref] {
			seen[ref] = true
			history = append(history, config)
		}
	}
	if before.Current != nil {
		retired := *before.Current
		retired.RetiredAt = time.Now().UTC().Format(time.RFC3339)
		add(retired)
	}
	for _, config := range before.History {
		add(config)
	}
	return history
}

// selfTest 不复用当前数据密钥，防止缓存掩盖候选主密钥失效。
func selfTest(ctx context.Context, settings envelope.Settings) error {
	if reason := envelope.CheckCandidate(ctx, *settings.Current); reason != "" {
		return inputerror.Invalid("encryption.self_test_failed", i18n.Params{"reason": i18n.M("encryption.probe_reason_" + reason)})
	}
	return nil
}

// signingKeyFor 第一次配置时生成签名密钥；主密钥换了就改用新主密钥加密（签名密钥本身不变）。
// 原来的主密钥都用不了、签名密钥解不开时，只有明确选择重置才生成新的签名密钥：用它算出的手机号摘要、恢复码、
// 告警接收人指纹等都会对不上。签名密钥还能解开时不允许重置，免得误操作。
func signingKeyFor(ctx context.Context, before, after envelope.Settings, reset bool) (string, bool, error) {
	if before.SigningKey == "" {
		key, err := envelope.NewSigningKey(ctx, after)
		return key, false, err
	}
	moved, _, err := envelope.NewRewrapper(after).Rewrap(ctx, before.SigningKey)
	switch {
	case err == nil && reset:
		return "", false, inputerror.Invalid("encryption.signing_key_still_readable")
	case err == nil:
		return moved, false, nil
	case !reset:
		g.Log().Warningf(ctx, "签名密钥用原来的主密钥解不开 error=%s", safelog.DiagnosticError(err))
		return "", false, inputerror.Invalid("encryption.signing_key_unavailable")
	}
	key, err := envelope.NewSigningKey(ctx, after)
	return key, err == nil, err
}

// 签名密钥状态：未配置主密钥、可用、解不开（主密钥丢失或本节点缺少主密钥文件）。
const (
	SigningKeyMissing    = "missing"
	SigningKeyOK         = "ok"
	SigningKeyUnreadable = "unreadable"
)

// signingKeyState 试着解开签名密钥（解开后常驻内存，不会每次调用 KMS）。
func signingKeyState(ctx context.Context, settings envelope.Settings) string {
	if settings.Current == nil || settings.SigningKey == "" {
		return SigningKeyMissing
	}
	if _, err := envelope.SigningKey(ctx, selfTestPurpose); err != nil {
		return SigningKeyUnreadable
	}
	return SigningKeyOK
}

// auditView 是写进操作日志的配置，不含签名密钥。
func auditView(settings envelope.Settings) map[string]any {
	view := map[string]any{
		"reuseSeconds": settings.ReuseSeconds, "maxUses": settings.MaxUses, "cacheInitialSeconds": settings.CacheInitialSeconds,
		"cacheExtendSeconds": settings.CacheExtendSeconds, "cacheMaxAgeSeconds": settings.CacheMaxAgeSeconds,
		"cacheMaxEntries": settings.CacheMaxEntries, "history": len(settings.History),
	}
	if settings.Current != nil {
		view["current"] = settings.Current.Ref().String()
	}
	return view
}

// notifyPlatformAdmins 给平台租户的全部管理员各发一条站内信；重置了签名密钥时发另一种更醒目的通知。
func notifyPlatformAdmins(ctx context.Context, master envelope.MasterKeyConfig, userID int64, reset bool) {
	operator := bizctx.Username(ctx)
	stamp := master.AddedAt
	err := tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		admins, err := systemguard.TenantAdminUserIdsTx(ctx, tx, consts.DefaultTenantId)
		if err != nil {
			return err
		}
		event := "encryption_master_key_changed"
		if reset {
			event = "encryption_signing_key_reset"
		}
		text := inbox.SystemText{TitleKey: "inbox." + event + "_title", ContentKey: "inbox." + event + "_content",
			Params: i18n.Params{"operator": operator, "key": master.Ref().String()}}
		for _, admin := range admins {
			key := fmt.Sprintf("encryption:%s:%s:%d:%d", event, stamp, userID, admin)
			if _, err := inbox.RecordSystemOnceTx(ctx, tx, consts.DefaultTenantId, "system", key, admin, text); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		g.Log().Warningf(ctx, "给平台管理员发加密主密钥修改通知失败 error=%s", safelog.DiagnosticError(err))
	}
}

// notifyLocalKeySynced 给平台租户的全部管理员各发一条站内信：本地主密钥被同步到了哪些 Server 节点。
func notifyLocalKeySynced(ctx context.Context, fingerprint, requestID, nodes, operator string) {
	err := tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		admins, err := systemguard.TenantAdminUserIdsTx(ctx, tx, consts.DefaultTenantId)
		if err != nil {
			return err
		}
		text := inbox.SystemText{TitleKey: "inbox.encryption_local_key_synced_title", ContentKey: "inbox.encryption_local_key_synced_content",
			Params: i18n.Params{"operator": operator, "fingerprint": fingerprint, "nodes": nodes}}
		for _, admin := range admins {
			key := fmt.Sprintf("encryption:local_key_synced:%s:%d", requestID, admin)
			if _, err := inbox.RecordSystemOnceTx(ctx, tx, consts.DefaultTenantId, "system", key, admin, text); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		g.Log().Warningf(ctx, "给平台管理员发本地主密钥同步通知失败 error=%s", safelog.DiagnosticError(err))
	}
}

// GeneratedLocalKey 是新生成的本地主密钥：已按 FileName（指纹加生成时间）写进处理请求的节点的主密钥目录 Dir。
// 主密钥内容不返回给页面，只在 Server 节点的主密钥目录里；别的节点要用时在「Server中心 → 节点管理」同步。
type GeneratedLocalKey struct {
	Fingerprint string
	FileName    string
	Dir         string
}

// GenerateLocalKey 生成一把本地主密钥，先登记指纹（Server 节点只接受同步进来的已登记主密钥），再写进本节点的主密钥目录。
// 写文件失败时返回错误，登记的指纹没有节点持有，不影响什么。
func GenerateLocalKey(ctx context.Context) (GeneratedLocalKey, error) {
	if err := operlog.Require(ctx); err != nil {
		return GeneratedLocalKey{}, err
	}
	key, fingerprint, err := envelope.GenerateLocalKey()
	if err != nil {
		return GeneratedLocalKey{}, err
	}
	generatedAt := time.Now().UTC().Truncate(time.Second)
	generated := GeneratedLocalKey{Fingerprint: fingerprint, FileName: envelope.LocalKeyFileName(fingerprint, generatedAt),
		Dir: envelope.LocalKeyDir()}
	if err := registerLocalKey(ctx, localKeyRecord{Fingerprint: fingerprint, GeneratedAt: generatedAt.Format(time.RFC3339)}, bizctx.UserID(ctx)); err != nil {
		return GeneratedLocalKey{}, err
	}
	if _, err := envelope.SaveLocalKey(key, generatedAt); err != nil {
		g.Log().Errorf(ctx, "生成的本地主密钥没能写进主密钥目录 dir=%s error=%s", generated.Dir, safelog.DiagnosticError(err))
		return GeneratedLocalKey{}, inputerror.New(gcode.CodeInternalError.Code(), "encryption.local_key_save_failed")
	}
	report(ctx)
	operlog.Record(ctx, "encryption_settings", "generate_local_key", fingerprint, nil, map[string]any{"fingerprint": fingerprint})
	return generated, nil
}

// VerifyOperator 核对当前账号的密码和两步验证码；测试里替换。
var VerifyOperator = systemcredential.VerifyCurrentAdmin
