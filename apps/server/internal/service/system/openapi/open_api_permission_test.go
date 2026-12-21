package openapi

import (
	"testing"
)

func TestOpenAPIPermissionsAreExplicitAndSeparateFromAdminPermissions(t *testing.T) {
	for _, values := range [][]string{{"*"}, {"system:user:list"}, {"/api/v1/admin/user/list"}, {"openapi:unknown:read"}} {
		if ValidateOpenAPIPermissions(values) == nil {
			t.Fatalf("accepted undeclared API permission %v", values)
		}
	}
	if err := ValidateOpenAPIPermissions([]string{OpenAPIConfigRead, OpenAPIJobTrigger}); err != nil {
		t.Fatal(err)
	}
}
