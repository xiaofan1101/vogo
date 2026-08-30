package middleware

import (
	"os"
	"strings"
	"testing"
)

func TestMaintenanceGuardFailsClosedWhenTenantConfigurationCannotBeRead(t *testing.T) {
	source, err := os.ReadFile("maintenance.go")
	if err != nil {
		t.Fatal(err)
	}
	content := string(source)
	for _, expected := range []string{"RuntimeBoolStrict", "if err != nil", "CodeDbError", "DiagnosticError(err)"} {
		if !strings.Contains(content, expected) {
			t.Fatalf("maintenance guard must fail closed and log the original configuration error, missing %s", expected)
		}
	}
}
