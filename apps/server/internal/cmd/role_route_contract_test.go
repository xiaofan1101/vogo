package cmd

import (
	"os"
	"strings"
	"testing"
)

// 角色资料与权限只通过权限工作区原子保存，不再保留并行的旧保存与读取入口。
func TestRolePermissionsHaveOneSavePath(t *testing.T) {
	raw, err := os.ReadFile("cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	for _, removed := range []string{"admin.Role.Edit)", "admin.Role.GetMenuIds)", "admin.Role.FieldPermissionCatalog)"} {
		if strings.Contains(source, removed) {
			t.Fatalf("%s must not be bound", removed)
		}
	}
	for _, kept := range []string{"admin.Role.Workspace)", "admin.Role.SavePermissions)"} {
		if !strings.Contains(source, kept) {
			t.Fatalf("%s must stay bound", kept)
		}
	}
}
