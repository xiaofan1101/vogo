package repocheck

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// 租户业务表都按 tenant_id 列表分区，每个租户一个分区（manifest/sql/tenant_partitions.sql）。shared.sql 里每张表都要写成
// 分区父表；平台租户 default 的分区由 shared.sql 里调用分区函数建，种子数据经父表写进分区，所以每张表建好之后、写它的
// 种子之前要调用过一次，最后一张表之后也要调用（否则 default 缺这张表的分区，平台租户写不进去）。
func TestSharedInitSQLTablesArePartitionedByTenant(t *testing.T) {
	raw, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	createTable := regexp.MustCompile(`(?ms)^CREATE TABLE shared\.([a-z0-9_]+) \(.*?^\)([^;\n]*);$`)
	defaultPartitions := regexp.MustCompile(`(?m)^SELECT public\.vogo_create_tenant_partitions\('default'\);$`)
	calls := defaultPartitions.FindAllStringIndex(sql, -1)
	if len(calls) == 0 {
		t.Fatal("shared.sql must create the partitions of the platform tenant default")
	}
	nextCall := func(after int) int {
		for _, call := range calls {
			if call[0] > after {
				return call[0]
			}
		}
		return -1
	}
	tables := createTable.FindAllStringSubmatchIndex(sql, -1)
	if len(tables) == 0 {
		t.Fatal("no shared table found in shared.sql")
	}
	for _, match := range tables {
		table, suffix := sql[match[2]:match[3]], strings.TrimSpace(sql[match[4]:match[5]])
		if suffix != "PARTITION BY LIST (tenant_id)" {
			t.Errorf("shared.%s must be created with PARTITION BY LIST (tenant_id), got %q", table, suffix)
			continue
		}
		call := nextCall(match[1])
		if call < 0 {
			t.Errorf("shared.%s is created after the last call that builds the default tenant partitions", table)
			continue
		}
		write := regexp.MustCompile(`(?m)^INSERT INTO shared\.` + regexp.QuoteMeta(table) + `\b`).FindStringIndex(sql[match[1]:])
		if write != nil && match[1]+write[0] < call {
			t.Errorf("shared.%s is seeded before the default tenant has its partition", table)
		}
	}
}
