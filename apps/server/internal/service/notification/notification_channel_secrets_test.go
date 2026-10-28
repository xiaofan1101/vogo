package notification

import (
	"testing"

	"vogo/internal/model"
)

// 未填写的密钥沿用已保存的值；改了发送地址或邮件服务器后必须重新填写，
// 否则不知道密钥的管理员可以把它发往自己的服务器。
func TestChannelSecretsAreOnlyKeptForTheSameDestination(t *testing.T) {
	previous := model.NotificationChannelInput{Channel: "webhook", Endpoint: "https://hooks.example.com/a", Token: "stored-token", Secret: "stored-secret"}

	kept, err := inheritNotificationChannelSecrets(model.NotificationChannelInput{Channel: "webhook"}, previous)
	if err != nil || kept.Token != "stored-token" || kept.Secret != "stored-secret" || kept.Endpoint != previous.Endpoint {
		t.Fatalf("unchanged destination must keep secrets, got %+v err=%v", kept, err)
	}
	if _, err := inheritNotificationChannelSecrets(model.NotificationChannelInput{Channel: "webhook", Endpoint: "https://attacker.example/x"}, previous); err == nil {
		t.Fatal("a new endpoint without re-entered secrets must be rejected")
	}
	replaced, err := inheritNotificationChannelSecrets(model.NotificationChannelInput{Channel: "webhook", Endpoint: "https://hooks.example.com/b", Token: "new-token", Secret: "new-secret"}, previous)
	if err != nil || replaced.Token != "new-token" || replaced.Secret != "new-secret" {
		t.Fatalf("re-entered secrets must be accepted, got %+v err=%v", replaced, err)
	}

	mail := model.NotificationChannelInput{Channel: "email", Host: "smtp.example.com", Port: 465, TLSMode: "tls", Username: "bot", Password: "stored-password"}
	if same, err := inheritNotificationChannelSecrets(model.NotificationChannelInput{Channel: "email", Host: "smtp.example.com", Port: 465, TLSMode: "tls", Username: "bot"}, mail); err != nil || same.Password != "stored-password" {
		t.Fatalf("unchanged mail server must keep the password, got %+v err=%v", same, err)
	}
	if _, err := inheritNotificationChannelSecrets(model.NotificationChannelInput{Channel: "email", Host: "smtp.attacker.example", Port: 465, TLSMode: "tls", Username: "bot"}, mail); err == nil {
		t.Fatal("a new mail server without the password re-entered must be rejected")
	}
}
