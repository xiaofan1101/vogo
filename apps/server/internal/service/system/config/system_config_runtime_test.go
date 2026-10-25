package config

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/testutil/sourcecheck"
)

func TestSystemConfigRuntimeKeysCoverVisibleConfigPage(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("../../../../../web-antd-vogo/src/views/system/config/index.vue")
		t.AssertNil(err)

		re := regexp.MustCompile(`key:\s*['"]([^'"]+)['"]`)
		matches := re.FindAllStringSubmatch(string(source), -1)
		t.AssertGT(len(matches), 0)

		implemented := systemRuntimeConfigKeys()
		for _, match := range matches {
			key := match[1]
			t.Assert(implemented[key] != "", true)
		}
	})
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
