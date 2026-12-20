package config

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/utility/snowflake"
)

func settingByKey(t *testing.T, settings []model.ConfigSetting, key string) (model.ConfigSetting, bool) {
	t.Helper()
	for _, setting := range settings {
		if setting.Key == key {
			return setting, true
		}
	}
	return model.ConfigSetting{}, false
}

func TestMfaRequirementSettingsPostgres(t *testing.T) {
	ctx, tenant := tenantConfigContext(t)
	cfg := New()
	withoutKey := func(context.Context) (envelope.Settings, error) { return envelope.DefaultSettings(), nil }
	envelope.SetLoader(withoutKey)
	t.Cleanup(func() { envelope.SetLoader(nil) })
	for _, key := range []string{AdminMfaRequiredKey, MemberMfaRequiredKey} {
		err := cfg.UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{key: "true", "security.login.lockMinutes": "45"}})
		if msg, ok := inputerror.Message(err); !ok || msg.Key != "auth.mfa_not_supported" {
			t.Errorf("enabling %s without MFA support: %v", key, err)
		}
		if cfg.RuntimeBoolForTenant(ctx, tenant, key, false) {
			t.Errorf("%s unexpectedly enabled", key)
		}
	}
	changes, err := cfg.changes(ctx, LoginPolicyPage, model.ConfigChangeListInput{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if changes.Total != 0 || cfg.RuntimeIntForTenant(ctx, tenant, "security.login.lockMinutes", 30) != 30 {
		t.Fatal("rejected settings left a partial write or a change record")
	}

	available := envelope.UseProbeKeyForTest(t)
	available(false)
	if err := cfg.UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{AdminMfaRequiredKey: "true"}}); err == nil || cfg.RuntimeBoolForTenant(ctx, tenant, AdminMfaRequiredKey, false) {
		t.Fatal("a warm cache hid a missing master key")
	}
	available(true)
	if err := cfg.UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{AdminMfaRequiredKey: "true", MemberMfaRequiredKey: "true"}}); err != nil {
		t.Fatal(err)
	}
	if !cfg.RuntimeBoolForTenant(ctx, tenant, AdminMfaRequiredKey, false) || !cfg.RuntimeBoolForTenant(ctx, tenant, MemberMfaRequiredKey, false) {
		t.Fatal("configured MFA should allow both policies")
	}
	// 缺少主密钥不能妨碍关闭要求、恢复默认或保存无关配置。
	envelope.SetLoader(withoutKey)
	if err := cfg.UpdateSettings(ctx, model.ConfigUpdateInput{
		Values: map[string]string{AdminMfaRequiredKey: "false", "security.login.lockMinutes": "45"},
		Reset:  []string{MemberMfaRequiredKey},
	}); err != nil {
		t.Fatal(err)
	}
	if cfg.RuntimeBoolForTenant(ctx, tenant, AdminMfaRequiredKey, true) || cfg.RuntimeBoolForTenant(ctx, tenant, MemberMfaRequiredKey, false) ||
		cfg.RuntimeIntForTenant(ctx, tenant, "security.login.lockMinutes", 30) != 45 {
		t.Fatal("turning MFA off or saving unrelated settings was blocked")
	}
}

