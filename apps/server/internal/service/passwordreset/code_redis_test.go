package passwordreset

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// newCodeTestSubject 准备 Redis 测试：返回一个不与其他测试共用的账号标识，测试结束删除它的键。
// 签名子密钥来自测试二进制自带的内存主密钥，不需要另外准备。
func newCodeTestSubject(t *testing.T) (context.Context, Subject) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires Redis integration service")
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("203.0.113.%d", snowflake.GenID()%250)})
	subject := Subject{Realm: RealmAdmin, TenantID: "default", Account: fmt.Sprintf("reset_%d", snowflake.GenID())}
	t.Cleanup(func() {
		digest, err := subjectDigest(ctx, subject)
		if err != nil {
			return
		}
		for _, kind := range []string{"code", "cooldown", "daily"} {
			_, _ = g.Redis().Do(context.Background(), "DEL", subjectKey(digest, kind))
		}
	})
	return ctx, subject
}

// testSubjectKey 返回账号某类数据在 Redis 里的键名。
func testSubjectKey(t *testing.T, ctx context.Context, subject Subject, kind string) string {
	t.Helper()
	digest, err := subjectDigest(ctx, subject)
	if err != nil {
		t.Fatal(err)
	}
	return subjectKey(digest, kind)
}

// 同一账号 60 秒内只能发一次；计数窗口内最多 DailyLimit 次，超过后即使冷却结束也不能再发。
func TestReserveEnforcesCooldownAndDailyLimitRedis(t *testing.T) {
	ctx, subject := newCodeTestSubject(t)
	if err := Reserve(ctx, subject); err != nil {
		t.Fatalf("first send must be allowed: %v", err)
	}
	if err := Reserve(ctx, subject); !errors.Is(err, ErrTooFrequent) {
		t.Fatalf("a second send inside the cooldown must be rejected, got %v", err)
	}
	cooldown := testSubjectKey(t, ctx, subject, "cooldown")
	for sent := 1; sent < DailyLimit; sent++ {
		if _, err := g.Redis().Do(ctx, "DEL", cooldown); err != nil {
			t.Fatal(err)
		}
		if err := Reserve(ctx, subject); err != nil {
			t.Fatalf("send %d after the cooldown must be allowed: %v", sent+1, err)
		}
	}
	if _, err := g.Redis().Do(ctx, "DEL", cooldown); err != nil {
		t.Fatal(err)
	}
	if err := Reserve(ctx, subject); !errors.Is(err, ErrTooFrequent) {
		t.Fatalf("send %d must exceed the daily limit, got %v", DailyLimit+1, err)
	}
}

// 验证码一次有效：核对不消费，消费后同一验证码不能再用。
func TestCodeIsSingleUseRedis(t *testing.T) {
	ctx, subject := newCodeTestSubject(t)
	code, err := Issue(ctx, subject, 42)
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		t.Fatalf("code must be 6 digits, got %d characters", len(code))
	}
	if err := Verify(ctx, subject, 42, code); err != nil {
		t.Fatalf("verify must accept the issued code: %v", err)
	}
	if err := Consume(ctx, subject, 42, code); err != nil {
		t.Fatalf("consume must accept the issued code: %v", err)
	}
	if err := Consume(ctx, subject, 42, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("a consumed code must not be accepted again, got %v", err)
	}
	if err := Verify(ctx, subject, 42, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("a consumed code must not verify, got %v", err)
	}
}

