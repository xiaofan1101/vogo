package service

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestSystemConfigRuntimeKeysCoverVisibleConfigPage(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("../../../../apps/web-antd-vogo/src/views/system/config/index.vue")
		t.AssertNil(err)

		re := regexp.MustCompile(`key:\s*"([^"]+)"`)
		matches := re.FindAllStringSubmatch(string(source), -1)
		t.AssertGT(len(matches), 0)

		implemented := systemRuntimeConfigKeys()
		for _, match := range matches {
			key := match[1]
			t.Assert(implemented[key] != "", true)
		}
	})
}

func TestBuildSystemConfigValueQueryUsesTenantScopedSysConfig(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		query := buildSystemConfigValueQuery("shared.sys_config")
		t.Assert(strings.Contains(query, "FROM shared.sys_config"), true)
		t.Assert(strings.Contains(query, "tenant_id = $1"), true)
		t.Assert(strings.Contains(query, "key = $2"), true)
		t.Assert(strings.Contains(query, "status = 1"), true)
		t.Assert(strings.Contains(query, "deleted_at IS NULL"), true)
		t.Assert(strings.Contains(strings.ToUpper(query), "LIMIT"), false)
	})
}
