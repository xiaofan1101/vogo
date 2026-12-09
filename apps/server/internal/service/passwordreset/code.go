// Package passwordreset 实现后台用户和会员共用的找回密码验证码：生成、限频、核对和一次性消费。
// 会员在会员中心验证新邮箱时也使用同一套验证码规则（RealmMemberEmail）。
// 验证码只以 HMAC 的形式存在 Redis，明文只出现在发给用户的邮件或短信里。
package passwordreset

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/clientip"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/safelog"
)

// 验证码规则：后台用户和会员一致。
const (
	// CodeTTL 是验证码有效期。
	CodeTTL = 10 * time.Minute
	// MaxAttempts 是同一个验证码允许输错的次数，输错满这个次数验证码作废。
	MaxAttempts = 5
	// ResendInterval 是同一账号两次发送之间的最短间隔。
	ResendInterval = 60 * time.Second
	// DailyLimit 是同一账号在 DailyWindow 内最多发送的次数。
	DailyLimit = 10
	// DailyWindow 是发送次数的计数窗口：从当天第一次发送起算 24 小时。
	DailyWindow = 24 * time.Hour
)

// SentMessage 返回发送验证码后的统一提示（按请求语言）：无论账号是否存在、是否绑定该方式都相同。
func SentMessage(ctx context.Context) string {
	return i18n.T(ctx, "password_reset.code_sent", nil)
}

// Realm 区分验证码的用途：后台用户找回密码、会员找回密码、会员验证新邮箱；各 Realm 的验证码和发送计数互不相通。
const (
	RealmAdmin       = "admin"
	RealmMember      = "member"
	RealmMemberEmail = "member_email"
)

var (
	// ErrTooFrequent 表示发送或提交过于频繁。频率按提交的账号标识和来源 IP 计数，与账号是否存在无关。
	ErrTooFrequent = errors.New("password reset requested too frequently")
	// ErrInvalidCode 表示验证码错误、已过期、已使用或已因输错过多作废。
	ErrInvalidCode = errors.New("password reset code is invalid or expired")
	// ErrUnavailable 表示 Redis 或签名密钥不可用，无法处理找回密码。未配置加密主密钥时返回 envelope.ErrMasterKeyMissing。
	ErrUnavailable = errors.New("password reset is unavailable")
)

// Subject 是验证码针对的账号标识：Account 是用户提交并规范化后的用户名或手机号（验证邮箱时是会员 ID）。
// Target 是验证码绑定的目标（验证邮箱时是待验证的新邮箱）：只参与验证码 MAC，不影响发送计数和验证码的存放位置，
// 所以同一账号换一个目标重新获取验证码，旧验证码随之作废。
type Subject struct {
	Realm    string
	TenantID string
	Account  string
	Target   string
}

const keyPrefix = "vogo:pwreset:"

// 签名用途：Redis 键名里的账号摘要、验证码校验值、来源 IP 段计数键各用一把签名子密钥，互不通用。
const (
	subjectPurpose = "password_reset.subject"
	codePurpose    = "password_reset.code"
	ipPurpose      = "password_reset.ip"
)

// reserveScript 在冷却期内返回 0，超过计数窗口上限返回 -1，否则占用一次发送名额并返回 1。
const reserveScript = `if redis.call('EXISTS',KEYS[1])==1 then return 0 end
local n=tonumber(redis.call('GET',KEYS[2]) or '0')
if n>=tonumber(ARGV[2]) then return -1 end
if redis.call('INCR',KEYS[2])==1 then redis.call('EXPIRE',KEYS[2],ARGV[3]) end
redis.call('SET',KEYS[1],'1','EX',ARGV[1])
return 1`

// issueScript 用新验证码替换旧的，输错次数清零。
const issueScript = `redis.call('DEL',KEYS[1])
redis.call('HSET',KEYS[1],'mac',ARGV[1],'attempts','0')
redis.call('EXPIRE',KEYS[1],ARGV[2])
return 1`

// verifyScript 核对验证码但不消费：没有验证码返回 -1，正确返回 1；错误时累计输错次数，满上限删除验证码并返回 0。
const verifyScript = `local mac=redis.call('HGET',KEYS[1],'mac')
if not mac then return -1 end
if mac==ARGV[1] then return 1 end
local n=redis.call('HINCRBY',KEYS[1],'attempts',1)
if n>=tonumber(ARGV[2]) then redis.call('DEL',KEYS[1]) end
return 0`

// consumeScript 只在验证码仍然有效且一致时删除它并返回 1；并发提交只有一个能消费成功。
const consumeScript = `local mac=redis.call('HGET',KEYS[1],'mac')
if mac and mac==ARGV[1] then redis.call('DEL',KEYS[1]) return 1 end
return 0`

// ipLimitScript 在窗口内累计一次请求并返回累计次数。
const ipLimitScript = `local n=redis.call('INCR',KEYS[1])
if n==1 then redis.call('EXPIRE',KEYS[1],ARGV[1]) end
return n`

// evalInt 执行 Lua 脚本并返回整数结果。
func evalInt(ctx context.Context, script string, keys []string, args ...any) (int, error) {
	params := make([]any, 0, 3+len(keys)+len(args))
	params = append(params, script, len(keys))
	for _, key := range keys {
		params = append(params, key)
	}
	params = append(params, args...)
	value, err := g.Redis().Do(ctx, "EVAL", params...)
	if err != nil {
		g.Log().Errorf(ctx, "执行密码重置验证码 Redis 脚本失败 error=%s", safelog.DiagnosticError(err))
		return 0, ErrUnavailable
	}
	return value.Int(), nil
}

