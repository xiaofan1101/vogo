// Package captcha 是登录、找回密码等匿名入口共用的图形验证码：服务端生成 PNG，Redis 只存答案的哈希，
// 有效期 2 分钟，无论校验对错用一次就作废，校验不区分大小写；签发按客户端 IP 限流。
package captcha

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/clientip"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
)

const (
	// AnswerLength 是验证码字符数。
	AnswerLength = 5
	// TTL 是验证码的有效期。
	TTL = 2 * time.Minute
	// IssueLimitPerMinute 是同一 IP（IPv6 按 /64）每分钟最多获取的验证码张数。
	IssueLimitPerMinute = 30

	idBytes       = 16
	maxIDLength   = 64
	keyPrefix     = "vogo:captcha:answer:"
	rateKeyPrefix = "vogo:captcha:issue-rate:"
	imagePrefix   = "data:image/png;base64,"
)

// Challenge 是返回给浏览器的一张验证码：ID 随登录请求提交，Image 是可直接放进 <img src> 的 data URL。
type Challenge struct {
	ID    string
	Image string
}

// takeScript 原子地读出并删除答案哈希：同一张验证码只能被校验一次，并发提交也只有一个请求读到。
const takeScript = `local v=redis.call('GET',KEYS[1]);if v then redis.call('DEL',KEYS[1]) end;return v`

// rateScript 是固定窗口计数：第一次计数时设置过期时间。
const rateScript = `local n=redis.call('INCR',KEYS[1]);if n==1 then redis.call('EXPIRE',KEYS[1],ARGV[1]) end;return n`

// RequiredError 是“需要验证码但没有提交”的错误（错误码 captcha_required）。
func RequiredError() error {
	return inputerror.New(consts.CodeCaptchaRequired, "captcha.required")
}

// InvalidError 是“验证码错误或已失效”的错误（错误码 captcha_invalid）。
func InvalidError() error {
	return inputerror.New(consts.CodeCaptchaInvalid, "captcha.invalid")
}

// Issue 生成一张验证码。同一 IP 每分钟最多 IssueLimitPerMinute 张，超过时返回限流错误。
func Issue(ctx context.Context) (Challenge, error) {
	if err := issueRate(ctx); err != nil {
		return Challenge{}, err
	}
	answer, err := randomAnswer()
	if err != nil {
		return Challenge{}, err
	}
	return issueWithAnswer(ctx, answer)
}

// IssueForTest 按给定答案生成一张验证码，和 Issue 存的一样（只存答案的哈希）。给在测试进程里起服务、
// 要按真实流程提交验证码的测试（接口巡检）用；只能在测试进程里调用。
func IssueForTest(ctx context.Context, answer string) (Challenge, error) {
	if !testing.Testing() {
		panic("captcha.IssueForTest is only for test binaries")
	}
	return issueWithAnswer(ctx, answer)
}

func issueWithAnswer(ctx context.Context, answer string) (Challenge, error) {
	image, err := render(answer)
	if err != nil {
		return Challenge{}, err
	}
	id, err := randomID()
	if err != nil {
		return Challenge{}, err
	}
	if _, err = g.Redis().Do(ctx, "SET", keyPrefix+id, answerHash(id, answer), "EX", int(TTL/time.Second)); err != nil {
		g.Log().Warningf(ctx, "保存图形验证码失败 error=%s", safelog.DiagnosticError(err))
		return Challenge{}, unavailableError()
	}
	return Challenge{ID: id, Image: imagePrefix + base64.StdEncoding.EncodeToString(image)}, nil
}

// Verify 校验并作废一张验证码：无论对错都只能用一次，过期或不存在按错误处理。没有提交验证码 ID 时返回 RequiredError。
func Verify(ctx context.Context, captchaID, answer string) error {
	captchaID = strings.TrimSpace(captchaID)
	if captchaID == "" {
		return RequiredError()
	}
	if len(captchaID) > maxIDLength || !validID(captchaID) {
		return InvalidError()
	}
	value, err := g.Redis().Do(ctx, "EVAL", takeScript, 1, keyPrefix+captchaID)
	if err != nil {
		g.Log().Warningf(ctx, "读取图形验证码失败 error=%s", safelog.DiagnosticError(err))
		return unavailableError()
	}
	stored := value.String()
	answer = strings.TrimSpace(answer)
	if value.IsNil() || stored == "" || answer == "" {
		return InvalidError()
	}
	if subtle.ConstantTimeCompare([]byte(stored), []byte(answerHash(captchaID, answer))) != 1 {
		return InvalidError()
	}
	return nil
}

// answerHash 是 Redis 中保存的值：绑定验证码 ID，统一转成大写后做 SHA-256，Redis 里看不到答案。
func answerHash(id, answer string) string {
	sum := sha256.Sum256([]byte("vogo:captcha:v1\x00" + id + "\x00" + strings.ToUpper(strings.TrimSpace(answer))))
	return hex.EncodeToString(sum[:])
}

func issueRate(ctx context.Context) error {
	bucket := clientip.Bucket(bizctx.ClientIP(ctx))
	sum := sha256.Sum256([]byte(bucket))
	value, err := g.Redis().Do(ctx, "EVAL", rateScript, 1, rateKeyPrefix+hex.EncodeToString(sum[:]), 60)
	if err != nil {
		g.Log().Warningf(ctx, "图形验证码限流计数失败 error=%s", safelog.DiagnosticError(err))
		return unavailableError()
	}
	if value.Int() > IssueLimitPerMinute {
		return inputerror.New(consts.CodeTooManyRequests, "captcha.too_frequent")
	}
	return nil
}

func unavailableError() error {
	return inputerror.New(consts.CodeRedisError, "captcha.unavailable")
}

func randomAnswer() (string, error) {
	limit := big.NewInt(int64(len(alphabet)))
	answer := make([]byte, AnswerLength)
	for index := range answer {
		value, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", gerror.Wrap(err, "generate captcha answer")
		}
		answer[index] = alphabet[value.Int64()]
	}
	return string(answer), nil
}

func randomID() (string, error) {
	raw := make([]byte, idBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", gerror.Wrap(err, "generate captcha id")
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// validID 只接受 base64url 字符，避免把任意字符串拼进 Redis 键。
func validID(id string) bool {
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
