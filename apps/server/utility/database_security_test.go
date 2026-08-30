package utility

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
)

func TestValidateDatabaseRoleForProductRejectsRLSBypassPrivileges(t *testing.T) {
	for _, testCase := range []struct {
		name string
		role databaseRoleSecurity
	}{
		{name: "superuser", role: databaseRoleSecurity{Name: "postgres", Superuser: true}},
		{name: "bypass rls", role: databaseRoleSecurity{Name: "unsafe_app", BypassRLS: true}},
		{name: "inherit", role: databaseRoleSecurity{Name: "unsafe_app", Inherit: true}},
		{name: "create role", role: databaseRoleSecurity{Name: "unsafe_app", CreateRole: true}},
		{name: "create database attribute", role: databaseRoleSecurity{Name: "unsafe_app", CreateDatabaseAttribute: true}},
		{name: "replication", role: databaseRoleSecurity{Name: "unsafe_app", Replication: true}},
		{name: "database create privilege", role: databaseRoleSecurity{Name: "unsafe_app", DatabaseCreatePrivilege: true}},
		{name: "managed schema create", role: databaseRoleSecurity{Name: "unsafe_app", CreateManagedSchema: true}},
		{name: "role membership", role: databaseRoleSecurity{Name: "unsafe_app", HasAnyRoleMembership: true}},
		{name: "schema owner membership", role: databaseRoleSecurity{Name: "unsafe_app", MemberOfSchemaOwner: true}},
		{name: "schema owner has member", role: databaseRoleSecurity{Name: "unsafe_app", SchemaOwnerHasMembers: true}},
		{name: "managed table owner", role: databaseRoleSecurity{Name: "unsafe_app", CanAlterOrDropManagedTable: true}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if err := validateDatabaseRoleForMode("product", testCase.role); err == nil {
				t.Fatal("product startup must reject a database role that bypasses RLS")
			}
		})
	}
}

