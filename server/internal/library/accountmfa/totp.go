// Package accountmfa 是二次验证用到的算法：TOTP（RFC 6238 / RFC 4226）和恢复码。TOTP 密钥用信封加密存储
// （用途 SecretPurpose），恢复码存签名密钥派生的 HMAC。不依赖数据库，业务流程在 service/system/credential 和 user。
package accountmfa

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"hash"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
)

const (
	// SecretBytes 是 TOTP 密钥的随机字节数（RFC 4226 建议至少 128 位，这里用 SHA1 的块长 160 位）。
	SecretBytes = 20
	// CodeDigits 是验证码位数。
	CodeDigits = 6
	// StepSeconds 是一个时间步的秒数。
	StepSeconds = 30
	// SkewSteps 是验证时允许前后偏差的时间步数，容忍手机与服务器的时钟误差。
	SkewSteps = 1
	// SecretPurpose 是 TOTP 密钥密文（mfa_secret 列）的信封用途；密文还绑定主体的租户标识和编号，搬到别的账号解不开。
	SecretPurpose = "account_mfa.secret"
)

// secretEncoding 是认证器 App 通用的 base32 写法：大写、不带填充。
var secretEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateSecret 生成一个新的 TOTP 密钥。
func GenerateSecret() ([]byte, error) {
	secret := make([]byte, SecretBytes)
	if _, err := rand.Read(secret); err != nil {
		return nil, gerror.Wrap(err, "generate TOTP secret")
	}
	return secret, nil
}

// EncodeSecret 返回给用户手工录入的 base32 密钥。
func EncodeSecret(secret []byte) string {
	return secretEncoding.EncodeToString(secret)
}

// KeyURI 返回认证器 App 扫码用的 otpauth 地址；issuer 是系统名称，account 是“用户名@租户”。
func KeyURI(issuer, account string, secret []byte) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	query := url.Values{}
	query.Set("secret", EncodeSecret(secret))
	query.Set("issuer", issuer)
	query.Set("algorithm", "SHA1")
	query.Set("digits", strconv.Itoa(CodeDigits))
	query.Set("period", strconv.Itoa(StepSeconds))
	return "otpauth://totp/" + label + "?" + query.Encode()
}

// StepAt 返回 t 所在的时间步（Unix 秒 / 30）。
func StepAt(t time.Time) int64 {
	return t.Unix() / StepSeconds
}

// CodeAt 返回密钥在指定时间步的 6 位验证码。
func CodeAt(secret []byte, step int64) string {
	return hotp(sha1.New, secret, uint64(step), CodeDigits)
}

// Verify 核对 6 位验证码：只接受当前时间步及前后各 SkewSteps 步、且大于 lastUsedStep 的步，
// 同一时间步的码（以及更早步的码）用过一次后不能再用。通过时返回匹配的时间步，调用方保存为新的 lastUsedStep。
// 每个候选步都比较一遍，耗时不随哪一步匹配而变化。
func Verify(secret []byte, code string, now time.Time, lastUsedStep int64) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != CodeDigits || !allDigits(code) || len(secret) == 0 {
		return 0, false
	}
	current := StepAt(now)
	var matched int64
	found := false
	for step := current - SkewSteps; step <= current+SkewSteps; step++ {
		equal := subtle.ConstantTimeCompare([]byte(CodeAt(secret, step)), []byte(code)) == 1
		if equal && step > lastUsedStep && !found {
			matched, found = step, true
		}
	}
	return matched, found
}

// LooksLikeCode 判断输入是不是 6 位数字验证码（否则按恢复码处理）。
func LooksLikeCode(value string) bool {
	value = strings.TrimSpace(value)
	return len(value) == CodeDigits && allDigits(value)
}

// hotp 是 RFC 4226 的 HOTP：HMAC 后按动态截断取 31 位，再对 10^digits 取模。
func hotp(newHash func() hash.Hash, secret []byte, counter uint64, digits int) string {
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], counter)
	mac := hmac.New(newHash, secret)
	_, _ = mac.Write(message[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	modulo := uint32(1)
	for range digits {
		modulo *= 10
	}
	return fmt.Sprintf("%0*d", digits, value%modulo)
}

func allDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
