package system

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/security/accountmfa"
	"vogo/internal/security/safelog"
	systemconfig "vogo/internal/service/system/config"
)

// accountMfaState 是后台账号的二次验证列。MfaSecret 为空表示没有密钥；有密钥但 MfaEnabledAt 为空是尚未确认的绑定。
type accountMfaState struct {
	Id                int64       `json:"id"`
	TenantId          string      `json:"tenant_id"`
	Username          string      `json:"username"`
	Password          string      `json:"password"`
	LocalLoginEnabled bool        `json:"local_login_enabled"`
	IdentitySourceId  int64       `json:"identity_source_id"`
	MfaSecret         string      `json:"mfa_secret"`
	MfaEnabledAt      *gtime.Time `json:"mfa_enabled_at"`
	MfaLastUsedStep   int64       `json:"mfa_last_used_step"`
	MfaRecoveryCodes  *gjson.Json `json:"mfa_recovery_codes"`
}

const accountMfaStateFields = "id, tenant_id, username, password, local_login_enabled, identity_source_id, mfa_secret, mfa_enabled_at, mfa_last_used_step, mfa_recovery_codes"

// localAccount 表示账号使用本地密码登录；企业身份源账号的登录安全由身份源负责，不使用本系统的二次验证。
func (s accountMfaState) localAccount() bool {
	return s.IdentitySourceId == 0 && s.LocalLoginEnabled
}

func (s accountMfaState) enabled() bool {
	return s.MfaEnabledAt != nil && s.MfaSecret != ""
}

func (s accountMfaState) recoveryHashes() []string {
	if s.MfaRecoveryCodes == nil || s.MfaRecoveryCodes.IsNil() {
		return nil
	}
	return s.MfaRecoveryCodes.Var().Strings()
}

// loadAccountMfaStateTx 读取并锁定账号的二次验证状态；账号不存在时返回 CodeUserNotFound。
func loadAccountMfaStateTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) (accountMfaState, error) {
	var state accountMfaState
	err := dao.AdminUser.Ctx(ctx).TX(tx).Fields(accountMfaStateFields).
		Where(do.AdminUser{TenantId: tenantId, Id: userId}).LockUpdate().Scan(&state)
	if err != nil && !dbmodel.IsNoRows(err) {
		return state, err
	}
	if state.Id == 0 {
		return state, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
	}
	return state, nil
}

// accountMfaKeyring 读取二次验证密钥；配置错误只写诊断日志，接口不返回密钥细节。
func accountMfaKeyring(ctx context.Context) (accountmfa.Keyring, error) {
	keyring, err := accountmfa.ResolveKeyring(ctx)
	if err != nil {
		g.Log().Errorf(ctx, "二次验证密钥配置无效 error=%s", safelog.DiagnosticError(err))
		return keyring, accountMfaUnavailableError()
	}
	return keyring, nil
}

func accountMfaUnavailableError() error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "二次验证服务暂不可用，请联系管理员")
}

// matchAccountTotp 核对动态码：只接受上次用过的时间步之后的码（防重放）。密文由旧密钥加密时一并改用主密钥重新加密。
// 返回需要写回的列；不匹配时 ok 为 false。密钥无法解密时只写诊断日志，接口返回通用错误。
func matchAccountTotp(ctx context.Context, keyring accountmfa.Keyring, state accountMfaState, code string) (data g.Map, ok bool, err error) {
	if state.MfaSecret == "" || !accountmfa.LooksLikeCode(code) {
		return nil, false, nil
	}
	secret, rotate, err := accountmfa.DecryptSecret(keyring, state.TenantId, state.Id, state.MfaSecret)
	if err != nil {
		g.Log().Errorf(ctx, "二次验证密钥无法解密 tenant=%s user=%d error=%s", state.TenantId, state.Id, safelog.DiagnosticError(err))
		return nil, false, accountMfaUnavailableError()
	}
	step, ok := accountmfa.Verify(secret, code, time.Now(), state.MfaLastUsedStep)
	if !ok {
		return nil, false, nil
	}
	columns := dao.AdminUser.Columns()
	data = g.Map{columns.MfaLastUsedStep: step}
	if rotate {
		sealed, encryptErr := accountmfa.EncryptSecret(keyring, state.TenantId, state.Id, secret)
		if encryptErr != nil {
			return nil, false, encryptErr
		}
		data[columns.MfaSecret] = sealed
	}
	return data, true, nil
}

