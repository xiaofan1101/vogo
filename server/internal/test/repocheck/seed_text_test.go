package repocheck

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"vogo/internal/library/i18n"
)

// seedKeysWrittenByCode 是代码运行时写入的内置数据编码（不在初始化 SQL 里），如创建租户时建的管理员角色。
var seedKeysWrittenByCode = map[string]bool{
	"role.seed.tenant_admin":        true,
	"role.seed.tenant_admin_remark": true,
}

// 初始化 SQL 里的内置数据编码（内置菜单的标题，内置角色、部门、岗位、定时任务、字典的名称和说明）都已登记中英文，
// 登记的编码也都在初始化 SQL 或代码里用到。内置菜单的回收站按钮标题由 SQL 拼出来，菜单编码的反向检查在
// TestBuiltInMenuTitlesCoverTheSeededMenusPostgres。
func TestSeedTextsCoverTheInitialData(t *testing.T) {
	raw, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, match := range regexp.MustCompile(`'([a-z][a-z0-9_]*\.seed\.[A-Za-z0-9_.-]+)'`).FindAllStringSubmatch(string(raw), -1) {
		used[match[1]] = true
		if !i18n.Has(match[1]) {
			t.Errorf("初始化 SQL 里的 %s 没有登记在翻译表里", match[1])
		}
	}
	for _, domain := range []string{"role", "dept", "post", "cron", "dict"} {
		keys := i18n.SeedKeys(domain)
		if len(keys) == 0 {
			t.Errorf("领域 %s 没有内置数据编码", domain)
		}
		for _, key := range keys {
			if !used[key] && !seedKeysWrittenByCode[key] {
				t.Errorf("翻译表里的 %s 没有在初始化 SQL 里用到", key)
			}
		}
	}
	for key := range seedKeysWrittenByCode {
		if !strings.Contains(key, ".seed.") || !i18n.Has(key) {
			t.Errorf("代码写入的内置数据编码 %s 没有登记", key)
		}
	}
}
