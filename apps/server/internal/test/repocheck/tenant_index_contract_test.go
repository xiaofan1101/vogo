package repocheck

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// tenantIndexWithoutTenantPrefix 登记租户表里第一列不是 tenant_id 的索引和理由。
// 租户表的每条查询都限定一个租户，不以 tenant_id 开头的索引会把别的租户的行一起扫，
// 只有按全局唯一的值查、命中的只有本租户的行时才可以例外。
var tenantIndexWithoutTenantPrefix = map[string]string{
	"idx_sys_log_target_ids": "GIN 索引按全局唯一的对象编号查操作日志，命中的只有本租户的行；btree 列要放进 GIN 索引得装 btree_gin 扩展",
}

type sharedIndex struct {
	name      string
	table     string
	method    string
	columns   []string
	isPartial bool
}

var (
	rlsTablePattern    = regexp.MustCompile(`ALTER TABLE shared\.([a-z0-9_]+) ENABLE ROW LEVEL SECURITY;`)
	createIndexPattern = regexp.MustCompile(`(?m)^CREATE (?:UNIQUE )?INDEX (?:IF NOT EXISTS )?([a-z0-9_]+) ON shared\.([a-z0-9_]+)\s*(?:USING ([a-z]+) )?\(`)
	createTablePattern = regexp.MustCompile(`CREATE TABLE shared\.([a-z0-9_]+) \(`)
	uniqueKeyPattern   = regexp.MustCompile(`(?:CONSTRAINT ([a-z0-9_]+) )?UNIQUE ?\(([^)]*)\)`)
)

func TestTenantTableIndexesStartWithTenantID(t *testing.T) {
	tables, indexes := readSharedTenantIndexes(t)
	used := map[string]bool{}
	for _, index := range indexes {
		if !tables[index.table] || index.columns[0] == "tenant_id" {
			continue
		}
		if _, ok := tenantIndexWithoutTenantPrefix[index.name]; ok {
			used[index.name] = true
			continue
		}
		t.Errorf("租户表 %s 的索引 %s 第一列是 %q，不是 tenant_id；改成 (tenant_id, ...)，或在 tenantIndexWithoutTenantPrefix 写明理由",
			index.table, index.name, index.columns[0])
	}
	for name := range tenantIndexWithoutTenantPrefix {
		if !used[name] {
			t.Errorf("tenantIndexWithoutTenantPrefix 登记的 %s 已不在 shared.sql 里或已以 tenant_id 开头，删掉这条登记", name)
		}
	}
}

// 已有以 tenant_id 开头的完整 btree 索引时，只建在 tenant_id 上的单列索引是被前缀覆盖的重复索引。
func TestTenantTableHasNoRedundantTenantOnlyIndex(t *testing.T) {
	tables, indexes := readSharedTenantIndexes(t)
	covering := map[string]string{}
	for _, index := range indexes {
		if tables[index.table] && isFullBtree(index) && index.columns[0] == "tenant_id" && len(index.columns) > 1 {
			covering[index.table] = index.name
		}
	}
	for _, index := range indexes {
		if !tables[index.table] || !isFullBtree(index) || len(index.columns) != 1 || index.columns[0] != "tenant_id" {
			continue
		}
		if cover, ok := covering[index.table]; ok {
			t.Errorf("租户表 %s 的单列索引 %s 已被 %s 的前缀覆盖，删掉它", index.table, index.name, cover)
		}
	}
}

func isFullBtree(index sharedIndex) bool {
	return index.method == "btree" && !index.isPartial
}

func readSharedTenantIndexes(t *testing.T) (map[string]bool, []sharedIndex) {
	t.Helper()
	content, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	tables := map[string]bool{}
	for _, match := range rlsTablePattern.FindAllStringSubmatch(sql, -1) {
		tables[match[1]] = true
	}
	if len(tables) == 0 {
		t.Fatal("shared.sql 里没有找到启用 RLS 的租户表")
	}
	return tables, append(parseCreateIndexes(t, sql), parseUniqueConstraints(t, sql)...)
}

// parseUniqueConstraints 取建表语句里的 UNIQUE 约束，它们也会建唯一索引；没写名字的用表名和列表示。
func parseUniqueConstraints(t *testing.T, sql string) []sharedIndex {
	t.Helper()
	var indexes []sharedIndex
	for _, loc := range createTablePattern.FindAllStringSubmatchIndex(sql, -1) {
		table := sql[loc[2]:loc[3]]
		closing := matchingParen(sql, loc[1]-1)
		if closing < 0 {
			t.Fatalf("shared.sql 里 %s 的建表语句括号不配对", table)
		}
		for _, unique := range uniqueKeyPattern.FindAllStringSubmatch(sql[loc[1]:closing], -1) {
			name := unique[1]
			if name == "" {
				name = table + " UNIQUE(" + unique[2] + ")"
			}
			indexes = append(indexes, sharedIndex{name: name, table: table, method: "btree", columns: splitIndexColumns(unique[2])})
		}
	}
	return indexes
}

func parseCreateIndexes(t *testing.T, sql string) []sharedIndex {
	t.Helper()
	var indexes []sharedIndex
	for _, loc := range createIndexPattern.FindAllStringSubmatchIndex(sql, -1) {
		open := loc[1] - 1
		closing := matchingParen(sql, open)
		if closing < 0 {
			t.Fatalf("shared.sql 的索引语句括号不配对：%s", sql[loc[0]:loc[1]])
		}
		end := strings.Index(sql[closing:], ";")
		if end < 0 {
			t.Fatalf("shared.sql 的索引语句没有分号结尾：%s", sql[loc[0]:loc[1]])
		}
		method := "btree"
		if loc[6] >= 0 {
			method = sql[loc[6]:loc[7]]
		}
		tail := strings.TrimSpace(sql[closing+1 : closing+end])
		indexes = append(indexes, sharedIndex{
			name: sql[loc[2]:loc[3]], table: sql[loc[4]:loc[5]], method: method,
			columns: splitIndexColumns(sql[open+1 : closing]), isPartial: strings.HasPrefix(tail, "WHERE"),
		})
	}
	if len(indexes) == 0 {
		t.Fatal("shared.sql 里没有解析到索引")
	}
	return indexes
}

// matchingParen 返回 open 处左括号对应的右括号位置，找不到时返回 -1。
func matchingParen(text string, open int) int {
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// splitIndexColumns 按顶层逗号拆分索引列，表达式里的逗号不拆。
func splitIndexColumns(list string) []string {
	var columns []string
	depth, start := 0, 0
	for i, char := range list {
		switch char {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				columns = append(columns, strings.TrimSpace(list[start:i]))
				start = i + 1
			}
		}
	}
	return append(columns, strings.TrimSpace(list[start:]))
}
