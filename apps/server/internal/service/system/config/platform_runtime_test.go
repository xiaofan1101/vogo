package config

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/library/clientip"
)

// 原来写在配置文件里的运行参数改放后台：只有平台能改，租户看不到也不能覆盖。
func TestPlatformRuntimeSettingsArePlatformOnly(t *testing.T) {
	for _, key := range platformRuntimeKeys {
		def, ok := DefinitionFor(key)
		if !ok || !def.Platform || def.Inherit {
			t.Errorf("%s must be a platform-only setting, got %+v", key, def)
		}
	}
}

// 读快照：没保存过用默认值，存着的数字超出范围（例如从旧备份恢复）也用默认值；值变化时登记的组件重新应用，没变化时不打扰。
func TestPlatformRuntimeSnapshotAndListeners(t *testing.T) {
	ctx := context.Background()
	previous, previousListeners := platformRuntime.values, platformRuntime.listeners
	t.Cleanup(func() {
		platformRuntime.Lock()
		platformRuntime.values, platformRuntime.listeners = previous, previousListeners
		platformRuntime.Unlock()
	})
	setPlatformRuntime(ctx, map[string]string{})
	if got := Config().PlatformRuntimeInt(JobSchedulerIntervalMsKey); got != 1000 {
		t.Fatalf("default scheduler interval = %d", got)
	}
	calls := 0
	cancel := Config().OnPlatformRuntimeChange(ctx, []string{JobSchedulerIntervalMsKey}, func(context.Context) { calls++ })
	if calls != 1 {
		t.Fatalf("a listener must run once when registered, got %d", calls)
	}
	setPlatformRuntime(ctx, map[string]string{JobSchedulerIntervalMsKey: "500", JobLeaseSecondsKey: "90"})
	if calls != 2 || Config().PlatformRuntimeInt(JobSchedulerIntervalMsKey) != 500 {
		t.Fatalf("changed value must reach the listener: calls=%d value=%d", calls, Config().PlatformRuntimeInt(JobSchedulerIntervalMsKey))
	}
	setPlatformRuntime(ctx, map[string]string{JobSchedulerIntervalMsKey: "500", JobLeaseSecondsKey: "120"})
	if calls != 2 {
		t.Fatalf("a change to other keys must not rerun the listener, got %d calls", calls)
	}
	cancel()
	setPlatformRuntime(ctx, map[string]string{JobSchedulerIntervalMsKey: "999999", AgentReadTimeoutSecondsKey: "90"})
	if calls != 2 {
		t.Fatalf("a cancelled listener must not run again, got %d calls", calls)
	}
	if got := Config().PlatformRuntimeInt(JobSchedulerIntervalMsKey); got != 1000 {
		t.Fatalf("an out-of-range stored value must fall back to the default, got %d", got)
	}
	if got := Config().PlatformRuntimeInts(AgentReadTimeoutSecondsKey, AgentPingIntervalSecondsKey); got[0] != 90 || got[1] != 25 {
		t.Fatalf("PlatformRuntimeInts = %v", got)
	}
	setPlatformRuntime(ctx, map[string]string{CORSAllowedOriginsKey: " https://a.example.com \n\n https://b.example.com "})
	if got := Config().PlatformRuntimeLines(CORSAllowedOriginsKey); len(got) != 2 || got[1] != "https://b.example.com" {
		t.Fatalf("lines = %q", got)
	}
}

