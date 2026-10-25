package catalog

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// 系统配置的「恢复默认」不留删除记录，导出任务没有删除操作，二者都没有回收站。
func TestResourcesWithoutDeletionHaveNoRecycleBin(t *testing.T) {
	for _, resource := range []string{"system:config", "system:export-task"} {
		if _, ok := DeletedDataResources[resource]; ok {
			t.Fatalf("%s must not offer a recycle bin", resource)
		}
	}
}

// 初始化 SQL 按这份清单生成回收站按钮，必须与回收站目录一致，否则会留下无功能的按钮。
func TestSeededRecycleBinButtonsMatchTheCatalog(t *testing.T) {
	raw, err := os.ReadFile("../../../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	start := strings.Index(sql, "WITH resources(prefix, seed_code, label, base_id) AS (")
	if start < 0 {
		t.Fatal("recycle bin button seed not found")
	}
	block := sql[start:]
	block = block[:strings.Index(block, "), actions(")]
	seeded := map[string]string{}
	for _, row := range regexp.MustCompile(`\('([^']+)','([^']+)'`).FindAllStringSubmatch(block, -1) {
		seeded[row[1]] = row[2]
	}
	for resource := range DeletedDataResources {
		seedCode, ok := seeded[resource]
		if !ok {
			t.Fatalf("%s has a recycle bin but no seeded buttons", resource)
		}
		if seedCode != DeletedDataSeedCode(resource) {
			t.Fatalf("%s seed code %s differs from the catalog %s", resource, seedCode, DeletedDataSeedCode(resource))
		}
	}
	for resource := range seeded {
		if _, ok := DeletedDataResources[resource]; !ok {
			t.Fatalf("seeded recycle bin buttons for %s have no recycle bin", resource)
		}
	}
}
