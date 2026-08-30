package utility

import "testing"

func TestValidateDatabaseRoleForProductRejectsRLSBypassPrivileges(t *testing.T) {
	for _, testCase := range []struct {
		name string
		role databaseRoleSecurity
	}{
		{name: "superuser", role: databaseRoleSecurity{Name: "postgres", Superuser: true}},
		{name: "bypass rls", role: databaseRoleSecurity{Name: "unsafe_app", BypassRLS: true}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if err := validateDatabaseRoleForMode("product", testCase.role); err == nil {
				t.Fatal("product startup must reject a database role that bypasses RLS")
			}
		})
	}
}

func TestValidateDatabaseRoleForModeAllowsRestrictedProductRoleAndDevelopment(t *testing.T) {
	if err := validateDatabaseRoleForMode("production", databaseRoleSecurity{Name: "vogo_app"}); err != nil {
		t.Fatalf("restricted product role was rejected: %v", err)
	}
	if err := validateDatabaseRoleForMode("develop", databaseRoleSecurity{Name: "postgres", Superuser: true, BypassRLS: true}); err != nil {
		t.Fatalf("development mode should not reject the local database role: %v", err)
	}
}
