package config

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// requirePlatformPasswordRules 让平台要求更严的密码规则（新装系统的默认值偏宽松），测试结束恢复默认。
func requirePlatformPasswordRules(t *testing.T) {
	t.Helper()
	pgtest.RequireDB(t)
	platform := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	keys := []string{"security.password.minLength", "security.password.requireUppercase"}
	if err := New().UpdateSettings(platform, model.ConfigUpdateInput{Values: map[string]string{keys[0]: "10", keys[1]: "true"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := New().UpdateSettings(platform, model.ConfigUpdateInput{Reset: keys}); err != nil {
			t.Errorf("restore platform password rules: %v", err)
		}
	})
}

// 租户只能把安全配置改得更严、把成本配置改得更小，放宽时整页拒绝。
func TestTenantSettingsCannotLoosenPlatformLimitsPostgres(t *testing.T) {
	requirePlatformPasswordRules(t)
	ctx, tenantID := tenantConfigContext(t)
	for key, value := range map[string]string{
		"security.password.minLength":        "8",
		"security.password.requireUppercase": "false",
		"security.login.maxFailedAttempts":   "0",
		"upload.maxSizeMb":                   "500",
		"upload.allowedExt":                  ".jpg,.exe",
	} {
		err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{key: value}})
		if err == nil || !strings.Contains(err.Error(), "平台") {
			t.Fatalf("%s=%q is looser than the platform and must be rejected, got %v", key, value, err)
		}
	}
	count, err := g.DB().GetCount(context.Background(), "SELECT COUNT(*) FROM shared.sys_config WHERE tenant_id=$1", tenantID)
	if err != nil || count != 0 {
		t.Fatalf("rejected settings must not be stored, count=%d err=%v", count, err)
	}

	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{"security.password.minLength": "12", "upload.maxSizeMb": "20"}}); err != nil {
		t.Fatalf("stricter settings must be accepted: %v", err)
	}
	if got := New().RuntimeIntForTenant(ctx, tenantID, "security.password.minLength", 0); got != 12 {
		t.Fatalf("a stricter password length must take effect, got %d", got)
	}
}

// 平台收紧后，租户之前保存的宽松值按平台的值生效，设置页显示生效值和平台要求。
func TestPlatformLimitsApplyToSavedTenantValuesPostgres(t *testing.T) {
	requirePlatformPasswordRules(t)
	ctx, tenantID := tenantConfigContext(t)
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for key, value := range map[string]string{"upload.maxSizeMb": "500", "security.password.requireUppercase": "false"} {
			def, _ := DefinitionFor(key)
			if err := New().UpsertForTenantTx(ctx, tx, UpsertRuntimeValueInput{
				TenantId: tenantID, Key: key, Value: value, Name: i18n.Text(i18n.Default, NameKey(def.Key), nil), Group: def.Group, Type: string(def.Kind),
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := New().RuntimeIntForTenant(ctx, tenantID, "upload.maxSizeMb", 0); got != 100 {
		t.Fatalf("an upload limit above the platform must fall back to the platform's 100, got %d", got)
	}
	if !New().RuntimeBoolForTenant(ctx, tenantID, "security.password.requireUppercase", false) {
		t.Fatal("a tenant must not turn off a password rule the platform requires")
	}

	settings, err := New().settings(ctx, SystemPage)
	if err != nil {
		t.Fatal(err)
	}
	upload, _ := settingByKey(t, settings, "upload.maxSizeMb")
	if upload.Value != "100" || upload.Max != 100 || upload.Limit != "max" || upload.PlatformValue != "100" || upload.Source != model.ConfigSourceCustom {
		t.Fatalf("the upload limit must show the effective value and the platform maximum, got %+v", upload)
	}
	loginSettings, err := New().settings(ctx, LoginPolicyPage)
	if err != nil {
		t.Fatal(err)
	}
	uppercase, _ := settingByKey(t, loginSettings, "security.password.requireUppercase")
	if uppercase.Value != "true" || uppercase.Limit != "min" || uppercase.PlatformValue != "true" {
		t.Fatalf("a password rule the platform requires must show as required, got %+v", uppercase)
	}
	if slow, _ := settingByKey(t, settings, "monitor.slowRequestThresholdMs"); slow.Limit != "" {
		t.Fatalf("settings without a platform limit must not show one, got %+v", slow)
	}
}