// 输错 MaxAttempts 次后验证码作废，之后输入正确的验证码也不通过。
func TestCodeIsInvalidatedAfterTooManyWrongAttemptsRedis(t *testing.T) {
	ctx, subject := newCodeTestSubject(t)
	code, err := Issue(ctx, subject, 7)
	if err != nil {
		t.Fatal(err)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for attempt := 1; attempt <= MaxAttempts; attempt++ {
		if err := Verify(ctx, subject, 7, wrong); !errors.Is(err, ErrInvalidCode) {
			t.Fatalf("wrong attempt %d must fail, got %v", attempt, err)
		}
	}
	if err := Verify(ctx, subject, 7, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("the right code must be rejected after %d wrong attempts, got %v", MaxAttempts, err)
	}
}

// 验证码过期后不能使用；验证码绑定账号 ID，换一个账号 ID（账号删除后重建）不能使用。
func TestCodeExpiresAndIsBoundToTheAccountRedis(t *testing.T) {
	ctx, subject := newCodeTestSubject(t)
	code, err := Issue(ctx, subject, 9)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(ctx, subject, 10, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("a code issued for another account id must be rejected, got %v", err)
	}
	other := subject
	other.TenantID = "another_tenant"
	if err := Verify(ctx, other, 9, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("a code issued in another tenant must be rejected, got %v", err)
	}
	codeKey := testSubjectKey(t, ctx, subject, "code")
	ttl, err := g.Redis().Do(ctx, "PTTL", codeKey)
	if err != nil {
		t.Fatal(err)
	}
	if ttl.Int64() <= 0 || ttl.Int64() > CodeTTL.Milliseconds() {
		t.Fatalf("code must expire within %s, ttl=%dms", CodeTTL, ttl.Int64())
	}
	if _, err := g.Redis().Do(ctx, "PEXPIRE", codeKey, 1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := Verify(ctx, subject, 9, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("an expired code must be rejected, got %v", err)
	}
}

// 来源 IP 段超过限额后拒绝，不同动作分开计数。
func TestLimitIPRejectsBeyondTheLimitRedis(t *testing.T) {
	ctx, _ := newCodeTestSubject(t)
	action := fmt.Sprintf("test-%d", snowflake.GenID())
	for i := 1; i <= 3; i++ {
		if err := LimitIP(ctx, RealmMember, action, 3, time.Minute); err != nil {
			t.Fatalf("request %d within the limit must pass: %v", i, err)
		}
	}
	if err := LimitIP(ctx, RealmMember, action, 3, time.Minute); !errors.Is(err, ErrTooFrequent) {
		t.Fatalf("request beyond the limit must be rejected, got %v", err)
	}
	if err := LimitIP(ctx, RealmMember, action+"-other", 3, time.Minute); err != nil {
		t.Fatalf("another action must be counted separately: %v", err)
	}
}

// 邮件正文带验证码和有效期，不带账号信息；验证邮箱的邮件不用找回密码的措辞。
func TestEmailMessageCarriesTheCodeAndValidity(t *testing.T) {
	zh := withLanguage(i18n.ZhCN)
	subject, content := emailMessage(zh, RealmMember, "123456")
	if subject != "找回密码验证码" || !strings.Contains(content, "123456") || !strings.Contains(content, "10 分钟") {
		t.Fatalf("unexpected email message: %q / %q", subject, content)
	}
	subject, content = emailMessage(zh, RealmMemberEmail, "654321")
	if subject != "验证邮箱" || !strings.Contains(content, "654321") || !strings.Contains(content, "10 分钟") ||
		strings.Contains(subject+content, "找回登录密码，验证码") || strings.Contains(subject, "找回密码") {
		t.Fatalf("email verification must have its own wording: %q / %q", subject, content)
	}
}

// 收件人就是发起请求的人：邮件和统一提示按请求语言生成。
func TestEmailMessageAndSentMessageFollowTheRequestLanguage(t *testing.T) {
	en := withLanguage(i18n.EnUS)
	subject, content := emailMessage(en, RealmMember, "123456")
	if subject != "Password reset verification code" || !strings.Contains(content, "123456") || !strings.Contains(content, "10 minutes") {
		t.Fatalf("unexpected English email message: %q / %q", subject, content)
	}
	subject, content = emailMessage(en, RealmMemberEmail, "654321")
	if subject != "Verify your email" || !strings.Contains(content, "654321") || !strings.Contains(content, "10 minutes") {
		t.Fatalf("unexpected English verification email: %q / %q", subject, content)
	}
	if got := SentMessage(withLanguage(i18n.ZhCN)); got != "如果账号存在且已绑定该方式，验证码已发送" {
		t.Fatalf("中文统一提示 = %q", got)
	}
	if got := SentMessage(en); got != "If the account exists and has this method linked, a verification code has been sent." {
		t.Fatalf("English uniform message = %q", got)
	}
}

func withLanguage(lang i18n.Lang) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
}

// 验证邮箱的验证码绑定目标邮箱：换一个邮箱不能通过；同一账号为另一个邮箱重新获取后，旧验证码作废。
func TestCodeIsBoundToTheTargetRedis(t *testing.T) {
	ctx, subject := newCodeTestSubject(t)
	subject.Realm = RealmMemberEmail
	subject.Target = "first@example.com"
	first, err := Issue(ctx, subject, 11)
	if err != nil {
		t.Fatal(err)
	}
	other := subject
	other.Target = "second@example.com"
	if err := Verify(ctx, other, 11, first); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("a code issued for another address must be rejected, got %v", err)
	}
	second, err := Issue(ctx, other, 11)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(ctx, subject, 11, first); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("a new code for another address must replace the earlier one, got %v", err)
	}
	if err := Consume(ctx, other, 11, second); err != nil {
		t.Fatalf("the latest code must work for its own address: %v", err)
	}
}
