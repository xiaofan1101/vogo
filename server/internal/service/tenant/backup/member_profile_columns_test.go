package backup

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// 从备份恢复会员资料只改资料列：tenant_member 的每一列都要归进会改回的资料列（memberProfileColumns）或不动的列
// （memberKeptColumns）之一，只能归一类；以后给会员表加列不归类就失败，免得新的凭据、余额类列被悄悄改回。
func TestEveryMemberColumnIsClassifiedForProfileRestore(t *testing.T) {
	columns := sharedTableColumns(t, "tenant_member")
	for _, column := range columns {
		restored, kept := slices.Contains(memberProfileColumns, column), memberKeptColumns[column] != ""
		if restored == kept {
			t.Errorf("tenant_member.%s must be in exactly one of memberProfileColumns and memberKeptColumns (restored=%v kept=%v)", column, restored, kept)
		}
	}
	for _, column := range append(slices.Clone(memberProfileColumns), keysOf(memberKeptColumns)...) {
		if !slices.Contains(columns, column) {
			t.Errorf("%s is classified but is not a tenant_member column", column)
		}
	}
}

// sharedTableColumns 从初始化 SQL 读出 shared 下一张表的列名。
func sharedTableColumns(t *testing.T, table string) []string {
	t.Helper()
	sql, err := os.ReadFile("../../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	body := regexp.MustCompile(`(?s)CREATE TABLE shared\.` + table + ` \((.*?)\n\) PARTITION BY`).FindSubmatch(sql)
	if body == nil {
		t.Fatalf("shared.%s not found in shared.sql", table)
	}
	var columns []string
	for _, line := range strings.Split(string(body[1]), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] == "CONSTRAINT" {
			continue
		}
		columns = append(columns, fields[0])
	}
	if len(columns) < 30 {
		t.Fatalf("found only %d %s columns, the parsing is broken: %v", len(columns), table, columns)
	}
	return columns
}

func keysOf(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}
