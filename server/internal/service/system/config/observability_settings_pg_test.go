package config

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/observability"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

var observabilityKeys = []string{
	MetricsEnabledKey, MetricsAddressKey, MetricsTokenKey,
	TracingEnabledKey, TracingEndpointKey, TracingSamplePercentKey, TracingServiceNameKey,
}

// platformObservabilityContext 返回平台管理员上下文；保存监控配置时记录下发给指标与链路追踪的设置，不真的监听端口。
// 测试结束时恢复全部监控配置的默认值。
func platformObservabilityContext(t *testing.T) (context.Context, *[]observability.Settings) {
	t.Helper()
	pgtest.RequireDB(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	applied := &[]observability.Settings{}
	previous := applyObservabilitySettings
	applyObservabilitySettings = func(_ context.Context, settings observability.Settings) error {
		*applied = append(*applied, settings)
		return nil
	}
	t.Cleanup(func() {
		if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Reset: observabilityKeys}); err != nil {
			t.Errorf("reset observability settings: %v", err)
		}
		applyObservabilitySettings = previous
	})
	return ctx, applied
}

func storedPlatformValue(t *testing.T, ctx context.Context, key string) string {
	t.Helper()
	var value string
	err := tenancy.WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		raw, err := dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{TenantId: consts.DefaultTenantId, Key: key}).Value("value")
		value = raw.String()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// 没有保存过监控配置时读取的就是指标与链路追踪的默认设置。
func TestObservabilitySettingsDefaultToTheCodeDefaultsPostgres(t *testing.T) {
	ctx, _ := platformObservabilityContext(t)

	settings, err := New().ObservabilitySettings(ctx)

	if err != nil || settings != observability.DefaultSettings() {
		t.Fatalf("ObservabilitySettings() = %+v, %v; want the defaults %+v", settings, err, observability.DefaultSettings())
	}
}

// 指标访问令牌加密保存：库里、页面、变更记录都看不到明文，只有指标端点拿到明文；恢复默认即清除。
func TestMetricsTokenIsEncryptedAndNeverShownPostgres(t *testing.T) {
	ctx, applied := platformObservabilityContext(t)
	token := strings.Repeat("t", 24) + strconv.FormatInt(snowflake.GenID(), 36)

	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{MetricsTokenKey: token}}); err != nil {
		t.Fatal(err)
	}

	if stored := storedPlatformValue(t, ctx, MetricsTokenKey); stored == "" || strings.Contains(stored, token) {
		t.Fatalf("令牌必须加密保存，库里的值 %q", stored)
	}
	settings, err := New().settings(ctx, SystemPage)
	if err != nil {
		t.Fatal(err)
	}
	if setting, ok := settingByKey(t, settings, MetricsTokenKey); !ok || setting.Value != "" || !setting.SecretSet || setting.Kind != string(KindSecret) {
		t.Fatalf("页面只能看到已设置，看不到令牌: %+v", setting)
	}
	if loaded, err := New().ObservabilitySettings(ctx); err != nil || loaded.Metrics.Token != token {
		t.Fatalf("指标端点必须拿到明文令牌, err=%v", err)
	}
	if len(*applied) == 0 || (*applied)[len(*applied)-1].Metrics.Token != token {
		t.Fatal("保存后必须立即把新令牌下发给指标端点")
	}

	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Reset: []string{MetricsTokenKey}}); err != nil {
		t.Fatal(err)
	}
	if loaded, err := New().ObservabilitySettings(ctx); err != nil || loaded.Metrics.Token != "" {
		t.Fatalf("恢复默认后令牌必须清除, err=%v", err)
	}
	changes, err := New().changes(ctx, SystemPage, model.ConfigChangeListInput{Key: MetricsTokenKey, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes.Items) < 2 {
		t.Fatalf("设置和清除各记一条变更，got %d", len(changes.Items))
	}
	cleared, set := changes.Items[0], changes.Items[1]
	if !cleared.Secret || cleared.OldValue == nil || *cleared.OldValue != "" || cleared.NewValue != nil {
		t.Fatalf("清除令牌的变更只记“已设置 → 未设置”: %+v", cleared)
	}
	if !set.Secret || set.NewValue == nil || *set.NewValue != "" {
		t.Fatalf("设置令牌的变更只记“已设置”，不记内容: %+v", set)
	}
	for _, item := range changes.Items {
		for _, value := range []*string{item.OldValue, item.NewValue} {
			if value != nil && strings.Contains(*value, token) {
				t.Fatal("变更记录不能含有令牌")
			}
		}
	}
}

