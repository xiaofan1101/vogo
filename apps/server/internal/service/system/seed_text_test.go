package system

import (
	"os"
	"regexp"
	"testing"

	"vogo/internal/i18n"
)

func readSharedSeedSQL(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// 内置字典的名称、备注和标签存的编码都已登记，登记的编码也都在初始化 SQL 里用到。
func TestBuiltInDictTextsCoverTheSeededDictionaries(t *testing.T) {
	sql := readSharedSeedSQL(t)
	used := map[string]bool{}
	for _, match := range regexp.MustCompile(`'(dict\.seed\.[A-Za-z0-9_.]+)'`).FindAllStringSubmatch(sql, -1) {
		used[match[1]] = true
		if !i18n.Has(match[1]) {
			t.Errorf("初始化 SQL 里的 %s 没有登记在翻译表里", match[1])
		}
	}
	if len(used) == 0 {
		t.Fatal("no seeded dictionary texts found")
	}
	for _, key := range i18n.KeysWithPrefix(dictSeedKeyPrefix) {
		if !used[key] {
			t.Errorf("翻译表里的 %s 没有在初始化 SQL 里用到", key)
		}
	}
}
