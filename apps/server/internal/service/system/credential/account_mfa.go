package credential

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
)

// AccountMfaState 是后台账号的二次验证列。MfaSecret 为空表示没有密钥；有密钥但 MfaEnabledAt 为空是尚未确认的绑定。
type AccountMfaState struct {
	MfaRequired       bool        `json:"mfa_required"`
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

const accountMfaStateFields = "id, tenant_id, username, password, local_login_enabled, identity_source_id, mfa_secret, mfa_required, mfa_enabled_at, mfa_last_used_step, mfa_recovery_codes"

// LocalAccount 表示账号使用本地密码登录；企业身份源账号的登录安全由身份源负责，不使用本系统的二次验证。
func (s AccountMfaState) LocalAccount() bool {
	return s.IdentitySourceId == 0 && s.LocalLoginEnabled
}

func (s AccountMfaState) Enabled() bool {
	return s.MfaEnabledAt != nil && s.MfaSecret != ""
}

func (s AccountMfaState) RecoveryHashes() []string {
	if s.MfaRecoveryCodes == nil || s.MfaRecoveryCodes.IsNil() {
		return nil
	}
	return s.MfaRecoveryCodes.Var().Strings()
}

// LoadAccountMfaStateTx 读取并锁定账号的二次验证状态；账号不存在时返回 CodeUserNotFound。
func LoadAccountMfaStateTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) (AccountMfaState, error) {
	var state AccountMfaState
	err := dao.AdminUser.Ctx(ctx).TX(tx).Fields(accountMfaStateFields).
		Where(do.AdminUser{TenantId: tenantId, Id: userId}).LockUpdate().Scan(&state)
	if err != nil && !pgmodel.IsNoRows(err) {
		return state, err
	}
	if state.Id == 0 {
		return state, inputerror.New(consts.CodeUserNotFound, "user.not_found")
	}
	return state, nil
}

func accountMfaUnavailableError() error {
	return inputerror.New(consts.CodeParamInvalid, "auth.mfa_unavailable")
}

// subject 返回后台账号的二次验证主体：密文绑定租户和账号 ID。
func (s AccountMfaState) subject() MfaSubject {
	return MfaSubject{AADTenant: s.TenantId, Id: s.Id, MfaSecret: s.MfaSecret, MfaEnabledAt: s.MfaEnabledAt, MfaLastUsedStep: s.MfaLastUsedStep, MfaRecoveryCodes: s.MfaRecoveryCodes}
}

// MatchAccountTotp 核对后台账号的动态码，规则见 MatchMfaTotp。
func MatchAccountTotp(ctx context.Context, state AccountMfaState, code string) (data g.Map, ok bool, err error) {
	return MatchMfaTotp(ctx, state.subject(), code)
}

// VerifyAccountMfaCodeTx 校验已开启账号提交的动态码，allowRecovery 时也接受恢复码；通过后在同一事务里记下用过的时间步，
// 或删除用掉的恢复码，保证同一个码只能用一次。usedRecovery 表示用的是恢复码。
func VerifyAccountMfaCodeTx(ctx context.Context, tx gdb.TX, state AccountMfaState, code string, allowRecovery bool) (usedRecovery, ok bool, err error) {
	data, usedRecovery, ok, err := MatchMfaCode(ctx, state.subject(), code, allowRecovery)
	if err != nil || !ok {
		return false, false, err
	}
	return usedRecovery, true, UpdateAccountMfaTx(ctx, tx, state, data)
}

// HashRecoveryCodes 生成一组新的恢复码，返回明文（只给用户看一次）和要保存的哈希。
func HashRecoveryCodes(ctx context.Context, state AccountMfaState) ([]string, []string, error) {
	return newMfaRecoveryCodes(ctx, state.TenantId, state.Id)
}

// RecoveryCodesJSON 把恢复码哈希写成 JSON 数组；没有恢复码时写空数组而不是 null。
func RecoveryCodesJSON(hashes []string) string {
	if len(hashes) == 0 {
		return "[]"
	}
	return gjson.New(hashes).MustToJsonString()
}

func UpdateAccountMfaTx(ctx context.Context, tx gdb.TX, state AccountMfaState, data g.Map) error {
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().
		Where(do.AdminUser{TenantId: state.TenantId, Id: state.Id}).
		Data(data).Update()
	return err
}

// ClearedAccountMfaColumns 是关闭或重置二次验证时写入的值：清空密钥、开启时间、恢复码和防重放记录。
func ClearedAccountMfaColumns() g.Map {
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

// AccountMfaSetupRequiredTx 合并账号要求和租户策略，仅约束尚未绑定验证器的本地账号。
// 登录签发令牌和 AccountGuard 都用它；只有没开启的本地账号才读配置，已开启或企业身份源账号不多查一次。
func AccountMfaSetupRequiredTx(ctx context.Context, tx gdb.TX, tenantId string, identitySourceId int64, mfaEnabledAt *gtime.Time, required bool) bool {
	return AccountMfaSetupRequired(identitySourceId, mfaEnabledAt, func() bool { return required || AdminMfaRequiredTx(ctx, tx, tenantId) })
}

func AccountMfaSetupRequired(identitySourceId int64, mfaEnabledAt *gtime.Time, tenantRequires func() bool) bool {
	if identitySourceId != 0 || mfaEnabledAt != nil {
		return false
	}
	return tenantRequires()
}

// AccountMfaRate 限制绑定和重新生成恢复码时的动态码尝试，按账号计数，持有会话的人也不能借此爆破动态码。
// 和核对当前密码一样，只有动态码错了才占次数（见 verifyAttempt）。
func AccountMfaRate(ctx context.Context, tenantId string, userId int64) (*verifyAttempt, error) {
	return startVerifyAttempt(ctx, tenantId, "account-mfa", userId)
}

func AccountMfaCodeError() error {
	return inputerror.Invalid("auth.mfa_code_incorrect")
}
