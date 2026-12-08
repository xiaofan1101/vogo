package config

import (
	"os"
	"strings"
	"testing"

	"vogo/internal/base/i18n"
	"vogo/internal/testutil/sourcecheck"
)

// 每项配置的名称、说明，每个分组的标题，每个下拉、多选选项的名称都登记在翻译表里（中英文由 i18n 包的测试保证一致）。
func TestConfigTextsAreRegistered(t *testing.T) {
	for _, def := range Definitions() {
		for _, key := range []string{NameKey(def.Key), RemarkKey(def.Key)} {
			if !i18n.Has(key) {
				t.Errorf("translation catalog has no %s", key)
			}
		}
		if def.Kind == KindSelect || def.Kind == KindMultiSelect {
			for _, option := range def.Options {
				if key := OptionKey(def.Key, option); !i18n.Has(key) {
					t.Errorf("translation catalog has no %s", key)
				}
			}
		}
	}
	for _, group := range ConfigGroups {
		if !i18n.Has(GroupKey(group)) {
			t.Errorf("translation catalog has no %s", GroupKey(group))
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
	cmd, err := os.ReadFile("../../../boot/boot.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cmd), "systemconfig.Config().StartRuntimeRefresh(ctx)") {
		t.Fatal("server startup must start the runtime config refresher")
	}
}
