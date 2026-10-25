package config

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

// 配置页的多语言名称表必须覆盖后端定义的每一项配置。
func TestConfigPageLabelsCoverDefinitions(t *testing.T) {
	source, err := os.ReadFile("../../../../../web-antd-vogo/src/views/system/config/config-labels.ts")
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]bool{}
	for _, match := range regexp.MustCompile(`'([a-zA-Z0-9.]+)':\s*'system\.texts\.`).FindAllStringSubmatch(string(source), -1) {
		labels[match[1]] = true
	}
	for _, def := range Definitions() {
		if !labels[def.Key] {
			t.Fatalf("config page has no label for %s", def.Key)
		}
	}
}

func TestRuntimeConfigTransactionUsesTenantScopedDAO(t *testing.T) {
	source, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	body := sourcecheck.MethodBody(t, string(source), "RuntimeValueForTenantTx")
	for _, expected := range []string{"dao.SysConfig.Ctx(ctx).TX(tx)", "TenantId: tenantId", "Key: key", "Status: 1"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("runtime config query must use the generated tenant-scoped DAO, missing %s", expected)
		}
	}
}

func TestSystemTimezoneUsesOnlyTheRuntimeConfigKey(t *testing.T) {
	source, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	body := sourcecheck.MethodBody(t, string(source), "applySystemTimezone")
	if !strings.Contains(body, `RuntimeString(ctx, "system.timezone", "Asia/Shanghai")`) {
		t.Fatal("system timezone must use the formal runtime configuration key")
	}
	if strings.Contains(body, "database.default.timezone") {
		t.Fatal("system timezone must not read the removed configuration fallback")
	}
}

func TestProcessRuntimeConfigIsReappliedOnEveryNode(t *testing.T) {
	source, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	body := sourcecheck.MethodBody(t, string(source), "StartRuntimeRefresh")
	for _, expected := range []string{"time.NewTicker(runtimeRefreshInterval)", "s.ApplyRuntime(ctx)", "ctx.Done()"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("process-wide config must be reapplied periodically on every node, missing %q", expected)
		}
	}
	cmd, err := os.ReadFile("../../../cmd/cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cmd), "systemconfig.Config().StartRuntimeRefresh(ctx)") {
		t.Fatal("server startup must start the runtime config refresher")
	}
}
