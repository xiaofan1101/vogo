package tenant

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/bizctx"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/service/notification/inbox"
)

var hanText = regexp.MustCompile(`\p{Han}`)

func viewerContext(lang i18n.Lang) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
}

// storedNotice 模拟写进 admin_notice 再读出：参数经 jsonb 列往返，按查看人的语言渲染标题和正文。
func storedNotice(t *testing.T, text inbox.SystemText, lang i18n.Lang) (string, string) {
	t.Helper()
	for _, key := range []string{text.TitleKey, text.ContentKey} {
		if !inbox.IsTextKey(key) || !i18n.Has(key) {
			t.Fatalf("站内信编码 %s 没有登记或没有按 inbox_ 命名", key)
		}
	}
	raw := text.StoredParams().MustToJsonString()
	ctx := viewerContext(lang)
	return i18n.Stored(ctx, text.TitleKey, raw), i18n.Stored(ctx, text.ContentKey, raw)
}

// 平台重置密码的站内信：清除了什么就追加哪一段，同一条记录按中文、英文读出各是各的语言。
func TestPlatformPasswordResetNoticeRendersPerViewerLanguage(t *testing.T) {
	cases := []struct {
		mfa, ip            bool
		zhContent, enTitle string
	}{
		{false, false, "平台管理员已重置您的登录密码，所有已登录的会话均已退出。请使用平台提供的临时密码登录，并按提示设置新密码。", "Your sign-in password was reset by the platform"},
		{true, true, "平台管理员已重置您的登录密码，所有已登录的会话均已退出。请使用平台提供的临时密码登录，并按提示设置新密码。" +
			"您账号的二次验证也已一并清除，登录后请重新开启。本租户的后台登录 IP 白名单也已清空，现在不限制登录地址，请登录后按需重新设置。", "Your sign-in password was reset by the platform"},
	}
	for _, c := range cases {
		text := platformPasswordResetNotice(c.mfa, c.ip)
		zhTitle, zhContent := storedNotice(t, text, i18n.ZhCN)
		if zhTitle != "登录密码已被平台重置" || zhContent != c.zhContent {
			t.Fatalf("中文读出 = %q / %q", zhTitle, zhContent)
		}
		enTitle, enContent := storedNotice(t, text, i18n.EnUS)
		if enTitle != c.enTitle || hanText.MatchString(enContent) {
			t.Fatalf("英文读出 = %q / %q", enTitle, enContent)
		}
	}
	_, onlyMfa := storedNotice(t, platformPasswordResetNotice(true, false), i18n.EnUS)
	want := "A platform administrator reset your sign-in password, and all signed-in sessions were signed out. Sign in with the temporary password provided by the platform and set a new password when prompted. Two-factor verification on your account was also cleared. Turn it on again after you sign in."
	if onlyMfa != want {
		t.Fatalf("只清除二次验证时的英文正文 = %q", onlyMfa)
	}
}

// 到期提醒：站内信按查看人的语言读出；邮件（收件人语言未知）按默认语言渲染。
func TestExpiryReminderNoticeAndEmail(t *testing.T) {
	message := expiryReminderMessage{TenantName: "星河教育", ExpireText: "2026-12-12 08:00 UTC", Notice: expiryReminderNotice("星河教育", "2026-12-12 08:00 UTC")}
	title, content := storedNotice(t, message.Notice, i18n.EnUS)
	if title != "Your tenant is about to expire" || content != `Your tenant "星河教育" expires at 2026-12-12 08:00 UTC. Renew it in time to avoid interruption.` {
		t.Fatalf("英文读出 = %q / %q", title, content)
	}
	if message.emailSubject() != "租户即将到期提醒" || message.emailBody() != "您的租户「星河教育」将于 2026-12-12 08:00 UTC 到期，请及时续费以免影响正常使用。" {
		t.Fatalf("邮件 = %q / %q", message.emailSubject(), message.emailBody())
	}
}

// 同步套餐菜单失败写进平台审计的是编码和参数：数据库错误不带原文，按编码创建的报错保留编码。
func TestAuditErrorPayloadNeverKeepsRawDatabaseErrors(t *testing.T) {
	dbErr := gerror.WrapCode(gcode.CodeDbOperationError, errors.New(`pq: duplicate key value violates unique constraint "uk_admin_menu"`), "SELECT * FROM admin_menu WHERE tenant_id='t1'")
	payload := auditErrorPayload(dbErr)
	if payload["key"] != "common.database_error" || payload["params"] != nil {
		t.Fatalf("数据库错误 = %v", payload)
	}
	coded := auditErrorPayload(inputerror.New(gcode.CodeInvalidParameter.Code(), "tenant.package_not_found"))
	if coded["key"] != "tenant.package_not_found" {
		t.Fatalf("按编码创建的报错 = %v", coded)
	}
	wrapped := auditErrorPayload(inputerror.Wrap(dbErr, "tenant.expiring_query_failed"))
	params, _ := wrapped["params"].(map[string]any)
	if wrapped["key"] != "tenant.expiring_query_failed" || params == nil {
		t.Fatalf("包装的报错 = %v", wrapped)
	}
	if inner, _ := params["error"].(map[string]any); inner["key"] != "common.database_error" {
		t.Fatalf("包装里的数据库错误 = %v", params)
	}
}

// 定时任务的报错按编码创建，写进日志表后能按查看人的语言渲染。
func TestExpiryCronErrorsAreCoded(t *testing.T) {
	err := inputerror.Internal("tenant.expiry_reminder_failed", i18n.Params{"count": 2})
	message, ok := inputerror.Message(err)
	if !ok || i18n.Text(i18n.EnUS, message.Key, message.Params) != "Expiry reminders failed. Tenants affected: 2." {
		t.Fatalf("报错 = %v %v", message, ok)
	}
	if err.Error() != "到期提醒处理失败：2 个租户" {
		t.Fatalf("服务器日志里的报错 = %q", err.Error())
	}
}
