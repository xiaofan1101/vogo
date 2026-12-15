package backup

import (
	"slices"
	"strings"
	"testing"
	"time"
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
func TestRenameCollidingAdminsKeepsCurrentNamesFirst(t *testing.T) {
	// Arrange
	const deleted = "2026-12-01T00:00:00Z"
	long := strings.Repeat("长", adminUsernameMaxLength)
	current := map[int64]map[string]any{
		1: {"deleted_at": nil}, 2: {"deleted_at": deleted}, 3: {"deleted_at": nil},
	}
	rows := []map[string]any{
		{"id": int64(9), "username": "ops", "deleted_at": nil},              // 只在备份里有
		{"id": int64(2), "username": "ops", "deleted_at": nil},              // 两边都有，恢复前已删除
		{"id": int64(1), "username": "ops", "deleted_at": nil},              // 恢复前在用
		{"id": int64(5), "username": "ops_restored", "deleted_at": deleted}, // 已删除的也占着名字
		{"id": int64(6), "username": "OPS", "deleted_at": nil},              // 只差大小写，不算撞名
		{"id": int64(3), "username": long, "deleted_at": nil},
		{"id": int64(7), "username": long, "deleted_at": nil},
	}

	// Act
	renamedAt := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	renamed := renameCollidingAdmins(rows, current, renamedAt)

	// Assert
	want := []adminRename{
		{Id: "2", From: "ops", To: "ops_restored_2"},
		{Id: "7", From: long, To: strings.Repeat("长", adminUsernameMaxLength-len(adminRestoredUsernameSuffix)) + adminRestoredUsernameSuffix},
		{Id: "9", From: "ops", To: "ops_restored_3"},
	}
	if !slices.Equal(renamed, want) {
		t.Fatalf("renamed = %+v, want %+v", renamed, want)
	}
	names := map[int64]string{}
	for _, row := range rows {
		names[restoreInt64(row["id"])] = adminUsername(row)
	}
	if names[1] != "ops" || names[6] != "OPS" || names[3] != long || names[7] != want[1].To {
		t.Errorf("rows must carry the new usernames, got %v", names)
	}
	// 换了名字的写上标记（改名前的账号名和时间），没换的不写。
	for _, row := range rows {
		from, marked := row["restore_renamed_from"]
		switch id := restoreInt64(row["id"]); id {
		case 2, 7, 9:
			if from != map[int64]string{2: "ops", 7: long, 9: "ops"}[id] || row["restore_renamed_at"] != "2026-12-15T08:00:00Z" {
				t.Errorf("admin %d must be marked as renamed by the restore, got from=%v at=%v", id, from, row["restore_renamed_at"])
			}
		default:
			if marked {
				t.Errorf("admin %d kept its username and must not be marked, got %v", id, from)
			}
		}
	}
}
