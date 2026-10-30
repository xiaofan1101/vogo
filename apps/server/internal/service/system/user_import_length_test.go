package system

import (
	"context"
	"strings"
	"testing"
)

// CSV 导入和编辑表单一样，超过数据库字段长度的值在导入时逐行提示，不写库。
func TestUserImportRejectsValuesLongerThanTheColumns(t *testing.T) {
	ctx := context.Background()
	for name, row := range map[string][4]string{
		"username":  {strings.Repeat("a", 65), "", "", ""},
		"real name": {"a", strings.Repeat("名", 65), "", ""},
		"email":     {"a", "", strings.Repeat("a", 117) + "@example.com", ""},
		"phone":     {"a", "", "", strings.Repeat("1", 21)},
	} {
		if err := validateUserImportProfile(ctx, row[0], row[1], row[2], row[3]); err == nil || !strings.Contains(err.Error(), "不能超过") {
			t.Errorf("%s longer than the column must be rejected, got %v", name, err)
		}
	}
	if err := validateUserImportProfile(ctx, "a", "名", "a@example.com", "13800000000"); err != nil {
		t.Fatalf("a valid row must pass: %v", err)
	}
}

// 同级同名的两个部门共用一个名称路径，导出时两个部门的用户都要写出这个路径（导入时会提示路径不唯一），
// 不能有一个部门的用户部门列为空、导入后悄悄变成未分配。
func TestUserExportWritesThePathOfSameNamedSiblings(t *testing.T) {
	lookup := newUserImportLookup()
	lookup.addDepts([]userImportDept{{Id: 1, Name: "总部"}, {Id: 2, Pid: 1, Name: "研发"}, {Id: 3, Pid: 1, Name: "研发"}})
	for _, id := range []int64{2, 3} {
		if got := lookup.pathByID[id]; got != "总部/研发" {
			t.Fatalf("department %d must export its name path, got %q", id, got)
		}
	}
	if _, err := lookup.dept("总部/研发"); err == nil {
		t.Fatal("importing a path shared by two departments must be rejected")
	}
}
