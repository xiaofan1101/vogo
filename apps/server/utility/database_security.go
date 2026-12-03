package utility

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/runmode"
)

type databaseRoleSecurity struct {
	Name                        string `json:"name"`
	Superuser                   bool   `json:"superuser"`
	BypassRLS                   bool   `json:"bypass_rls"`
	Inherit                     bool   `json:"inherit"`
	CreateRole                  bool   `json:"create_role"`
	CreateDatabaseAttribute     bool   `json:"create_database_attribute"`
	Replication                 bool   `json:"replication"`
	DatabaseCreatePrivilege     bool   `json:"database_create_privilege"`
	CreateManagedSchema         bool   `json:"create_managed_schema"`
	ExistingBusinessTableDML    bool   `json:"existing_business_table_dml"`
	CanAlterOrDropManagedTable  bool   `json:"can_alter_or_drop_managed_table"`
	HasAnyRoleMembership        bool   `json:"has_any_role_membership"`
	MemberOfSchemaOwner         bool   `json:"member_of_schema_owner"`
	SchemaOwnerHasMembers       bool   `json:"schema_owner_has_members"`
	VisualTableFunctionExecute  bool   `json:"visual_table_function_execute"`
	VisualTableFunctionHardened bool   `json:"visual_table_function_hardened"`
	TenantProvisionExecute      bool   `json:"tenant_provision_execute"`
	TenantProvisionHardened     bool   `json:"tenant_provision_hardened"`
}

func validateCurrentDatabaseRole(ctx context.Context, mode string) error {
	if !runmode.IsProduct(mode) {
		return nil
	}
	// g.DB 首次取实例时才会让 GoFrame 把文件/link 配置解析为 gdb.ConfigNode。
	// 必须先触发两个连接组解析，随后才能可靠检查解析后的 Pass。
	defaultDB := g.DB()
	ddlDB := g.DB("ddl")
	if err := validateConfiguredDatabasePasswords(mode); err != nil {
		return err
	}
	warnUnencryptedDatabaseConnections(ctx, mode)

	role, err := readDatabaseRoleSecurity(ctx, defaultDB)
	if err != nil {
		return gerror.Wrap(err, "读取 Server 数据库角色权限失败")
	}
	if err = validateDatabaseRoleForMode(mode, role); err != nil {
		return err
	}

	ddlRole, err := readDatabaseRoleSecurity(ctx, ddlDB)
	if err != nil {
		return gerror.Wrap(err, "读取 Server DDL 数据库角色权限失败")
	}
	return validateDDLDatabaseRoleForMode(mode, ddlRole)
}