func TestPlatformRuntimeValueChecks(t *testing.T) {
	previousMode := gmode.Mode()
	t.Cleanup(func() { gmode.Set(previousMode) })
	gmode.Set(gmode.DEVELOP)
	for _, tc := range []struct {
		key, value string
		ok         bool
	}{
		{CORSAllowedOriginsKey, "https://admin.example.com\nhttp://localhost:5666", true},
		{CORSAllowedOriginsKey, "https://admin.example.com/path", false},
		{CORSAllowedOriginsKey, "*", false},
		{TrustedProxyCIDRsKey, "127.0.0.1/32\n10.0.0.0/8", true},
		{TrustedProxyCIDRsKey, "0.0.0.0/0", false},
		{TrustedProxyCIDRsKey, "not-an-ip", false},
		{ContentSecurityPolicyKey, "default-src 'self'", true},
		{ContentSecurityPolicyKey, "default-src 'self'\nscript-src 'self'", false},
		{OutboundPrivateOriginsKey, "https://minio.internal:9000", true},
		{OutboundPrivateOriginsKey, "minio.internal", false},
		{OutboundPrivateCIDRsKey, "10.0.0.0/8", true},
		{OutboundPrivateCIDRsKey, "10.0.0.0/99", false},
		{MailSMTPHostKey, "smtp.example.com", true},
		{MailSMTPHostKey, "smtp://smtp.example.com", false},
		{MailSMTPFromKey, "noreply@example.com", true},
		{MailSMTPFromKey, "Vogo <noreply@example.com>", false},
		{MailSMTPFromKey, "<noreply@example.com>", false},
		{MailSMTPTLSModeKey, "none", false},
		{JobSchedulerIntervalMsKey, "50", false},
	} {
		def, _ := DefinitionFor(tc.key)
		if err := def.Validate(tc.value); (err == nil) != tc.ok {
			t.Errorf("Validate(%s, %q) error = %v, want ok=%v", tc.key, tc.value, err, tc.ok)
		}
	}
	gmode.Set(gmode.PRODUCT)
	def, _ := DefinitionFor(CORSAllowedOriginsKey)
	if err := def.Validate("http://localhost:5666"); err == nil {
		t.Error("product mode must refuse local cross-origin addresses")
	}
}

// 几项之间的关系按保存后的整体取值检查：填了 SMTP 服务器就要有发件人，账号和密码成对。
func TestSMTPSettingsMustBeComplete(t *testing.T) {
	for _, tc := range []struct {
		values map[string]string
		ok     bool
	}{
		{map[string]string{}, true},
		{map[string]string{MailSMTPHostKey: "smtp.example.com"}, false},
		{map[string]string{MailSMTPHostKey: "smtp.example.com", MailSMTPFromKey: "noreply@example.com"}, true},
		{map[string]string{MailSMTPHostKey: "smtp.example.com", MailSMTPFromKey: "noreply@example.com", MailSMTPUsernameKey: "mailer"}, false},
		{map[string]string{MailSMTPHostKey: "smtp.example.com", MailSMTPFromKey: "noreply@example.com", MailSMTPUsernameKey: "mailer", MailSMTPPasswordKey: "cipher"}, true},
	} {
		if err := checkSMTPSettings(tc.values); (err == nil) != tc.ok {
			t.Errorf("checkSMTPSettings(%v) error = %v, want ok=%v", tc.values, err, tc.ok)
		}
	}
}

// 改可信代理时按新设置重新识别保存人这次请求的 IP：经代理来的请求，信任代理后 IP 变成转发头里的地址，
// 它不在平台的后台登录 IP 白名单里、或在全局黑名单里时，保存后自己就进不了后台，要拒绝。
func TestTrustedProxyChangeMustNotLockOutTheEditor(t *testing.T) {
	request := httptest.NewRequest("POST", "/api/v1/admin/system/config", nil)
	request.RemoteAddr = "10.0.0.5:51234"
	request.Header.Set("X-Forwarded-For", "203.0.113.9")
	resolve := func(cidrs []string) (string, error) {
		resolver, err := clientip.New(cidrs)
		if err != nil {
			return "", err
		}
		return resolver.Resolve(request), nil
	}
	proxies := []string{"10.0.0.0/8"}
	if err := trustedProxyLockout(resolve, proxies, "", ""); err != nil {
		t.Fatalf("no allowlist means no lockout: %v", err)
	}
	if err := trustedProxyLockout(resolve, proxies, "10.0.0.5", ""); err == nil {
		t.Fatal("an allowlist with only the proxy address must refuse trusting the proxy")
	}
	if err := trustedProxyLockout(resolve, proxies, "203.0.113.0/24", ""); err != nil {
		t.Fatalf("the real client address is allowed: %v", err)
	}
	if err := trustedProxyLockout(resolve, proxies, "", "203.0.113.9"); err == nil {
		t.Fatal("a blocked real client address must refuse the change")
	}
	if err := trustedProxyLockout(resolve, nil, "10.0.0.5", ""); err != nil {
		t.Fatalf("without trusted proxies the proxy address is the client and is allowed: %v", err)
	}
}
