package credential

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/accountmfa"
	"vogo/internal/library/envelope"
	"vogo/internal/library/safelog"
)

func init() {
	// 二次验证密钥密文：后台账号和会员各一列，换主密钥后由重新加密任务按登记扫描。
	envelope.RegisterField(envelope.Field{Table: "shared.admin_user", Column: "mfa_secret"})
	envelope.RegisterField(envelope.Field{Table: "shared.tenant_member", Column: "mfa_secret"})
}

// MfaSubject 是二次验证（TOTP）的主体和它的四列：后台账号（admin_user）和会员（tenant_member）的列名相同。
// 密钥密文（信封）和恢复码哈希绑定 AADTenant 和 Id：后台账号用租户 ID，会员用 MemberMfaTenant 加前缀，两类主体的密文不能互换。
type MfaSubject struct {
	AADTenant        string
	Id               int64
	MfaSecret        string
	MfaEnabledAt     *gtime.Time
	MfaLastUsedStep  int64
	MfaRecoveryCodes *gjson.Json
}

// MemberMfaTenant 返回会员二次验证密文绑定的租户标识，加前缀与同租户的后台账号区分。
func MemberMfaTenant(tenantId string) string {
	return "member:" + tenantId
}

// HasMfaData 在绑定待确认或只剩恢复码时也为真。
func (s MfaSubject) HasMfaData() bool {
	return s.MfaSecret != "" || s.MfaEnabledAt != nil || len(s.RecoveryHashes()) != 0
}

// Enabled 表示已开启二次验证：有密钥且确认过。
func (s MfaSubject) Enabled() bool {
	return s.MfaEnabledAt != nil && s.MfaSecret != ""
}

// RecoveryHashes 返回尚未使用的恢复码哈希。
func (s MfaSubject) RecoveryHashes() []string {
	if s.MfaRecoveryCodes == nil || s.MfaRecoveryCodes.IsNil() {
		return nil
	}
	return s.MfaRecoveryCodes.Var().Strings()
}

// mfaSecretBinding 是 TOTP 密钥信封绑定的对象。
func mfaSecretBinding(aadTenant string, id int64) envelope.Binding {
	return envelope.Binding{TenantID: aadTenant, EntityID: id, Purpose: accountmfa.SecretPurpose}
}

func decryptMfaSecret(ctx context.Context, subject MfaSubject) ([]byte, error) {
	secret, err := envelope.Decrypt(ctx, subject.MfaSecret, mfaSecretBinding(subject.AADTenant, subject.Id))
	if err != nil {
		g.Log().Errorf(ctx, "二次验证密钥无法解密 subject=%s id=%d error=%s", subject.AADTenant, subject.Id, safelog.DiagnosticError(err))
		return nil, accountMfaUnavailableError()
	}
	return secret, nil
}

// MatchMfaTotp 核对动态码：只接受上次用过的时间步之后的码（防重放）。
// 返回需要写回的列；不匹配时 ok 为 false。密钥无法解密时只写诊断日志，接口返回通用错误。
func MatchMfaTotp(ctx context.Context, subject MfaSubject, code string) (data g.Map, ok bool, err error) {
	if subject.MfaSecret == "" || !accountmfa.LooksLikeCode(code) {
		return nil, false, nil
	}
	secret, err := decryptMfaSecret(ctx, subject)
	if err != nil {
		return nil, false, err
	}
	step, ok := accountmfa.Verify(secret, code, time.Now(), subject.MfaLastUsedStep)
	if !ok {
		return nil, false, nil
	}
	return g.Map{dao.AdminUser.Columns().MfaLastUsedStep: step}, true, nil
}

// MatchMfaCode 核对已开启主体提交的动态码，allowRecovery 时也接受恢复码。通过时返回要在同一事务里写回的列
// （用过的时间步，或删掉用掉的恢复码），保证同一个码只能用一次；usedRecovery 表示用的是恢复码。
func MatchMfaCode(ctx context.Context, subject MfaSubject, code string, allowRecovery bool) (data g.Map, usedRecovery, ok bool, err error) {
	code = strings.TrimSpace(code)
	if !subject.Enabled() || code == "" {
		return nil, false, false, nil
	}
	data, matched, err := MatchMfaTotp(ctx, subject, code)
	if err != nil || matched {
		return data, false, matched, err
	}
	if !allowRecovery {
		return nil, false, false, nil
	}
	hashes := subject.RecoveryHashes()
	index, matched, err := accountmfa.MatchRecoveryCode(ctx, subject.AADTenant, subject.Id, hashes, code)
	if err != nil || !matched {
		return nil, false, false, err
	}
	remaining := slices.Delete(slices.Clone(hashes), index, index+1)
	return g.Map{dao.AdminUser.Columns().MfaRecoveryCodes: RecoveryCodesJSON(remaining)}, true, true, nil
}

// NewMfaSecret 生成新的 TOTP 密钥，返回明文（只用于生成扫码链接）和要保存的信封。
// 没有配置加密主密钥时返回 envelope.ErrMasterKeyMissing。
func NewMfaSecret(ctx context.Context, aadTenant string, id int64) ([]byte, string, error) {
	secret, err := accountmfa.GenerateSecret()
	if err != nil {
		return nil, "", err
	}
	sealed, err := envelope.Encrypt(ctx, secret, mfaSecretBinding(aadTenant, id))
	if err != nil {
		return nil, "", err
	}
	return secret, sealed, nil
}

// NewMfaRecoveryCodes 生成一组新的恢复码，返回明文（只给用户看一次）和要保存的哈希 JSON。
func NewMfaRecoveryCodes(ctx context.Context, aadTenant string, id int64) ([]string, string, error) {
	codes, hashes, err := newMfaRecoveryCodes(ctx, aadTenant, id)
	if err != nil {
		return nil, "", err
	}
	return codes, RecoveryCodesJSON(hashes), nil
}

// newMfaRecoveryCodes 生成一组新的恢复码，返回明文和每个码的哈希。
func newMfaRecoveryCodes(ctx context.Context, aadTenant string, id int64) ([]string, []string, error) {
	codes, err := accountmfa.GenerateRecoveryCodes()
	if err != nil {
		return nil, nil, err
	}
	hashes := make([]string, 0, len(codes))
	for _, code := range codes {
		hash, err := accountmfa.HashRecoveryCode(ctx, aadTenant, id, code)
		if err != nil {
			return nil, nil, err
		}
		hashes = append(hashes, hash)
	}
	return codes, hashes, nil
}

// ClearedMfaColumns 是关闭或重置二次验证时写入的值：清空密钥、开启时间、恢复码和防重放记录。
func ClearedMfaColumns() g.Map {
	return ClearedAccountMfaColumns()
}
