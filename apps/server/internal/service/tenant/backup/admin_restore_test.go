package backup

import (
	"slices"
	"strings"
	"testing"
)

// 恢复回原租户时管理员的登录凭据不回滚：admin_user 的每一列都要归进保持恢复前的值的凭据列（adminCredentialColumns）或照旧回滚的列
// （adminRestoredColumns）之一，只能归一类；以后给管理员表加列不归类就失败，免得新的凭据列被悄悄回滚。
func TestEveryAdminColumnIsClassifiedForRestore(t *testing.T) {
	columns := sharedTableColumns(t, "admin_user")
	for _, column := range columns {
		kept, restored := adminCredentialColumns[column] != "", adminRestoredColumns[column] != ""
		if kept == restored {
			t.Errorf("admin_user.%s must be in exactly one of adminCredentialColumns and adminRestoredColumns (kept=%v restored=%v)", column, kept, restored)
		}
	}
	for _, column := range append(keysOf(adminCredentialColumns), keysOf(adminRestoredColumns)...) {
		if !slices.Contains(columns, column) {
			t.Errorf("%s is classified but is not an admin_user column", column)
		}
	}
}

// 账号名保持恢复前的值后，恢复后没删除的管理员可能撞名（唯一索引只管没删除的、区分大小写）：现在的名字优先，恢复前在用的留着，
// 恢复前已删除、被备份恢复成在用的其次，只在备份里有的最后；后来的换成「原名_restored」，已被占（含已删除的管理员）就往后编号，
// 原名太长时截短到 64 个字符以内。
func TestPlanAdminRenamesKeepsCurrentNamesFirst(t *testing.T) {
	// Arrange：撞名的管理员按（账号名、先后、编号）排好，和 restoreAdminRenamesTx 的查询一样。
	long := strings.Repeat("长", adminUsernameMaxLength)
	candidates := []adminRenameCandidate{
		{Id: 1, Username: "ops", Rank: 0}, // 恢复前在用
		{Id: 2, Username: "ops", Rank: 1}, // 两边都有，恢复前已删除
		{Id: 9, Username: "ops", Rank: 2}, // 只在备份里有
		{Id: 3, Username: long, Rank: 0},
		{Id: 7, Username: long, Rank: 2},
	}
	existing := []string{"ops_restored"} // 已删除的管理员也占着名字

	// Act
	renamed := planAdminRenames(candidates, existing)

	// Assert
	want := []adminRename{
		{Id: "2", From: "ops", To: "ops_restored_2"},
		{Id: "9", From: "ops", To: "ops_restored_3"},
		{Id: "7", From: long, To: strings.Repeat("长", adminUsernameMaxLength-len(adminRestoredUsernameSuffix)) + adminRestoredUsernameSuffix},
	}
	if !slices.Equal(renamed, want) {
		t.Fatalf("renamed = %+v, want %+v", renamed, want)
	}
}
