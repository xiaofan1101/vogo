package sms

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// passwordResetCode 是测试里发送的验证码，用来检查它只出现在发出的短信里、不出现在发送记录里。
const passwordResetCode = "246810"

// enableTenantSmsChannel 给租户写入一条启用的 HTTP 网关短信渠道。渠道配置是信封密文，与后台保存渠道时的写法一样
// 用 envelope 加密；服务商调用由 installFakeSmsProvider 替换，网关地址只用来通过配置校验。数据随租户分区一起删除。
func enableTenantSmsChannel(t *testing.T, ctx context.Context, tenantID string) {
	t.Helper()
	channelID := snowflake.GenID()
	settings, err := envelope.EncryptJSONObject(ctx, tenantID, channelID, notificationchannel.NotificationChannelPurpose,
		map[string]any{"provider": "http", "endpoint": "https://sms.example.test/send", "token": "fixture-token"})
	if err != nil {
		t.Fatal(err)
	}
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.NotificationChannel.Ctx(ctx).TX(tx).Data(do.NotificationChannel{Id: channelID, TenantId: tenantID, Channel: "sms", Status: 1, Settings: gjson.New(settings)}).Insert()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// newPasswordResetSmsTenant 建一个启用了短信渠道、并建好只含 {{code}} 的找回密码模板的租户，返回操作上下文和租户号。
func newPasswordResetSmsTenant(t *testing.T) (context.Context, string) {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	enableTenantSmsChannel(t, ctx, tenantID)
	if _, err := New().TemplateCreate(ctx, &model.SmsTemplateCreateInput{Code: PasswordResetTemplateCode, Name: "找回密码",
		Content: "您的验证码是 {{code}}，10 分钟内有效。", Signature: "测试", Status: 1}); err != nil {
		t.Fatal(err)
	}
	return ctx, tenantID
}

// passwordResetSendLog 读出租户唯一一条发送记录；不是正好一条时测试失败。
func passwordResetSendLog(t *testing.T, tenantID string) gdb.Record {
	t.Helper()
	rows, err := g.DB().GetAll(context.Background(), `SELECT status,error,provider_message_id,template_snapshot,variables::text AS variables
		FROM shared.sms_send_log WHERE tenant_id=$1`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("the tenant has %d send logs, want exactly one", len(rows))
	}
	return rows[0]
}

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

// 渠道启用、找回密码模板就绪时短信找回密码可用。发出的短信带着验证码，发送记录里只留打码后的内容和变量，
// 发送成功后记录改成已发送：验证码一旦写进发送记录，能看发送记录的管理员就能替别人重置密码。
func TestVerificationCodeSMSSendsTheCodeButLogsItRedactedPostgres(t *testing.T) {
	ctx, tenantID := newPasswordResetSmsTenant(t)
	provider := installFakeSmsProvider(t)

	ready, err := VerificationCodeSMSReady(ctx, tenantID, PasswordResetTemplateCode)
	if err != nil || !ready {
		t.Fatalf("a tenant with an enabled channel and a code-only template must be ready, got ready=%v err=%v", ready, err)
	}
	if err = SendVerificationCode(ctx, tenantID, "pwreset", PasswordResetTemplateCode, smsTestPhone, passwordResetCode); err != nil {
		t.Fatal(err)
	}

	if provider.calls != 1 || !strings.Contains(provider.lastContent, passwordResetCode) {
		t.Fatalf("the provider got %d calls with %q, want one SMS carrying the code", provider.calls, provider.lastContent)
	}
	record := passwordResetSendLog(t, tenantID)
	if record["status"].String() != "sent" || record["provider_message_id"].String() != fakeSmsProviderMessageID {
		t.Fatalf("the send log is %s with message id %q, want sent with the provider's message id", record["status"], record["provider_message_id"])
	}
	for _, column := range []string{"template_snapshot", "variables"} {
		if value := record[column].String(); strings.Contains(value, passwordResetCode) || !strings.Contains(value, redactedCode) {
			t.Errorf("the send log %s is %q, want the code redacted", column, value)
		}
	}
}

// 服务商明确拒绝时，发送记录改成失败并记下原因，调用方收到错误（找回密码页据此提示发送失败），不能显示成已发出。
func TestVerificationCodeSMSRejectedByTheProviderIsLoggedAsFailedPostgres(t *testing.T) {
	ctx, tenantID := newPasswordResetSmsTenant(t)
	provider := installFakeSmsProvider(t)
	provider.err = inputerror.Internal("sms.provider_send_failed", i18n.Params{"provider": "HTTP", "code": "REJECTED"})

	if err := SendVerificationCode(ctx, tenantID, "pwreset", PasswordResetTemplateCode, smsTestPhone, passwordResetCode); err == nil {
		t.Fatal("a code SMS the provider rejected must be reported as failed")
	}
	record := passwordResetSendLog(t, tenantID)
	if record["status"].String() != "failed" || record["error"].String() != "sms.provider_send_failed" {
		t.Fatalf("the send log is %s %q, want failed with the provider's reason", record["status"], record["error"])
	}
}

func TestNoticeUsesFixedTenantTemplateAndRecipientLocalePostgres(t *testing.T) {
	ctx, tenant := newPasswordResetSmsTenant(t)
	provider := installFakeSmsProvider(t)
	const code = "admin_password_reset_notice"
	save := func(key, content string) {
		t.Helper()
		if _, err := New().TemplateCreate(ctx, &model.SmsTemplateCreateInput{Code: key, Name: key, Content: content, Signature: "测试", Status: 1}); err != nil {
			t.Fatal(err)
		}
	}
	save(code+".en-us", "Password reset.")
	if err := SendNotice(ctx, tenant, code, smsTestPhone, i18n.EnUS); err == nil || provider.calls != 0 {
		t.Fatal("missing base template must prevent sending")
	}
	save(code, "登录密码已重置。")
	if err := SendNotice(ctx, tenant, code, smsTestPhone, i18n.EnUS); err != nil {
		t.Fatal(err)
	}
	if provider.calls != 1 || !strings.Contains(provider.lastContent, "Password reset.") {
		t.Fatal("missing translated notice")
	}
	row := passwordResetSendLog(t, tenant)
	if row["status"].String() != "sent" || row["variables"].String() != "{}" {
		t.Fatalf("notice log with variables or invalid state: %v", row)
	}
	if err := SendNotice(ctx, tenant, code, smsTestPhone, i18n.Lang("ja-JP")); err != nil {
		t.Fatal(err)
	}
	if provider.calls != 2 || !strings.Contains(provider.lastContent, "登录密码已重置") {
		t.Fatal("missing base notice")
	}
	if err := SendNotice(ctx, tenant, PasswordResetTemplateCode, smsTestPhone, i18n.ZhCN); err == nil || provider.calls != 2 {
		t.Fatal("variable template must be rejected")
	}
}

// 短信已经交给服务商、结果回来前客户端断开（请求被取消）：发送结果照样写回，记录不能一直停在「发送中」。
func TestVerificationCodeSMSRecordsTheResultAfterTheClientLeavesPostgres(t *testing.T) {
	ctx, tenantID := newPasswordResetSmsTenant(t)
	provider := installFakeSmsProvider(t)
	request, cancel := context.WithCancel(ctx)
	defer cancel()
	provider.beforeResult = cancel
	_ = SendVerificationCode(request, tenantID, "pwreset", PasswordResetTemplateCode, smsTestPhone, passwordResetCode)
	if record := passwordResetSendLog(t, tenantID); record["status"].String() != "sent" {
		t.Fatalf("the send log is %s after the client left, want sent", record["status"])
	}
}
