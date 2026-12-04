package system

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/security/accountmfa"
	"vogo/internal/security/safelog"
)

// MfaSubject 是二次验证（TOTP）的主体和它的四列：后台账号（admin_user）和会员（tenant_member）的列名相同。
// 密钥密文和恢复码哈希绑定 AADTenant 和 Id：后台账号用租户 ID，会员用 MemberMfaTenant 加前缀，两类主体的密文不能互换。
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

// MfaKeyring 读取二次验证密钥；配置错误只写诊断日志，接口不返回密钥细节。
func MfaKeyring(ctx context.Context) (accountmfa.Keyring, error) {
	return accountMfaKeyring(ctx)
}

// MatchMfaTotp 核对动态码：只接受上次用过的时间步之后的码（防重放）。密文由旧密钥加密时一并改用主密钥重新加密。
// 返回需要写回的列；不匹配时 ok 为 false。密钥无法解密时只写诊断日志，接口返回通用错误。
func MatchMfaTotp(ctx context.Context, keyring accountmfa.Keyring, subject MfaSubject, code string) (data g.Map, ok bool, err error) {
	if subject.MfaSecret == "" || !accountmfa.LooksLikeCode(code) {
		return nil, false, nil
	}
	secret, rotate, err := accountmfa.DecryptSecret(keyring, subject.AADTenant, subject.Id, subject.MfaSecret)
	if err != nil {
		g.Log().Errorf(ctx, "二次验证密钥无法解密 subject=%s id=%d error=%s", subject.AADTenant, subject.Id, safelog.DiagnosticError(err))
		return nil, false, accountMfaUnavailableError()
	}
	step, ok := accountmfa.Verify(secret, code, time.Now(), subject.MfaLastUsedStep)
	if !ok {
		return nil, false, nil
	}
	columns := dao.AdminUser.Columns()
	data = g.Map{columns.MfaLastUsedStep: step}
	if rotate {
		sealed, encryptErr := accountmfa.EncryptSecret(keyring, subject.AADTenant, subject.Id, secret)
		if encryptErr != nil {
			return nil, false, encryptErr
		}
		data[columns.MfaSecret] = sealed
	}
	return data, true, nil
}

// MatchMfaCode 核对已开启主体提交的动态码，allowRecovery 时也接受恢复码。通过时返回要在同一事务里写回的列
// （用过的时间步，或删掉用掉的恢复码），保证同一个码只能用一次；usedRecovery 表示用的是恢复码。
func MatchMfaCode(ctx context.Context, keyring accountmfa.Keyring, subject MfaSubject, code string, allowRecovery bool) (data g.Map, usedRecovery, ok bool, err error) {
	code = strings.TrimSpace(code)
	if !subject.Enabled() || code == "" {
		return nil, false, false, nil
	}
	data, matched, err := MatchMfaTotp(ctx, keyring, subject, code)
	if err != nil || matched {
		return data, false, matched, err
	}
	if !allowRecovery {
		return nil, false, false, nil
	}
	hashes := subject.RecoveryHashes()
	index, matched := accountmfa.MatchRecoveryCode(keyring, subject.AADTenant, subject.Id, hashes, code)
	if !matched {
		return nil, false, false, nil
	}
	remaining := slices.Delete(slices.Clone(hashes), index, index+1)
	return g.Map{dao.AdminUser.Columns().MfaRecoveryCodes: recoveryCodesJSON(remaining)}, true, true, nil
}

// NewMfaSecret 生成新的 TOTP 密钥，返回明文（只用于生成扫码链接）和要保存的密文。
func NewMfaSecret(keyring accountmfa.Keyring, aadTenant string, id int64) ([]byte, string, error) {
	secret, err := accountmfa.GenerateSecret()
	if err != nil {
		return nil, "", err
	}
	sealed, err := accountmfa.EncryptSecret(keyring, aadTenant, id, secret)
	if err != nil {
		return nil, "", err
	}
	return secret, sealed, nil
}

// NewMfaRecoveryCodes 生成一组新的恢复码，返回明文（只给用户看一次）和要保存的哈希 JSON。
func NewMfaRecoveryCodes(keyring accountmfa.Keyring, aadTenant string, id int64) ([]string, string, error) {
	codes, err := accountmfa.GenerateRecoveryCodes()
	if err != nil {
		return nil, "", err
	}
	hashes := make([]string, 0, len(codes))
	for _, code := range codes {
		hash, err := accountmfa.HashRecoveryCode(keyring, aadTenant, id, code)
		if err != nil {
			return nil, "", err
		}
		hashes = append(hashes, hash)
	}
	return codes, recoveryCodesJSON(hashes), nil
}

// ClearedMfaColumns 是关闭或重置二次验证时写入的值：清空密钥、开启时间、恢复码和防重放记录。
func ClearedMfaColumns() g.Map {
	return clearedAccountMfaColumns()
}
