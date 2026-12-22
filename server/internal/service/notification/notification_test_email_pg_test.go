package notification

import (
	"context"
	"testing"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
)

// sentTestEmail 是假的发送入口收到的一封测试邮件。
type sentTestEmail struct {
	config   notification.SMTPConfig
	receiver string
	subject  string
}

// captureTestEmails 把发送入口换成假的，返回收到的邮件；outcome 是每次发送的结果。
func captureTestEmails(t *testing.T, outcome error) *[]sentTestEmail {
	t.Helper()
	sent := &[]sentTestEmail{}
	previous := sendTestEmail
	sendTestEmail = func(_ context.Context, config notification.SMTPConfig, receiver, subject, _ string) error {
		*sent = append(*sent, sentTestEmail{config, receiver, subject})
		return outcome
	}
	t.Cleanup(func() { sendTestEmail = previous })
	return sent
}

func smtpForm(host, password string) model.NotificationChannelInput {
	return model.NotificationChannelInput{Channel: "email", Status: 1, Host: host, Port: 465, TLSMode: "tls", Username: "bot", Password: password, From: "notice@example.invalid"}
}

func channelAdmin(t *testing.T) bizfixture.CommittedTenant {
	t.Helper()
	ct := bizfixture.NewCommittedTenant(t)
	cleanupNotificationRows(t, ct.ID)
	grantCodes(t, ct, "notification:channel:manage", "notification:channel:list")
	return ct
}

// 测试邮件只发到当前账号自己的邮箱，留空的密码用已保存的；改了邮件服务器必须重新填密码，否则已存的密码会发到别的服务器。
func TestTestEmailUsesTheFormAndTheSavedPasswordPostgres(t *testing.T) {
	ct := channelAdmin(t)
	setContact(t, ct, "me@example.invalid", "")
	svc, ctx := NewNotificationCenterService(), ct.ActorContext()
	if err := svc.UpdateChannel(ctx, smtpForm("smtp.example.invalid", "stored-password")); err != nil {
		t.Fatal(err)
	}
	sent := captureTestEmails(t, nil)
	form := smtpForm("smtp.example.invalid", "")
	form.From = "changed@example.invalid"

	result, err := svc.TestEmail(ctx, form)

	if err != nil || result.Status != "sent" || result.Receiver != "***@example.invalid" {
		t.Fatalf("result = %+v (%v)", result, err)
	}
	if len(*sent) != 1 || (*sent)[0].receiver != "me@example.invalid" || (*sent)[0].config.Password != "stored-password" || (*sent)[0].config.From != "changed@example.invalid" {
		t.Fatalf("sent = %+v", *sent)
	}
	items, err := svc.Channels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Channel == "email" && item.From != "notice@example.invalid" {
			t.Fatalf("testing saved the form: %+v", item)
		}
	}

	_, err = svc.TestEmail(ctx, smtpForm("smtp.attacker.invalid", ""))
	if expected := bizfixture.ExpectClientError(err, "notification.smtp_password_reenter"); expected != nil {
		t.Fatal(expected)
	}
	if len(*sent) != 1 {
		t.Fatal("the saved password was sent to another server")
	}
}

func TestTestEmailReportsTheReasonPostgres(t *testing.T) {
	ct := channelAdmin(t)
	setContact(t, ct, "me@example.invalid", "")
	captureTestEmails(t, inputerror.Internal("notification.smtp_auth_failed"))

	result, err := NewNotificationCenterService().TestEmail(ct.ActorContext(), smtpForm("smtp.example.invalid", "wrong"))

	if err != nil || result.Status != "failed" || i18n.Render(context.Background(), result.Reason) != "SMTP 认证失败" {
		t.Fatalf("result = %+v (%v)", result, err)
	}
}

func TestTestEmailRequiresPermissionAndAnAddressPostgres(t *testing.T) {
	sent := captureTestEmails(t, nil)
	stranger := bizfixture.NewCommittedTenant(t)
	setContact(t, stranger, "me@example.invalid", "")
	_, err := NewNotificationCenterService().TestEmail(stranger.ActorContext(), smtpForm("smtp.example.invalid", "password"))
	if message, ok := inputerror.Message(err); !ok || message.Key != "notification.permission_denied" {
		t.Fatalf("an account without the permission got %v", err)
	}

	ct := channelAdmin(t)
	_, err = NewNotificationCenterService().TestEmail(ct.ActorContext(), smtpForm("smtp.example.invalid", "password"))
	if expected := bizfixture.ExpectClientError(err, "notification.test_email_address_missing"); expected != nil {
		t.Fatal(expected)
	}
	if len(*sent) != 0 {
		t.Fatalf("refused requests sent %+v", *sent)
	}
}

func TestTestEmailIsRateLimitedPostgres(t *testing.T) {
	ct := channelAdmin(t)
	setContact(t, ct, "me@example.invalid", "")
	sent := captureTestEmails(t, nil)
	for range testEmailLimit {
		if _, err := NewNotificationCenterService().TestEmail(ct.ActorContext(), smtpForm("smtp.example.invalid", "password")); err != nil {
			t.Fatal(err)
		}
	}
	_, err := NewNotificationCenterService().TestEmail(ct.ActorContext(), smtpForm("smtp.example.invalid", "password"))
	if message, ok := inputerror.Message(err); !ok || message.Key != "notification.test_email_too_frequent" {
		t.Fatalf("the extra test email got %v", err)
	}
	if len(*sent) != testEmailLimit {
		t.Fatalf("sent %d test emails, want %d", len(*sent), testEmailLimit)
	}
}
