package tenant

import (
	"vogo/internal/library/i18n"
	"vogo/internal/service/notification/inbox"
)

// 租户模块发的系统站内信：标题和正文存 tenant 领域的编码和参数，读出时按查看人的语言渲染。

// platformPasswordResetNotice 是平台重置租户管理员密码后发给该管理员的站内信。正文按实际清除的内容追加说明：
// 清除了二次验证、清空了后台登录 IP 白名单时各加一段，没有清除时对应参数为空串。
func platformPasswordResetNotice(mfaCleared, ipAllowlistCleared bool) inbox.SystemText {
	params := i18n.Params{"mfaCleared": "", "ipAllowlistCleared": ""}
	if mfaCleared {
		params["mfaCleared"] = i18n.M("tenant.inbox_platform_password_reset_mfa_cleared")
	}
	if ipAllowlistCleared {
		params["ipAllowlistCleared"] = i18n.M("tenant.inbox_platform_password_reset_ip_allowlist_cleared")
	}
	return inbox.SystemText{
		TitleKey:   "tenant.inbox_platform_password_reset_title",
		ContentKey: "tenant.inbox_platform_password_reset_content",
		Params:     params,
	}
}

// expiryReminderNotice 是租户到期提醒的标题和正文：站内信存编码，邮件按默认语言渲染（见 expiryReminderMessage）。
func expiryReminderNotice(tenantName, expireText string) inbox.SystemText {
	return inbox.SystemText{
		TitleKey:   "tenant.inbox_expiry_reminder_title",
		ContentKey: "tenant.inbox_expiry_reminder_content",
		Params:     i18n.Params{"tenant": tenantName, "expireAt": expireText},
	}
}