func TestValidateDDLDatabaseRoleForProductRejectsDirectObjectCreation(t *testing.T) {
	restricted := databaseRoleSecurity{
		Name:                        "vogo_ddl",
		VisualTableFunctionExecute:  true,
		VisualTableFunctionHardened: true,
		TenantProvisionHardened:     true,
	}
	for _, role := range []databaseRoleSecurity{
		{Name: "postgres", Superuser: true, CreateDatabaseAttribute: true, CreateManagedSchema: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", BypassRLS: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", Inherit: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", CreateRole: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", CreateDatabaseAttribute: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", Replication: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", DatabaseCreatePrivilege: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", CreateManagedSchema: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", ExistingBusinessTableDML: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", CanAlterOrDropManagedTable: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", HasAnyRoleMembership: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", MemberOfSchemaOwner: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", SchemaOwnerHasMembers: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", VisualTableFunctionHardened: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", VisualTableFunctionExecute: true, TenantProvisionHardened: true},
		{Name: "unsafe_ddl", VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", VisualTableFunctionExecute: true, VisualTableFunctionHardened: true, TenantProvisionExecute: true, TenantProvisionHardened: true},
	} {
		if err := validateDDLDatabaseRoleForMode("product", role); err == nil {
			t.Fatalf("product startup must reject unsafe DDL role %+v", role)
		}
	}

	if err := validateDDLDatabaseRoleForMode("production", restricted); err != nil {
		t.Fatalf("restricted DDL role was rejected: %v", err)
	}
}

func TestValidateDatabaseRoleForModeAllowsRestrictedProductRoleAndDevelopment(t *testing.T) {
	if err := validateDatabaseRoleForMode("production", databaseRoleSecurity{
		Name: "vogo_app", TenantProvisionExecute: true, TenantProvisionHardened: true,
	}); err != nil {
		t.Fatalf("restricted product role was rejected: %v", err)
	}
	if err := validateDatabaseRoleForMode("develop", databaseRoleSecurity{Name: "postgres", Superuser: true, BypassRLS: true}); err != nil {
		t.Fatalf("development mode should not reject the local database role: %v", err)
	}
}

func TestValidateDatabaseRoleForProductRequiresOnlyProvisionFunction(t *testing.T) {
	for _, role := range []databaseRoleSecurity{
		{Name: "unsafe_app", TenantProvisionHardened: true},
		{Name: "unsafe_app", TenantProvisionExecute: true},
		{Name: "unsafe_app", TenantProvisionExecute: true, TenantProvisionHardened: true, VisualTableFunctionExecute: true},
	} {
		if err := validateDatabaseRoleForMode("product", role); err == nil {
			t.Fatalf("product startup must reject unsafe app function ACLs: %+v", role)
		}
	}
}

func TestDatabaseRoleSecurityQueryUsesSingleCharacterLikeEscape(t *testing.T) {
	raw, err := os.ReadFile("database_security.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	if strings.Contains(source, `LIKE 'tenant\\_%' ESCAPE '\\'`) {
		t.Fatal("PostgreSQL ESCAPE must be one character, not a doubled backslash in the Go raw string")
	}
	if !strings.Contains(source, `LIKE 'tenant\_%' ESCAPE '\'`) {
		t.Fatal("tenant schema privilege query must escape the LIKE underscore with one backslash")
	}
}

func TestValidateDatabasePasswordForProductRejectsEmptyAndRepositoryDefault(t *testing.T) {
	for _, password := range []string{"", "   ", "123456", " 123456 "} {
		err := validateDatabasePasswordForMode("product", "database.default.pass", password)
		if err == nil {
			t.Fatalf("product mode accepted unsafe database password %q", password)
		}
		if strings.Contains(err.Error(), password) && strings.TrimSpace(password) != "" {
			t.Fatalf("database password error must not print the actual password: %v", err)
		}
	}
	if err := validateDatabasePasswordForMode("production", "database.ddl.pass", "a-long-random-password"); err != nil {
		t.Fatalf("secure product database password was rejected: %v", err)
	}
	if err := validateDatabasePasswordForMode("develop", "database.default.pass", "123456"); err != nil {
		t.Fatalf("development mode must allow the repository-local password: %v", err)
	}
}

func TestValidateConfiguredDatabasePasswordsUsesResolvedGoFrameNodes(t *testing.T) {
	original := gdb.GetAllConfig()
	t.Cleanup(func() {
		if err := gdb.SetConfig(original); err != nil {
			t.Fatalf("restore GoFrame database config failed: %v", err)
		}
	})
	secureConfig := gdb.Config{
		gdb.DefaultGroupName: {{Type: "pgsql", User: "vogo_app", Pass: "secure-app-password"}},
		"ddl":                {{Type: "pgsql", User: "vogo_ddl", Pass: "secure-ddl-password"}},
	}
	if err := gdb.SetConfig(secureConfig); err != nil {
		t.Fatal(err)
	}
	if err := validateConfiguredDatabasePasswords("product"); err != nil {
		t.Fatalf("resolved secure database config was rejected: %v", err)
	}

	secureConfig["ddl"][0].Pass = "123456"
	if err := gdb.SetConfig(secureConfig); err != nil {
		t.Fatal(err)
	}
	if err := validateConfiguredDatabasePasswords("product"); err == nil || !strings.Contains(err.Error(), "database.ddl.pass") {
		t.Fatalf("expected repository-default ddl password rejection, got %v", err)
	}
}

func TestValidateCurrentDatabaseRoleInitializesGoFrameBeforePasswordCheck(t *testing.T) {
	raw, err := os.ReadFile("database_security.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	defaultIndex := strings.Index(source, "defaultDB := g.DB()")
	ddlIndex := strings.Index(source, `ddlDB := g.DB("ddl")`)
	passwordIndex := strings.Index(source, "validateConfiguredDatabasePasswords(mode)")
	if defaultIndex < 0 || ddlIndex < 0 || passwordIndex < 0 || defaultIndex > passwordIndex || ddlIndex > passwordIndex {
		t.Fatal("GoFrame database groups must be initialized before checking their resolved passwords")
	}
}
