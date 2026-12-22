package repocheck

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"vogo/internal/library/i18n"
	"vogo/internal/library/recyclecatalog"
)

var (
	recycleTablePattern = regexp.MustCompile(`(?s)CREATE TABLE shared\.(\w+) \((.*?)\n\)`)
	checkInPattern      = regexp.MustCompile(`CHECK \((\w+) IN \(([^)]*)\)\)`)
	quotedPattern       = regexp.MustCompile(`'([^']+)'`)
)

// 回收站里存代码的列：初始化 SQL 允许的每个取值都要有名称，名称编码都要登记。少一个，页面上就会露出代码。
func TestRecycleBinNamesEveryCodeAllowedByTheInitialSchema(t *testing.T) {
	raw, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string][]string{}
	for _, table := range recycleTablePattern.FindAllStringSubmatch(string(raw), -1) {
		for _, check := range checkInPattern.FindAllStringSubmatch(table[2], -1) {
			for _, code := range quotedPattern.FindAllStringSubmatch(check[2], -1) {
				allowed[table[1]+"."+check[1]] = append(allowed[table[1]+"."+check[1]], code[1])
			}
		}
	}
	var checked []string
	for resource, definition := range recyclecatalog.DeletedDataResources {
		for field, names := range definition.CodeNames {
			if !slices.Contains(definition.Fields, field) {
				t.Errorf("%s 登记了名称的列 %s 不在展示列里", resource, field)
			}
			for code, key := range names {
				if !i18n.Has(key) {
					t.Errorf("%s.%s 的取值 %s 没有登记名称 %s", resource, field, code, key)
				}
			}
			codes := allowed[definition.Table+"."+field]
			for _, code := range codes {
				if names[code] == "" {
					t.Errorf("%s.%s 的取值 %s 没有名称", resource, field, code)
				}
			}
			if len(codes) > 0 {
				checked = append(checked, definition.Table+"."+field)
			}
		}
	}
	slices.Sort(checked)
	// 附件的存储方式和 Agent 类型在 SQL 里没有列出取值。
	want := []string{"agent_configuration.route_strategy", "job_alert_rule.channel", "job_dependency.condition", "monitor_alert_rule.metric"}
	if !slices.Equal(checked, want) {
		t.Errorf("对照了取值约束的列 = %v，应为 %v", checked, want)
	}
}
