package sms

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 验证码模板只能含 {{code}} 一个变量，否则可能把其他变量的值连同验证码一起发出去。
func TestVerificationCodeTemplateAcceptsOnlyTheCodeVariable(t *testing.T) {
	for content, want := range map[string]bool{
		"您的验证码是 {{code}}，10 分钟内有效。": true,
		"{{name}} 您好，验证码 {{code}}":  false,
		"没有变量":                      false,
	} {
		if got := verificationCodeTemplate(content); got != want {
			t.Errorf("verificationCodeTemplate(%q) = %v, want %v", content, got, want)
		}
	}
}

// 租户没有配置短信渠道时，找回密码短信不可用：发送明确失败，不写发送记录。
func TestVerificationCodeSMSRequiresChannelAndTemplatePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	ready, err := VerificationCodeSMSReady(ctx, tenantID, PasswordResetTemplateCode)
	if err != nil || ready {
		t.Fatalf("a tenant without an SMS channel must not be ready, got ready=%v err=%v", ready, err)
	}
	if err := SendVerificationCode(ctx, tenantID, "pwreset", PasswordResetTemplateCode, smsTestPhone, "123456"); err == nil || !strings.Contains(err.Error(), "短信渠道") {
		t.Fatalf("sending without an SMS channel must fail, got %v", err)
	}
	count, err := g.DB().GetValue(ctx, "SELECT count(*) FROM shared.sms_send_log WHERE tenant_id=$1", tenantID)
	if err != nil || count.Int() != 0 {
		t.Fatalf("no send log may be written, got %v (%v)", count, err)
	}
}
