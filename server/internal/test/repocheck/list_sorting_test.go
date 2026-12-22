package repocheck

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/listfilter"
)

// 普通列表和导出使用同一份列白名单。对照初始化 SQL 检查映射，并核实大表具备双向扫描的非空索引前缀。
func TestSortableColumnsHaveStorageAndLargeTableIndexes(t *testing.T) {
	raw, err := os.ReadFile("../../../hack/tools/sqlperf/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var profile struct {
		Tables map[string]struct {
			Class string `yaml:"class"`
		} `yaml:"tables"`
	}
	if err := yaml.Unmarshal(raw, &profile); err != nil {
		t.Fatal(err)
	}
	sql := ""
	for _, name := range []string{"shared", "public"} {
		b, err := os.ReadFile("../../../manifest/sql/" + name + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		sql += strings.ToLower(string(b))
	}
	dedicated := map[string]string{"subscription": "tenant_order", "dataExport": "tenant_backup_record", "configChange": "sys_config_change", "delivery": "notification_delivery", "templates": "notification_message_template", "flowDefinition": "flow_definition"}
	capitals := regexp.MustCompile(`[A-Z]`)
	for key, resource := range listfilter.Catalog {
		if len(resource.Sortable) == 0 {
			continue
		}
		owner, _ := fieldpolicy.ResourceFor(fieldpolicy.Catalog.FilterOwners[key])
		table := owner.Table
		if table == "" {
			table = dedicated[key]
		}
		body := regexp.MustCompile(`(?s)create table (?:shared|public)\.` + regexp.QuoteMeta(table) + ` \((.*?)\n\)`).FindStringSubmatch(sql)
		if table == "" || len(body) < 2 {
			t.Errorf("%s has no table (%s)", key, table)
			continue
		}
		for _, field := range resource.Sortable {
			col := strings.ToLower(capitals.ReplaceAllString(field, "_$0"))
			def := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(col) + `\s+.*`).FindString(body[1])
			if def == "" {
				t.Errorf("%s.%s missing %s.%s", key, field, table, col)
				continue
			}
			switch profile.Tables[table].Class {
			case "hot", "entity", "log":
				if !strings.Contains(def, "not null") {
					t.Errorf("%s.%s may be null", table, col)
				}
				expr := col + `\b`
				if key == "member" && field == "username" {
					expr = `lower\(\(?username\b`
				}
				idx := regexp.MustCompile(`(?m)^create (?:unique )?index \w+ on shared\.` + table + ` (?:using btree )?\(tenant_id,\s*` + expr + `.*`)
				found := false
				for _, line := range idx.FindAllString(sql, -1) {
					if !strings.Contains(line, " where ") || strings.Contains(line, "deleted_at is null") {
						found = true
					}
				}
				if !found {
					t.Errorf("missing tenant index for %s.%s", table, col)
				}
			}
		}
	}
}
