package repocheck

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// tenantIndexWithoutTenantPrefix 登记租户表里第一列不是 tenant_id 的索引和理由。
// 租户表的每条查询都限定一个租户，不以 tenant_id 开头的索引（包括主键）会把别的租户的行一起扫，
// 只有按全局唯一的值查、命中的只有本租户的行时才可以例外。
var tenantIndexWithoutTenantPrefix = map[string]string{
	"idx_sys_log_target_ids":                        "GIN 索引按全局唯一的对象编号查操作日志，命中的只有本租户的行；租户表按租户分区，每个分区只装一个租户的行，索引里不必带 tenant_id",
	"idx_sys_attachment_name_trgm":                  trigramIndexReason,
	"idx_admin_user_username_trgm":                  trigramIndexReason,
	"idx_admin_user_real_name_trgm":                 trigramIndexReason,
	"idx_cms_article_title_trgm":                    trigramIndexReason,
	"idx_cms_article_summary_trgm":                  trigramIndexReason,
	"idx_cms_article_content_trgm":                  trigramIndexReason,
	"idx_admin_external_identity_username_trgm":     trigramIndexReason,
	"idx_admin_external_identity_display_name_trgm": trigramIndexReason,
	"idx_sys_gallery_image_name_trgm":               trigramIndexReason,
	"idx_sys_log_username_trgm":                     trigramIndexReason,
	"idx_sys_login_log_username_trgm":               trigramIndexReason,
	"idx_sys_login_log_ip_trgm":                     trigramIndexReason,
	"idx_tenant_member_user_id_trgm":                trigramIndexReason,
	"idx_tenant_member_username_trgm":               trigramIndexReason,
	"idx_tenant_member_nickname_trgm":               trigramIndexReason,
	"idx_tenant_member_real_name_trgm":              trigramIndexReason,
	"idx_tenant_member_phone_trgm":                  trigramIndexReason,
	"idx_tenant_member_email_trgm":                  trigramIndexReason,
	"idx_tenant_member_keyword_week":                trigramIndexReason,
	"idx_tenant_member_login_log_username_trgm":     trigramIndexReason,
	"idx_tenant_member_login_log_ip_trgm":           trigramIndexReason,
	"idx_tenant_member_notice_search_trgm":          trigramIndexReason,
	"idx_notification_delivery_title_trgm":          trigramIndexReason,
	"idx_notification_delivery_user_name_trgm":      trigramIndexReason,
	"idx_flow_instance_title_trgm":                  trigramIndexReason,
	"idx_flow_instance_number_trgm":                 trigramIndexReason,
	"idx_flow_instance_business_key_trgm":           trigramIndexReason,
}

// trigramIndexReason 是模糊搜索用的 trigram 索引的例外理由。
const trigramIndexReason = "模糊搜索（ILIKE '%关键字%'）用的 trigram 索引；租户表按租户分区，每个分区只装一个租户的行，" +
	"索引里不必带 tenant_id"

type sharedIndex struct {
	name      string
	table     string
	method    string
	columns   []string
	isPartial bool
	isUnique  bool
	isPrimary bool
}

type sharedTable struct {
	name    string
	columns map[string]bool
}

var (
	rlsTablePattern    = regexp.MustCompile(`ALTER TABLE shared\.([a-z0-9_]+) ENABLE ROW LEVEL SECURITY;`)
	createIndexPattern = regexp.MustCompile(`(?m)^CREATE (UNIQUE )?INDEX (?:IF NOT EXISTS )?([a-z0-9_]+) ON shared\.([a-z0-9_]+)\s*(?:USING ([a-z]+) )?\(`)
	createTablePattern = regexp.MustCompile(`CREATE TABLE shared\.([a-z0-9_]+) \(`)
	tableKeyPattern    = regexp.MustCompile(`(?:CONSTRAINT ([a-z0-9_]+) )?(UNIQUE|PRIMARY KEY) ?\(([^)]*)\)`)
	inlineKeyPattern   = regexp.MustCompile(`(?m)^\s*([a-z0-9_]+) [^,\n]*?\b(UNIQUE|PRIMARY KEY)\b`)
	columnNamePattern  = regexp.MustCompile(`(?m)^\s*([a-z0-9_]+) [a-z]`)
)