// mac 用某个用途的签名子密钥算 HMAC。未配置加密主密钥时原样返回 envelope.ErrMasterKeyMissing，其余失败报 ErrUnavailable。
func mac(ctx context.Context, purpose string, fields ...string) (string, error) {
	value, err := envelope.MAC(ctx, purpose, fields...)
	if err == nil || errors.Is(err, envelope.ErrMasterKeyMissing) {
		return value, err
	}
	g.Log().Errorf(ctx, "密码重置签名密钥不可用 purpose=%s error=%s", purpose, safelog.DiagnosticError(err))
	return "", ErrUnavailable
}

// subjectDigest 用 HMAC 隐去 Redis 键名里的租户和账号，不同 realm 的摘要互不重合。
func subjectDigest(ctx context.Context, subject Subject) (string, error) {
	return mac(ctx, subjectPurpose, subject.Realm, subject.TenantID, subject.Account)
}

// subjectKey 是账号某类数据（code、cooldown、daily）在 Redis 里的键名。
func subjectKey(digest, kind string) string {
	return keyPrefix + kind + ":" + digest
}

// codeMAC 把验证码绑定到账号标识、目标和账号 ID：账号被删除后重建，旧验证码不能用于新账号；换了目标的验证码也不能通过。
func codeMAC(ctx context.Context, subject Subject, principalID int64, code string) (string, error) {
	return mac(ctx, codePurpose, subject.Realm, subject.TenantID, subject.Account, subject.Target, strconv.FormatInt(principalID, 10), code)
}

// codeKeyAndMAC 返回账号验证码在 Redis 里的键名和提交的验证码的校验值。
func codeKeyAndMAC(ctx context.Context, subject Subject, principalID int64, code string) (string, string, error) {
	digest, err := subjectDigest(ctx, subject)
	if err != nil {
		return "", "", err
	}
	value, err := codeMAC(ctx, subject, principalID, code)
	if err != nil {
		return "", "", err
	}
	return subjectKey(digest, "code"), value, nil
}

// Reserve 占用一次发送名额：同一账号标识 ResendInterval 内只能发一次，DailyWindow 内最多 DailyLimit 次。
// 名额按提交的账号标识计数，账号不存在时同样计数，调用方据此无法区分账号是否存在。
func Reserve(ctx context.Context, subject Subject) error {
	digest, err := subjectDigest(ctx, subject)
	if err != nil {
		return err
	}
	result, err := evalInt(ctx, reserveScript, []string{subjectKey(digest, "cooldown"), subjectKey(digest, "daily")},
		int(ResendInterval/time.Second), DailyLimit, int(DailyWindow/time.Second))
	if err != nil {
		return err
	}
	if result != 1 {
		return ErrTooFrequent
	}
	return nil
}

// Issue 为账号签发一个新的 6 位验证码并返回明文；旧验证码随之作废。明文只交给投递方，不得写日志。
func Issue(ctx context.Context, subject Subject, principalID int64) (string, error) {
	code, err := memberoauth.OTP()
	if err != nil {
		return "", err
	}
	codeKey, codeValue, err := codeKeyAndMAC(ctx, subject, principalID, code)
	if err != nil {
		return "", err
	}
	if _, err := evalInt(ctx, issueScript, []string{codeKey}, codeValue, int(CodeTTL/time.Second)); err != nil {
		return "", err
	}
	return code, nil
}

// Verify 核对验证码但不消费。错误时累计输错次数，满 MaxAttempts 次验证码作废。
func Verify(ctx context.Context, subject Subject, principalID int64, code string) error {
	codeKey, codeValue, err := codeKeyAndMAC(ctx, subject, principalID, code)
	if err != nil {
		return err
	}
	result, err := evalInt(ctx, verifyScript, []string{codeKey}, codeValue, MaxAttempts)
	if err != nil {
		return err
	}
	if result != 1 {
		return ErrInvalidCode
	}
	return nil
}

// Consume 消费验证码：只有仍然有效且一致时才成功，之后同一验证码不能再用。
func Consume(ctx context.Context, subject Subject, principalID int64, code string) error {
	codeKey, codeValue, err := codeKeyAndMAC(ctx, subject, principalID, code)
	if err != nil {
		return err
	}
	result, err := evalInt(ctx, consumeScript, []string{codeKey}, codeValue)
	if err != nil {
		return err
	}
	if result != 1 {
		return ErrInvalidCode
	}
	return nil
}

// LimitIP 按来源 IP 段限制找回密码请求，防止同一来源轮换账号批量发送或猜测验证码。
func LimitIP(ctx context.Context, realm, action string, limit int, window time.Duration) error {
	digest, err := mac(ctx, ipPurpose, realm, action, clientip.Bucket(bizctx.ClientIP(ctx)))
	if err != nil {
		return err
	}
	count, err := evalInt(ctx, ipLimitScript, []string{keyPrefix + "ip:" + digest}, int(window/time.Second))
	if err != nil {
		return err
	}
	if count > limit {
		return ErrTooFrequent
	}
	return nil
}
