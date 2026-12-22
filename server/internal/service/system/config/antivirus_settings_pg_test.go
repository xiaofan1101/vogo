package config

import (
	"bufio"
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

var antivirusKeys = []string{UploadAntivirusEnabledKey, UploadAntivirusAddressKey, UploadAntivirusTimeoutSecondsKey, UploadAntivirusMaxSizeMbKey}

// platformAntivirusContext 返回平台管理员上下文，测试结束时恢复病毒扫描配置的默认值。
func platformAntivirusContext(t *testing.T) context.Context {
	t.Helper()
	pgtest.RequireDB(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	t.Cleanup(func() {
		if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Reset: antivirusKeys}); err != nil {
			t.Errorf("reset antivirus settings: %v", err)
		}
	})
	return ctx
}

// fakeClamd 监听本机随机端口，对 zPING 回复 PONG，返回它的地址。
func fakeClamd(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				if command, err := bufio.NewReader(conn).ReadString(0); err == nil && command == "zPING\x00" {
					_, _ = io.WriteString(conn, "PONG\x00")
				}
			}()
		}
	}()
	return listener.Addr().String()
}

// closedAddress 返回一个当前没有监听的本机地址。
func closedAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	return address
}

func TestAntivirusIsOffUntilEnabledInSettingsPostgres(t *testing.T) {
	ctx := platformAntivirusContext(t)

	config, err := New().AntivirusConfig(ctx)

	if err != nil || config.Enabled {
		t.Fatalf("没有保存过时不扫描, got %+v err=%v", config, err)
	}
}

// 开启扫描或改 clamd 地址时，保存前先连一次 clamd：连不上不保存，避免误开后全平台的上传都被拒绝。
func TestEnablingAntivirusPingsClamdBeforeSavingPostgres(t *testing.T) {
	ctx := platformAntivirusContext(t)

	err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{
		UploadAntivirusEnabledKey: "true", UploadAntivirusAddressKey: closedAddress(t), UploadAntivirusTimeoutSecondsKey: "2",
	}})
	if err == nil || !strings.Contains(err.Error(), "clamd") {
		t.Fatalf("clamd 连不上时 SaveSettings() = %v, want a clamd error", err)
	}
	if config, err := New().AntivirusConfig(ctx); err != nil || config.Enabled {
		t.Fatalf("连不上 clamd 时不能保存开启, got %+v err=%v", config, err)
	}

	address := fakeClamd(t)
	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{
		UploadAntivirusEnabledKey: "true", UploadAntivirusAddressKey: address, UploadAntivirusTimeoutSecondsKey: "5", UploadAntivirusMaxSizeMbKey: "200",
	}}); err != nil {
		t.Fatalf("clamd 正常时应当保存成功: %v", err)
	}
	config, err := New().AntivirusConfig(ctx)
	if err != nil || !config.Enabled || config.Address != address || config.Timeout != 5*time.Second || config.MaxBytes != 200<<20 {
		t.Fatalf("AntivirusConfig() = %+v, %v", config, err)
	}

	// 已经开启时只改上限不再连 clamd；改地址要重新测试。
	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{UploadAntivirusMaxSizeMbKey: "100"}}); err != nil {
		t.Fatalf("只改上限不需要连 clamd: %v", err)
	}
	err = New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{UploadAntivirusAddressKey: closedAddress(t)}})
	if err == nil || !strings.Contains(err.Error(), "clamd") {
		t.Fatalf("改成连不上的地址 SaveSettings() = %v, want a clamd error", err)
	}

	// clamd 坏了也能关闭扫描。
	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{UploadAntivirusEnabledKey: "false", UploadAntivirusAddressKey: closedAddress(t)}}); err != nil {
		t.Fatalf("关闭扫描不需要连 clamd: %v", err)
	}
}

func TestAntivirusSettingsRejectInvalidValuesPostgres(t *testing.T) {
	ctx := platformAntivirusContext(t)

	for name, values := range map[string]map[string]string{
		"地址缺端口":     {UploadAntivirusAddressKey: "clamav"},
		"超时为 0":     {UploadAntivirusTimeoutSecondsKey: "0"},
		"上限超过 5120": {UploadAntivirusMaxSizeMbKey: "5121"},
	} {
		if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: values}); err == nil {
			t.Fatalf("%s 应当保存失败", name)
		}
	}
}

// 病毒扫描是平台级配置：租户看不到，也不能关掉。
func TestTenantsCannotSeeOrChangeAntivirusSettingsPostgres(t *testing.T) {
	ctx, _ := tenantConfigContext(t)

	settings, err := New().settings(ctx, SystemPage)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range antivirusKeys {
		if _, ok := settingByKey(t, settings, key); ok {
			t.Fatalf("租户不应看到 %s", key)
		}
	}
	if err := New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{UploadAntivirusEnabledKey: "false"}}); err == nil {
		t.Fatal("租户不能关掉病毒扫描")
	}
}
