package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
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
	}
	for _, role := range []databaseRoleSecurity{
		{Name: "postgres", Superuser: true, CreateDatabaseAttribute: true, CreateManagedSchema: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", BypassRLS: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", Inherit: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", CreateRole: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", CreateDatabaseAttribute: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", Replication: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", DatabaseCreatePrivilege: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", CreateManagedSchema: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", ExistingBusinessTableDML: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", CanAlterOrDropManagedTable: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", HasAnyRoleMembership: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", MemberOfSchemaOwner: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", SchemaOwnerHasMembers: true, VisualTableFunctionExecute: true, VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", VisualTableFunctionHardened: true},
		{Name: "unsafe_ddl", VisualTableFunctionExecute: true},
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
	if err := validateDatabaseRoleForMode("production", databaseRoleSecurity{Name: "vogo_app"}); err != nil {
		t.Fatalf("restricted product role was rejected: %v", err)
	}
	if err := validateDatabaseRoleForMode("develop", databaseRoleSecurity{Name: "postgres", Superuser: true, BypassRLS: true}); err != nil {
		t.Fatalf("development mode should not reject the local database role: %v", err)
	}
}

func TestValidateDatabaseRoleForProductRejectsVisualTableFunction(t *testing.T) {
	role := databaseRoleSecurity{Name: "unsafe_app", VisualTableFunctionExecute: true}
	if err := validateDatabaseRoleForMode("product", role); err == nil {
		t.Fatalf("product startup must reject an app role that can execute visual table DDL: %+v", role)
	}
}

func TestValidateDatabasePasswordForProductRejectsEmptyAndRepositoryDefault(t *testing.T) {
	for _, password := range []string{"", "   ", "123456", " 123456 "} {
		err := validateServicePasswordForMode("product", "database.default.pass", password)
		if err == nil {
			t.Fatalf("product mode accepted unsafe database password %q", password)
		}
		if strings.Contains(err.Error(), password) && strings.TrimSpace(password) != "" {
			t.Fatalf("database password error must not print the actual password: %v", err)
		}
	}
	if err := validateServicePasswordForMode("production", "database.ddl.pass", "a-long-random-password"); err != nil {
		t.Fatalf("secure product database password was rejected: %v", err)
	}
	if err := validateServicePasswordForMode("develop", "database.default.pass", "123456"); err != nil {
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

// linkConfigChildEnv 标记在新进程里运行的子测试，值是要检查的 ddl 连接组密码。
const linkConfigChildEnv = "VOGO_TEST_LINK_CONFIG_DDL_PASSWORD"

// linkOnlyDatabaseConfig 只在配置文件里用 link 写两个连接组；地址是本机 1 号端口，连接会被立即拒绝。%s 是 ddl 连接组的密码。
const linkOnlyDatabaseConfig = `
database:
  default:
    link: "pgsql:vogo_app:secure-app-password@tcp(127.0.0.1:1)/vogo?sslmode=require"
  ddl:
    link: "pgsql:vogo_ddl:%s@tcp(127.0.0.1:1)/vogo?sslmode=require"
`

// 生产启动检查的是配置文件里用 link 写的数据库密码：连接组要先经 g.DB 解析成连接节点才查得到密码。先检查密码的话连接组还没解析，
// 安全的配置也会被当成读不到密码而拒绝启动；不检查的话仓库默认密码能直接上生产。GoFrame 每个进程只在第一次取实例时解析
// 配置文件，所以每种情形在新进程里跑：安全密码通过检查后走到连接数据库读角色权限（这里连接被拒绝），默认密码在检查时被拒绝。
func TestProductStartupChecksPasswordsOfLinkConfiguredDatabases(t *testing.T) {
	if ddlPassword := os.Getenv(linkConfigChildEnv); ddlPassword != "" {
		fmt.Printf("startup check: %v\n", startupCheckWithLinkConfig(t, ddlPassword))
		return
	}
	for _, test := range []struct{ ddlPassword, want string }{
		{"secure-ddl-password", "startup check: 读取 Server 数据库角色权限失败"},
		{"123456", "startup check: 生产模式配置 database.ddl.pass 不能为空或使用仓库默认密码"},
	} {
		child := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1")
		child.Env = append(os.Environ(), linkConfigChildEnv+"="+test.ddlPassword)
		if output, err := child.CombinedOutput(); err != nil || !strings.Contains(string(output), test.want) {
			t.Errorf("ddl password %q: want %q from a fresh process, got err=%v\n%s", test.ddlPassword, test.want, err, output)
		}
	}
}

// startupCheckWithLinkConfig 清空已解析的连接组，换成只有 link 的配置文件，再跑生产启动的数据库检查。
func startupCheckWithLinkConfig(t *testing.T, ddlPassword string) error {
	if err := gdb.SetConfig(gdb.Config{}); err != nil {
		t.Fatal(err)
	}
	adapter, err := gcfg.NewAdapterContent(fmt.Sprintf(linkOnlyDatabaseConfig, ddlPassword))
	if err != nil {
		t.Fatal(err)
	}
	g.Cfg().SetAdapter(adapter)
	return validateCurrentDatabaseRole(context.Background(), "product")
}