// 密文配置不能用空值保存（空值在页面上表示不修改）；要删除请点「清除」（恢复默认）。
func TestSecretSettingRejectsAnEmptyValuePostgres(t *testing.T) {
	ctx, _ := platformObservabilityContext(t)

	err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{MetricsTokenKey: ""}})

	if err == nil || !strings.Contains(err.Error(), "「清除」") {
		t.Fatalf("SaveSettings() = %v, want a hint to clear it instead", err)
	}
}

// 指标端点监听本机以外的地址时必须有令牌：保存时按保存后的整体设置校验，令牌可以已经保存过，也可以同时提交。
func TestMetricsAddressBeyondLoopbackNeedsATokenPostgres(t *testing.T) {
	ctx, applied := platformObservabilityContext(t)
	token := strings.Repeat("k", 32)

	err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{MetricsAddressKey: "10.0.0.8:9464"}})
	if err == nil || !strings.Contains(err.Error(), "访问令牌") {
		t.Fatalf("没有令牌时 SaveSettings() = %v, want a token error", err)
	}
	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{MetricsAddressKey: "10.0.0.8:9464", MetricsTokenKey: token}}); err != nil {
		t.Fatalf("同时提交地址和令牌应当成功: %v", err)
	}
	if last := (*applied)[len(*applied)-1]; last.Metrics.Address != "10.0.0.8:9464" || last.Metrics.Token != token {
		t.Fatalf("保存后下发的设置 = %v", last)
	}
	err = New().UpdateSettings(ctx, model.ConfigUpdateInput{Reset: []string{MetricsTokenKey}})
	if err == nil || !strings.Contains(err.Error(), "访问令牌") {
		t.Fatalf("监听内网地址时清除令牌 SaveSettings() = %v, want a token error", err)
	}
	err = New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{MetricsTokenKey: "short"}})
	if err == nil || !strings.Contains(err.Error(), "至少 32 个字符") {
		t.Fatalf("令牌太短 SaveSettings() = %v", err)
	}
	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{MetricsEnabledKey: "false"}, Reset: []string{MetricsTokenKey}}); err != nil {
		t.Fatalf("关闭指标端点时可以清除令牌: %v", err)
	}
}

func TestObservabilitySettingsReadEverySavedValuePostgres(t *testing.T) {
	ctx, _ := platformObservabilityContext(t)
	values := map[string]string{
		MetricsEnabledKey: "false", MetricsAddressKey: "127.0.0.1:19464",
		TracingEnabledKey: "true", TracingEndpointKey: "http://127.0.0.1:14318/v1/traces",
		TracingSamplePercentKey: "100", TracingServiceNameKey: "vogo-staging",
	}

	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: values}); err != nil {
		t.Fatal(err)
	}
	settings, err := New().ObservabilitySettings(ctx)

	want := observability.Settings{
		Metrics: observability.MetricsSettings{Address: "127.0.0.1:19464"},
		Tracing: observability.TracingSettings{Enabled: true, Endpoint: "http://127.0.0.1:14318/v1/traces", SamplePercent: 100, ServiceName: "vogo-staging"},
	}
	if err != nil || settings != want {
		t.Fatalf("ObservabilitySettings() = %+v, %v; want %+v", settings, err, want)
	}
}

// 监控配置是平台级的：租户看不到、也改不了。
func TestTenantsCannotSeeOrChangeObservabilitySettingsPostgres(t *testing.T) {
	ctx, _ := tenantConfigContext(t)

	settings, err := New().settings(ctx, SystemPage)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range observabilityKeys {
		if _, ok := settingByKey(t, settings, key); ok {
			t.Fatalf("租户不应看到 %s", key)
		}
	}
	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{MetricsTokenKey: strings.Repeat("x", 32)}}); err == nil {
		t.Fatal("租户不能修改平台的指标令牌")
	}
}