func validateConfiguredDatabasePasswords(mode string) error {
	if !runmode.IsProduct(mode) {
		return nil
	}
	for _, group := range []string{gdb.DefaultGroupName, "ddl"} {
		nodes, err := gdb.GetConfigGroup(group)
		if err != nil {
			return gerror.Wrapf(err, "读取生产数据库配置 database.%s.pass 失败", group)
		}
		if len(nodes) == 0 {
			return gerror.Newf("生产模式必须配置 database.%s.pass", group)
		}
		for _, node := range nodes {
			// GoFrame 在 SetConfig/加载配置时已把 link 解析回 ConfigNode.Pass，
			// 因此这里只检查解析结果，不解析或打印包含凭据的原始 link。
			if err = validateServicePasswordForMode(mode, "database."+group+".pass", node.Pass); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateServicePasswordForMode(mode, configKey, password string) error {
	if !runmode.IsProduct(mode) {
		return nil
	}
	normalized := strings.TrimSpace(password)
	if normalized == "" || normalized == "123456" {
		return gerror.Newf("生产模式配置 %s 不能为空或使用仓库默认密码", configKey)
	}
	return nil
}

func readDatabaseRoleSecurity(ctx context.Context, db gdb.DB) (databaseRoleSecurity, error) {
	var role databaseRoleSecurity
	err := db.Ctx(ctx).Raw(`
		SELECT current_user AS name,
		       r.rolsuper AS superuser,
		       r.rolbypassrls AS bypass_rls,
		       r.rolinherit AS inherit,
		       r.rolcreaterole AS create_role,
		       r.rolcreatedb AS create_database_attribute,
		       r.rolreplication AS replication,
		       has_database_privilege(current_user, current_database(), 'CREATE') AS database_create_privilege,
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_namespace managed_schema
		            WHERE (managed_schema.nspname IN ('public', 'shared')
		                   OR managed_schema.nspname LIKE 'tenant\_%' ESCAPE '\')
		              AND has_schema_privilege(current_user, managed_schema.oid, 'CREATE')
		       ) AS create_managed_schema,
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_class business_table
		             JOIN pg_catalog.pg_namespace business_schema ON business_schema.oid = business_table.relnamespace
		            WHERE business_table.relkind IN ('r', 'p')
		              AND (business_schema.nspname = 'shared'
		                   OR business_schema.nspname LIKE 'tenant\_%' ESCAPE '\')
		              AND (
		                  has_table_privilege(current_user, business_table.oid, 'SELECT')
		                  OR has_table_privilege(current_user, business_table.oid, 'INSERT')
		                  OR has_table_privilege(current_user, business_table.oid, 'UPDATE')
		                  OR has_table_privilege(current_user, business_table.oid, 'DELETE')
		              )
		       ) AS existing_business_table_dml,
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_class managed_table
		             JOIN pg_catalog.pg_namespace managed_schema ON managed_schema.oid = managed_table.relnamespace
		             JOIN pg_catalog.pg_roles managed_owner ON managed_owner.oid = managed_table.relowner
		            WHERE managed_table.relkind IN ('r', 'p')
		              AND (managed_schema.nspname = 'shared'
		                   OR managed_schema.nspname LIKE 'tenant\_%' ESCAPE '\')
		              AND pg_has_role(current_user, managed_owner.rolname, 'MEMBER')
		       ) AS can_alter_or_drop_managed_table,
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_auth_members role_membership
		            WHERE role_membership.member = r.oid
		       ) AS has_any_role_membership,
		       pg_has_role(current_user, 'vogo_schema_owner', 'MEMBER') AS member_of_schema_owner,
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_auth_members owner_membership
		            WHERE owner_membership.roleid = (
		                SELECT oid FROM pg_catalog.pg_roles WHERE rolname = 'vogo_schema_owner'
		            )
		       ) AS schema_owner_has_members,
		       COALESCE(
		           has_function_privilege(
		               current_user,
		               to_regprocedure('public.vogo_create_visual_table(text,text,jsonb,text)'),
		               'EXECUTE'
		           ),
		           false
		       ) AS visual_table_function_execute,
		       COALESCE((
		           SELECT visual_function.prosecdef
		                  AND visual_owner.rolname = 'vogo_schema_owner'
		                  AND NOT visual_owner.rolcanlogin
		                  AND NOT visual_owner.rolsuper
		                  AND NOT visual_owner.rolbypassrls
		                  AND NOT visual_owner.rolinherit
		                  AND NOT visual_owner.rolcreaterole
		                  AND NOT visual_owner.rolcreatedb
		                  AND NOT visual_owner.rolreplication
		                  AND NOT EXISTS (
		                      SELECT 1
		                        FROM pg_catalog.pg_auth_members owner_membership
		                       WHERE owner_membership.roleid = visual_owner.oid
		                  )
		                  AND visual_function.proconfig @> ARRAY['search_path=pg_catalog, pg_temp']::text[]
		                  AND NOT has_function_privilege(
		                      'vogo_app',
		                      visual_function.oid,
		                      'EXECUTE'
		                  )
		                  AND NOT EXISTS (
		                      SELECT 1
		                        FROM aclexplode(COALESCE(
		                            visual_function.proacl,
		                            acldefault('f', visual_function.proowner)
		                        )) function_acl
		                       WHERE function_acl.privilege_type = 'EXECUTE'
		                         AND function_acl.grantee NOT IN (
		                             visual_function.proowner,
		                             (SELECT oid FROM pg_catalog.pg_roles WHERE rolname = 'vogo_ddl')
		                         )
		                  )
		             FROM pg_catalog.pg_proc visual_function
		             JOIN pg_catalog.pg_roles visual_owner ON visual_owner.oid = visual_function.proowner
		            WHERE visual_function.oid = to_regprocedure(
		                'public.vogo_create_visual_table(text,text,jsonb,text)'
		            )
		       ), false) AS visual_table_function_hardened,
		       COALESCE(
		           has_function_privilege(
		               current_user,
		               to_regprocedure('public.vogo_provision_tenant_schema(text)'),
		               'EXECUTE'
		           ),
		           false
		       ) AS tenant_provision_execute,
		       COALESCE((
		           SELECT provision_function.prosecdef
		                  AND provision_owner.rolname = 'vogo_schema_owner'
		                  AND NOT provision_owner.rolcanlogin
		                  AND NOT provision_owner.rolsuper
		                  AND NOT provision_owner.rolbypassrls
		                  AND NOT provision_owner.rolinherit
		                  AND NOT provision_owner.rolcreaterole
		                  AND NOT provision_owner.rolcreatedb
		                  AND NOT provision_owner.rolreplication
		                  AND NOT EXISTS (
		                      SELECT 1
		                        FROM pg_catalog.pg_auth_members owner_membership
		                       WHERE owner_membership.roleid = provision_owner.oid
		                  )
		                  AND provision_function.proconfig @> ARRAY['search_path=pg_catalog, pg_temp']::text[]
		                  AND has_function_privilege(
		                      'vogo_app',
		                      provision_function.oid,
		                      'EXECUTE'
		                  )
		                  AND NOT has_function_privilege(
		                      'vogo_ddl',
		                      provision_function.oid,
		                      'EXECUTE'
		                  )
		                  AND NOT EXISTS (
		                      SELECT 1
		                        FROM aclexplode(COALESCE(
		                            provision_function.proacl,
		                            acldefault('f', provision_function.proowner)
		                        )) function_acl
		                       WHERE function_acl.privilege_type = 'EXECUTE'
		                         AND function_acl.grantee NOT IN (
		                             provision_function.proowner,
		                             (SELECT oid FROM pg_catalog.pg_roles WHERE rolname = 'vogo_app')
		                         )
		                  )
		             FROM pg_catalog.pg_proc provision_function
		             JOIN pg_catalog.pg_roles provision_owner ON provision_owner.oid = provision_function.proowner
		            WHERE provision_function.oid = to_regprocedure(
		                'public.vogo_provision_tenant_schema(text)'
		            )
		       ), false) AS tenant_provision_hardened
		  FROM pg_catalog.pg_roles r
		 WHERE r.rolname = current_user
	`).Scan(&role)
	return role, err
}

func validateDatabaseRoleForMode(mode string, role databaseRoleSecurity) error {
	if !runmode.IsProduct(mode) {
		return nil
	}
	if strings.TrimSpace(role.Name) == "" {
		return gerror.New("无法识别 Server 数据库角色")
	}
	if role.Superuser || role.BypassRLS || role.Inherit || role.CreateRole || role.CreateDatabaseAttribute || role.Replication {
		return gerror.Newf("生产模式的 Server 数据库角色 %q 必须是 NOSUPERUSER NOBYPASSRLS NOINHERIT NOCREATEROLE NOCREATEDB NOREPLICATION", role.Name)
	}
	if role.DatabaseCreatePrivilege || role.CreateManagedSchema {
		return gerror.Newf("生产模式的 Server 数据库角色 %q 不得拥有数据库或托管 schema 的 CREATE 权限", role.Name)
	}
	if role.HasAnyRoleMembership || role.MemberOfSchemaOwner || role.SchemaOwnerHasMembers {
		return gerror.Newf("生产模式的 Server 数据库角色 %q 不得属于任何可 SET ROLE 的数据库角色", role.Name)
	}
	if role.CanAlterOrDropManagedTable {
		return gerror.Newf("生产模式的 Server 数据库角色 %q 不得拥有托管业务表的 owner/ALTER/DROP 能力", role.Name)
	}
	if !role.TenantProvisionExecute || !role.TenantProvisionHardened || role.VisualTableFunctionExecute {
		return gerror.Newf("生产模式的 Server 数据库角色 %q 必须且只能执行加固的 isolated schema provision 函数", role.Name)
	}
	return nil
}

func validateDDLDatabaseRoleForMode(mode string, role databaseRoleSecurity) error {
	if !runmode.IsProduct(mode) {
		return nil
	}
	if strings.TrimSpace(role.Name) == "" {
		return gerror.New("无法识别 Server DDL 数据库角色")
	}
	if role.Superuser || role.BypassRLS || role.Inherit || role.CreateRole || role.CreateDatabaseAttribute || role.Replication {
		return gerror.Newf("生产模式的 Server DDL 数据库角色 %q 必须是 NOSUPERUSER NOBYPASSRLS NOINHERIT NOCREATEROLE NOCREATEDB NOREPLICATION", role.Name)
	}
	if role.DatabaseCreatePrivilege || role.CreateManagedSchema {
		return gerror.Newf("生产模式的 Server DDL 数据库角色 %q 不得拥有数据库或托管 schema CREATE 权限", role.Name)
	}
	if role.ExistingBusinessTableDML {
		return gerror.Newf("生产模式的 Server DDL 数据库角色 %q 不得拥有既有业务表 DML 权限", role.Name)
	}
	if role.CanAlterOrDropManagedTable {
		return gerror.Newf("生产模式的 Server DDL 数据库角色 %q 不得拥有托管业务表的 owner/ALTER/DROP 能力", role.Name)
	}
	if role.HasAnyRoleMembership || role.MemberOfSchemaOwner || role.SchemaOwnerHasMembers {
		return gerror.Newf("生产模式的 Server DDL 数据库角色 %q 不得属于任何可 SET ROLE 的数据库角色", role.Name)
	}
	if !role.VisualTableFunctionExecute || !role.VisualTableFunctionHardened {
		return gerror.Newf("生产模式的 Server DDL 数据库角色 %q 必须且只能通过加固的可视化建表函数执行 DDL", role.Name)
	}
	if role.TenantProvisionExecute || !role.TenantProvisionHardened {
		return gerror.Newf("生产模式的 Server DDL 数据库角色 %q 不得执行 isolated schema provision 函数", role.Name)
	}
	return nil
}
