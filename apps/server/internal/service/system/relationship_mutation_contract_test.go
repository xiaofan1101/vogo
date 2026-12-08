package system

import (
	"os"
	"strings"
	"testing"
)

func TestRoleAndUserRelationshipMutationsDoNotDiscardDatabaseErrors(t *testing.T) {
	for _, fileName := range []string{"role/role.go", "user/user.go"} {
		source, err := os.ReadFile(fileName)
		if err != nil {
			t.Fatalf("read %s: %v", fileName, err)
		}
		if strings.Contains(string(source), "_, _ = dao.") {
			t.Errorf("%s must propagate relationship mutation errors so the request transaction can roll back", fileName)
		}
	}
}
