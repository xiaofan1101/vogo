package repocheck

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"vogo/internal/consts"
)

// memberTablesNotListed 是 shared 下以 tenant_member 开头、却不算会员数据（恢复回原租户时跟着回滚）的表，每张写明理由。
// 现在没有：会员相关的表都按会员数据对待。
var memberTablesNotListed = map[string]string{}

// 2026-12-15 维护人定：恢复回原租户时会员相关数据整体不回滚。shared 下以 tenant_member 开头的表都要列进 consts.MemberTables，
// 或在 memberTablesNotListed 里写明理由；新加的会员表不归类就失败，免得恢复时悄悄回滚了会员数据。
func TestMemberTablesListEveryMemberTable(t *testing.T) {
	sql, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	matches := regexp.MustCompile(`CREATE TABLE (?:IF NOT EXISTS )?shared\.(tenant_member(?:_[a-z0-9_]+)?) \(`).FindAllStringSubmatch(string(sql), -1)
	if len(matches) == 0 {
		t.Fatal("no member tables found in shared.sql")
	}
	tables := make([]string, 0, len(matches))
	for _, match := range matches {
		table := match[1]
		tables = append(tables, table)
		if !slices.Contains(consts.MemberTables, table) && memberTablesNotListed[table] == "" {
			t.Errorf("%s must be listed in consts.MemberTables, or in memberTablesNotListed with the reason it is rolled back", table)
		}
	}
	for _, table := range consts.MemberTables {
		if !slices.Contains(tables, table) {
			t.Errorf("consts.MemberTables lists %s, which is not a member table in shared.sql", table)
		}
	}
}
