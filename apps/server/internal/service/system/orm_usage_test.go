package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemCrudServicesUseGoFrameOrm(t *testing.T) {
	files := []string{
		"access/access_code.go",
		"dept.go",
		"login_log.go",
		"menu.go",
		"oper_log.go",
		"oper_log_tenant_activity.go",
		"role.go",
		"role_assignment.go",
		"super_admin_protection.go",
		"user.go",
	}
	for _, file := range files {
		file := file
		t.Run(file, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join(".", file))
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
