package accountmfa

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"math/big"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/envelope"
)

const (
	// RecoveryCodeCount 是每次生成的恢复码个数。
	RecoveryCodeCount = 10
	// recoveryCodeGroup 是恢复码每段的字符数，格式为 xxxx-xxxx。
	recoveryCodeGroup = 4
	recoveryCodeChars = recoveryCodeGroup * 2
)

// recoveryAlphabet 去掉了容易看错的 0、O、1、I、L；31 个字符、8 位约 39.6 位熵，登录第二步另有尝试次数和失败锁定限制。
const recoveryAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

// GenerateRecoveryCodes 生成一组新的恢复码（明文只在生成时返回给用户一次）。
func GenerateRecoveryCodes() ([]string, error) {
	codes := make([]string, 0, RecoveryCodeCount)
	seen := make(map[string]struct{}, RecoveryCodeCount)
	limit := big.NewInt(int64(len(recoveryAlphabet)))
	for len(codes) < RecoveryCodeCount {
		var builder strings.Builder
		for i := range recoveryCodeChars {
			if i == recoveryCodeGroup {
				builder.WriteByte('-')
			}
			index, err := rand.Int(rand.Reader, limit)
			if err != nil {
				return nil, gerror.Wrap(err, "generate recovery code")
			}
			builder.WriteByte(recoveryAlphabet[index.Int64()])
		}
		code := builder.String()
		if _, duplicated := seen[code]; duplicated {
			continue
		}
		seen[code] = struct{}{}
		codes = append(codes, code)
	}
	return codes, nil
}

// NormalizeRecoveryCode 把用户输入规范成 8 个大写字符：忽略大小写、连字符和空格；格式不对时返回空串。
func NormalizeRecoveryCode(input string) string {
	var builder strings.Builder
	for _, r := range strings.ToUpper(input) {
		if r == '-' || r == ' ' {
			continue
		}
		if !strings.ContainsRune(recoveryAlphabet, r) {
			return ""
		}
		builder.WriteRune(r)
	}
	if builder.Len() != recoveryCodeChars {
		return ""
	}
	return builder.String()
}

// RecoveryCodePurpose 是恢复码哈希的签名用途：用签名密钥派生的子密钥做 HMAC，只拿到数据库也无法离线穷举恢复码。
// 签名密钥换主密钥时不变，已存的哈希一直能核对。
const RecoveryCodePurpose = "account_mfa.recovery_code"

// HashRecoveryCode 返回恢复码的存储值：绑定租户标识和账号编号的 HMAC-SHA256（十六进制）。
// 没有配置加密主密钥时返回 envelope.ErrMasterKeyMissing。
func HashRecoveryCode(ctx context.Context, tenantID string, userID int64, code string) (string, error) {
	normalized := NormalizeRecoveryCode(code)
	if normalized == "" {
		return "", gerror.New("invalid recovery code")
	}
	return recoveryMAC(ctx, tenantID, userID, normalized)
}

// MatchRecoveryCode 在已存的哈希里查找用户输入的恢复码，返回命中的下标；每个哈希都比较一遍。
func MatchRecoveryCode(ctx context.Context, tenantID string, userID int64, stored []string, input string) (int, bool, error) {
	normalized := NormalizeRecoveryCode(input)
	if normalized == "" {
		return -1, false, nil
	}
	expected, err := recoveryMAC(ctx, tenantID, userID, normalized)
	if err != nil {
		return -1, false, err
	}
	matched := -1
	for index, value := range stored {
		if hmac.Equal([]byte(expected), []byte(value)) && matched < 0 {
			matched = index
		}
	}
	return matched, matched >= 0, nil
}

func recoveryMAC(ctx context.Context, tenantID string, userID int64, normalized string) (string, error) {
	return envelope.MAC(ctx, RecoveryCodePurpose, tenantID, strconv.FormatInt(userID, 10), normalized)
}