// verifyAccountMfaCodeTx 校验已开启账号提交的动态码，allowRecovery 时也接受恢复码；通过后在同一事务里记下用过的时间步，
// 或删除用掉的恢复码，保证同一个码只能用一次。usedRecovery 表示用的是恢复码。
func verifyAccountMfaCodeTx(ctx context.Context, tx gdb.TX, keyring accountmfa.Keyring, state accountMfaState, code string, allowRecovery bool) (usedRecovery, ok bool, err error) {
	code = strings.TrimSpace(code)
	if !state.enabled() || code == "" {
		return false, false, nil
	}
	data, matched, err := matchAccountTotp(ctx, keyring, state, code)
	if err != nil {
		return false, false, err
	}
	if matched {
		return false, true, updateAccountMfaTx(ctx, tx, state, data)
	}
	if !allowRecovery {
		return false, false, nil
	}
	hashes := state.recoveryHashes()
	index, matched := accountmfa.MatchRecoveryCode(keyring, state.TenantId, state.Id, hashes, code)
	if !matched {
		return false, false, nil
	}
	remaining := slices.Delete(slices.Clone(hashes), index, index+1)
	return true, true, updateAccountMfaTx(ctx, tx, state, g.Map{dao.AdminUser.Columns().MfaRecoveryCodes: recoveryCodesJSON(remaining)})
}

// hashRecoveryCodes 生成一组新的恢复码，返回明文（只给用户看一次）和要保存的哈希。
func hashRecoveryCodes(keyring accountmfa.Keyring, state accountMfaState) ([]string, []string, error) {
	codes, err := accountmfa.GenerateRecoveryCodes()
	if err != nil {
		return nil, nil, err
	}
	hashes := make([]string, 0, len(codes))
	for _, code := range codes {
		hash, err := accountmfa.HashRecoveryCode(keyring, state.TenantId, state.Id, code)
		if err != nil {
			return nil, nil, err
		}
		hashes = append(hashes, hash)
	}
	return codes, hashes, nil
}

// recoveryCodesJSON 把恢复码哈希写成 JSON 数组；没有恢复码时写空数组而不是 null。
func recoveryCodesJSON(hashes []string) string {
	if len(hashes) == 0 {
		return "[]"
	}
	return gjson.New(hashes).MustToJsonString()
}

func updateAccountMfaTx(ctx context.Context, tx gdb.TX, state accountMfaState, data g.Map) error {
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().
		Where(do.AdminUser{TenantId: state.TenantId, Id: state.Id}).
		Data(data).Update()
	return err
}

// clearedAccountMfaColumns 是关闭或重置二次验证时写入的值：清空密钥、开启时间、恢复码和防重放记录。
func clearedAccountMfaColumns() g.Map {
	columns := dao.AdminUser.Columns()
	return g.Map{
		columns.MfaSecret:        nil,
		columns.MfaEnabledAt:     nil,
		columns.MfaLastUsedStep:  0,
		columns.MfaRecoveryCodes: "[]",
	}
}

// AdminMfaRequiredTx 返回租户是否要求本地后台账号开启二次验证（security.mfa.requireAdmin，平台和每个租户分别设置）。
func AdminMfaRequiredTx(ctx context.Context, tx gdb.TX, tenantId string) bool {
	return systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, tenantId, systemconfig.AdminMfaRequiredKey, false)
}

// AccountMfaSetupRequiredTx 判断账号是否必须先绑定二次验证：租户开启了要求、账号使用本地密码登录且尚未开启。
// 登录签发令牌和 AccountGuard 都用它；只有没开启的本地账号才读配置，已开启或企业身份源账号不多查一次。
func AccountMfaSetupRequiredTx(ctx context.Context, tx gdb.TX, tenantId string, identitySourceId int64, mfaEnabledAt *gtime.Time) bool {
	return accountMfaSetupRequired(identitySourceId, mfaEnabledAt, func() bool { return AdminMfaRequiredTx(ctx, tx, tenantId) })
}

func accountMfaSetupRequired(identitySourceId int64, mfaEnabledAt *gtime.Time, tenantRequires func() bool) bool {
	if identitySourceId != 0 || mfaEnabledAt != nil {
		return false
	}
	return tenantRequires()
}

// accountMfaRate 限制绑定、关闭和重新生成恢复码时的动态码尝试，按账号计数，持有会话的人也不能借此爆破动态码。
func accountMfaRate(ctx context.Context, tenantId string, userId int64) error {
	return loginRate(ctx, tenantId, "account-mfa", StrconvIdentity(userId), currentPasswordIPLimit, currentPasswordAccountLimit)
}

func accountMfaCodeError() error {
	return inputerror.Invalid("动态码不正确，请确认手机时间准确后重试")
}
