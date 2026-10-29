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