func TestTenantSettingsInheritPlatformValuesPostgres(t *testing.T) {
	ctx, tenantID := tenantConfigContext(t)
	const lockKey = "security.login.maxFailedAttempts"

	// 平台和租户都没改过的配置读取定义里的默认值，页面显示「默认值」。
	if got := New().RuntimeIntForTenant(ctx, tenantID, lockKey, 99); got != 5 {
		t.Fatalf("an unset lock threshold must use its definition default, got %d", got)
	}
	if got := New().RuntimeStringForTenant(ctx, tenantID, "tenant.defaultHomePath", "fallback"); got != "/analytics" {
		t.Fatalf("unset home path must use its definition default, got %q", got)
	}
	settings, err := New().settings(ctx, LoginPolicyPage)
	if err != nil {
		t.Fatal(err)
	}
	if setting, ok := settingByKey(t, settings, lockKey); !ok || setting.Value != "5" || setting.Source != model.ConfigSourceDefault {
		t.Fatalf("a setting nobody changed must show the default value, got %+v", setting)
	}

	// 平台改过的可继承配置，租户未设置时读取平台值，页面标明来自平台。
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	if err = New().UpdateSettings(platformCtx, model.ConfigUpdateInput{Values: map[string]string{lockKey: "4"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := New().UpdateSettings(platformCtx, model.ConfigUpdateInput{Reset: []string{lockKey}}); err != nil {
			t.Errorf("reset platform lock threshold: %v", err)
		}
	})
	if got := New().RuntimeIntForTenant(ctx, tenantID, lockKey, 99); got != 4 {
		t.Fatalf("tenant must inherit the platform lock threshold, got %d", got)
	}
	if settings, err = New().settings(ctx, LoginPolicyPage); err != nil {
		t.Fatal(err)
	}
	if setting, ok := settingByKey(t, settings, lockKey); !ok || setting.Value != "4" || setting.Source != model.ConfigSourcePlatform {
		t.Fatalf("inherited setting must show the platform value, got %+v", setting)
	}
	systemSettings, err := New().settings(ctx, SystemPage)
	if err != nil {
		t.Fatal(err)
	}
	if setting, ok := settingByKey(t, systemSettings, "tenant.defaultHomePath"); !ok || setting.Value != "/analytics" || setting.Source != model.ConfigSourceDefault {
		t.Fatalf("unset home path must show the default value, got %+v", setting)
	}
	if _, ok := settingByKey(t, systemSettings, "system.timezone"); ok {
		t.Fatal("tenants must not see platform-wide settings")
	}

	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{lockKey: "3"}}); err != nil {
		t.Fatal(err)
	}
	if got := New().RuntimeIntForTenant(ctx, tenantID, lockKey, 99); got != 3 {
		t.Fatalf("tenant value must override the platform value, got %d", got)
	}
	if settings, err = New().settings(ctx, LoginPolicyPage); err != nil {
		t.Fatal(err)
	}
	if setting, _ := settingByKey(t, settings, lockKey); setting.Source != model.ConfigSourceCustom || setting.Name != "登录失败锁定次数" {
		t.Fatalf("saved setting must be marked as customized with the server name, got %+v", setting)
	}

	// 一次保存里有无效值时整页都不写入。
	err = New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{"security.login.lockMinutes": "10", "auth.accessTokenExpireMinutes": "0"}})
	if err == nil || !strings.Contains(err.Error(), "访问令牌有效分钟数") {
		t.Fatalf("invalid token lifetime must be rejected, got %v", err)
	}
	if got := New().RuntimeIntForTenant(ctx, tenantID, "security.login.lockMinutes", 99); got != 30 {
		t.Fatalf("a rejected save must not write any value, got %d", got)
	}
	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{"system.timezone": "UTC"}}); err == nil || !strings.Contains(err.Error(), "平台级配置") {
		t.Fatalf("tenant must not change platform-wide settings, got %v", err)
	}
	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{"unknown.key": "1"}}); err == nil {
		t.Fatal("undefined settings must be rejected")
	}

	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Reset: []string{lockKey}}); err != nil {
		t.Fatal(err)
	}
	if got := New().RuntimeIntForTenant(ctx, tenantID, lockKey, 99); got != 4 {
		t.Fatalf("reset setting must inherit the platform value again, got %d", got)
	}
	// 恢复默认就是不再自定义，不留已删除记录，回收站里也不会出现可「恢复」的旧值。
	left, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.sys_config WHERE tenant_id=$1 AND key=$2", tenantID, lockKey)
	if err != nil {
		t.Fatal(err)
	}
	if left.Int() != 0 {
		t.Fatalf("reset must remove the custom value completely, %d rows left", left.Int())
	}
}