func TestTenantTableIndexesStartWithTenantID(t *testing.T) {
	tables, indexes := readSharedTenantIndexes(t)
	used := map[string]bool{}
	for _, index := range indexes {
		if tables[index.table] == nil || index.columns[0] == "tenant_id" {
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

// 有 id 列的租户表主键是 (tenant_id, id)：主键只建在 id 上时，按 id 排序取数会顺着主键扫过别的租户的行。
func TestTenantTablePrimaryKeyIsTenantAndID(t *testing.T) {
	tables, indexes := readSharedTenantIndexes(t)
	primary := map[string]sharedIndex{}
	for _, index := range indexes {
		if index.isPrimary {
			primary[index.table] = index
		}
	}
	for name, table := range tables {
		key, ok := primary[name]
		switch {
		case !ok:
			t.Errorf("租户表 %s 没有主键", name)
		case table.columns["id"] && strings.Join(key.columns, ",") != "tenant_id,id":
			t.Errorf("租户表 %s 的主键是 (%s)，要写成 PRIMARY KEY (tenant_id, id)", name, strings.Join(key.columns, ", "))
		}
	}
}

// 非唯一的完整 btree 索引，列是同表另一条完整 btree 索引（含主键）的前缀时，是被覆盖的重复索引。
func TestTenantTableHasNoPrefixCoveredIndex(t *testing.T) {
	tables, indexes := readSharedTenantIndexes(t)
	for _, index := range indexes {
		if tables[index.table] == nil || !isFullBtree(index) || index.isUnique {
			continue
		}
		for _, other := range indexes {
			if other.name != index.name && other.table == index.table && isFullBtree(other) && hasColumnPrefix(other.columns, index.columns) {
				t.Errorf("租户表 %s 的索引 %s (%s) 已被 %s 的前缀覆盖，删掉它",
					index.table, index.name, strings.Join(index.columns, ", "), other.name)
				break
			}
		}
	}
}

func isFullBtree(index sharedIndex) bool {
	return index.method == "btree" && !index.isPartial
}

func hasColumnPrefix(columns, prefix []string) bool {
	if len(prefix) > len(columns) {
		return false
	}
	for i := range prefix {
		if columns[i] != prefix[i] {
			return false
		}
	}
	return true
}

func readSharedTenantIndexes(t *testing.T) (map[string]*sharedTable, []sharedIndex) {
	t.Helper()
	content, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	rls := map[string]bool{}
	for _, match := range rlsTablePattern.FindAllStringSubmatch(sql, -1) {
		rls[match[1]] = true
	}
	if len(rls) == 0 {
		t.Fatal("shared.sql 里没有找到启用 RLS 的租户表")
	}
	tables, keys := parseSharedTables(t, sql)
	for name := range tables {
		if !rls[name] {
			delete(tables, name)
		}
	}
	for name := range rls {
		if tables[name] == nil {
			t.Fatalf("启用 RLS 的 %s 在 shared.sql 里找不到建表语句", name)
		}
	}
	return tables, append(parseCreateIndexes(t, sql), keys...)
}

// parseSharedTables 取每张表的列，以及建表语句里的主键和 UNIQUE 约束（它们也会建索引）；没写名字的用表名和列表示。
func parseSharedTables(t *testing.T, sql string) (map[string]*sharedTable, []sharedIndex) {
	t.Helper()
	tables := map[string]*sharedTable{}
	var keys []sharedIndex
	for _, loc := range createTablePattern.FindAllStringSubmatchIndex(sql, -1) {
		name := sql[loc[2]:loc[3]]
		closing := matchingParen(sql, loc[1]-1)
		if closing < 0 {
			t.Fatalf("shared.sql 里 %s 的建表语句括号不配对", name)
		}
		body := sql[loc[1]:closing]
		table := &sharedTable{name: name, columns: map[string]bool{}}
		for _, column := range columnNamePattern.FindAllStringSubmatch(body, -1) {
			if column[1] != "constraint" && column[1] != "primary" && column[1] != "unique" {
				table.columns[column[1]] = true
			}
		}
		tables[name] = table
		for _, key := range tableKeyPattern.FindAllStringSubmatch(body, -1) {
			keys = append(keys, newTableKey(name, key[1], key[2], splitIndexColumns(key[3])))
		}
		for _, key := range inlineKeyPattern.FindAllStringSubmatch(body, -1) {
			if key[1] != "constraint" {
				keys = append(keys, newTableKey(name, "", key[2], []string{key[1]}))
			}
		}
	}
	return tables, keys
}

func newTableKey(table, name, kind string, columns []string) sharedIndex {
	isPrimary := kind == "PRIMARY KEY"
	if name == "" {
		name = table + " " + kind + "(" + strings.Join(columns, ",") + ")"
	}
	return sharedIndex{name: name, table: table, method: "btree", columns: columns, isUnique: true, isPrimary: isPrimary}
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
		if loc[8] >= 0 {
			method = sql[loc[8]:loc[9]]
		}
		// 列后面可以先有 INCLUDE (...) 再有 WHERE，所以不能只看开头。
		tail := sql[closing+1 : closing+end]
		indexes = append(indexes, sharedIndex{
			name: sql[loc[4]:loc[5]], table: sql[loc[6]:loc[7]], method: method,
			columns: splitIndexColumns(sql[open+1 : closing]), isPartial: strings.Contains(tail, "WHERE"),
			isUnique: loc[2] >= 0,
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
