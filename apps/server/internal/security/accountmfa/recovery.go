package accountmfa

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"strconv"
	"strings"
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
				return nil, fmt.Errorf("generate recovery code: %w", err)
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

// HashRecoveryCode 返回恢复码的存储值“密钥编号:HMAC-SHA256”。用二次验证密钥做 HMAC，只拿到数据库也无法离线穷举恢复码；
// 带上密钥编号，轮换后旧密钥算出的哈希仍能核对。
func HashRecoveryCode(keyring Keyring, tenantID string, userID int64, code string) (string, error) {
	normalized := NormalizeRecoveryCode(code)
	if normalized == "" {
		return "", fmt.Errorf("invalid recovery code")
	}
	if !validKeyLength(keyring.Primary) {
		return "", fmt.Errorf("MFA AES key must contain 16, 24, or 32 bytes")
	}
	return keyring.PrimaryID + ":" + recoveryMAC(keyring.Primary, tenantID, userID, normalized), nil
}

// MatchRecoveryCode 在已存的哈希里查找用户输入的恢复码，返回命中的下标；每个哈希都比较一遍。
func MatchRecoveryCode(keyring Keyring, tenantID string, userID int64, stored []string, input string) (int, bool) {
	normalized := NormalizeRecoveryCode(input)
	if normalized == "" {
		return -1, false
	}
	matched := -1
	for index, value := range stored {
		keyID, digest, ok := strings.Cut(value, ":")
		if !ok {
			continue
		}
		key, known := keyring.keyByID(keyID)
		if !known || !validKeyLength(key) {
			continue
		}
		expected := recoveryMAC(key, tenantID, userID, normalized)
		if hmac.Equal([]byte(expected), []byte(digest)) && matched < 0 {
			matched = index
		}
	}
	return matched, matched >= 0
}

func recoveryMAC(key []byte, tenantID string, userID int64, normalized string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("vogo:account-mfa:recovery:v1\x00" + tenantID + "\x00" + strconv.FormatInt(userID, 10) + "\x00" + normalized))
	return hex.EncodeToString(mac.Sum(nil))
}
