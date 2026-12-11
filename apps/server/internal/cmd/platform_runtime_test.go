package cmd

import (
	"context"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/library/envelope"
	"vogo/internal/library/notification"
	"vogo/internal/library/outboundhttp"
	"vogo/internal/library/requestorigin"
	systemconfig "vogo/internal/service/system/config"
)

// 平台在后台改了跨域白名单、外连内网地址和发件账户，库里的组件不用重启就按新值工作；发件密码解不开时按没有设置密码处理。
func TestPlatformRuntimeSettingsReachLibrariesWithoutRestart(t *testing.T) {
	ctx := context.Background()
	registerPlatformRuntimeSettings(ctx)
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, nil))
	if requestorigin.IsConfiguredOrigin(ctx, "https://admin.example.com") {
		t.Fatal("an origin must not be allowed before it is configured")
	}
	if outboundhttp.DeploymentPolicy().ValidateURL(ctx, "http://10.20.3.4:9000/bucket") == nil {
		t.Fatal("private endpoints must be rejected before the allowlist is configured")
	}
	if notification.PlatformEmailReady(ctx) {
		t.Fatal("email must not be ready before the platform sender is configured")
	}

	password, err := envelope.EncryptText(ctx, consts.DefaultTenantId, 0, systemconfig.SecretPurpose(systemconfig.MailSMTPPasswordKey), "smtp-secret")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{
		systemconfig.CORSAllowedOriginsKey:   "https://admin.example.com",
		systemconfig.OutboundPrivateCIDRsKey: "10.20.0.0/16",
		systemconfig.MailSMTPHostKey:         "smtp.example.com",
		systemconfig.MailSMTPUsernameKey:     "notice",
		systemconfig.MailSMTPPasswordKey:     password,
		systemconfig.MailSMTPFromKey:         "notice@example.com",
	}
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, values))
	if !requestorigin.IsConfiguredOrigin(ctx, "https://admin.example.com") {
		t.Fatal("the saved CORS allowlist must take effect")
	}
	if err := outboundhttp.DeploymentPolicy().ValidateURL(ctx, "http://10.20.3.4:9000/bucket"); err != nil {
		t.Fatalf("the saved outbound allowlist must take effect: %v", err)
	}
	if !notification.PlatformEmailReady(ctx) {
		t.Fatal("a complete platform sender with a decryptable password must be ready")
	}

	values[systemconfig.MailSMTPPasswordKey] = "not-an-envelope"
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(ctx, values))
	if notification.PlatformEmailReady(ctx) {
		t.Fatal("an undecryptable password must count as no password, leaving the sender incomplete")
	}
}
