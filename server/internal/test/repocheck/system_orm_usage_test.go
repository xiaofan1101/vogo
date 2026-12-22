package repocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemCrudServicesUseGoFrameOrm(t *testing.T) {
	files := []string{
		"access/access_code.go",
		"org/dept.go",
		"auditlog/login_log.go",
		"menu/menu.go",
		"auditlog/oper_log.go",
		"auditlog/oper_log_tenant_activity.go",
		"role/role.go",
		"guard/role_assignment.go",
		"guard/super_admin_protection.go",
		"user/user.go",
		"user/user_account.go",
		"user/user_edit.go",
		"user/user_list.go",
	}
	for _, file := range files {
		file := file
		t.Run(file, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("..", "..", "service", "system", file))
			if err != nil {
				t.Fatal(err)
			}
			source := string(content)
			for _, forbidden := range []string{"g.DB()", ".Raw(", ".Exec(", ".Query(", ".QueryRow("} {
				if strings.Contains(source, forbidden) {
					t.Fatalf("%s still contains %s; use generated dao/do and GoFrame ORM model instead", file, forbidden)
				}
			}
		})
	}
}
