package cmd

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/utility/runmode"
)

type databaseRoleSecurity struct {
	DatabaseName               string `json:"database_name"`
	Login                      string `json:"login"`
	Encrypted                  bool   `json:"encrypted"`
	Name                       string `json:"name"`
	Superuser                  bool   `json:"superuser"`
	BypassRLS                  bool   `json:"bypass_rls"`
	Inherit                    bool   `json:"inherit"`
	CreateRole                 bool   `json:"create_role"`
	CreateDatabaseAttribute    bool   `json:"create_database_attribute"`
	Replication                bool   `json:"replication"`
	DatabaseCreatePrivilege    bool   `json:"database_create_privilege"`
	CreateManagedSchema        bool   `json:"create_managed_schema"`
	CanAlterOrDropManagedTable bool   `json:"can_alter_or_drop_managed_table"`
	HasAnyRoleMembership       bool   `json:"has_any_role_membership"`
	MemberOfSchemaOwner        bool   `json:"member_of_schema_owner"`
	SchemaOwnerHasMembers      bool   `json:"schema_owner_has_members"`
	VisualTableFunctionExecute bool   `json:"visual_table_function_execute"`
}

func validateCurrentDatabaseRole(ctx context.Context, mode string) error {
	if !runmode.IsProduct(mode) {
		return nil
	}
	// 复核实际使用的连接组，确保密码检查匹配驱动使用的值。
	_ = g.DB()
	if err := validateConfiguredDatabasePasswords(mode); err != nil {
		return err
	}
	warnUnencryptedDatabaseConnections(ctx, mode)

	nodes, err := gdb.GetConfigGroup(gdb.DefaultGroupName)
	if err != nil {
		return gerror.New("无法读取 database.default 节点")
	}
	return validateDatabaseNodes(ctx, mode, nodes)
}

// 不通过默认组做一次负载均衡查询。主库、只读副本分别建立独立连接，逐一核实实际身份。
func validateDatabaseNodes(ctx context.Context, mode string, nodes gdb.ConfigGroup) error {
	if len(nodes) == 0 {
		return gerror.New("database.default 缺少节点")
	}
	for i, node := range nodes {
		role, err := probeDatabaseNode(ctx, node)
		if err != nil {
			return gerror.Newf("读取 Server 数据库角色权限失败，检查 database.default[%d] 地址、凭据和 TLS 设置", i)
		}
		if role.Name != node.User || role.Login != node.User || role.DatabaseName != node.Name || (!sslDisabled(node.Extra) && !role.Encrypted) {
			return gerror.Newf("database.default[%d] 实际数据库、账号或传输加密与配置不符", i)
		}
		if err = validateDatabaseRoleForMode(mode, role); err != nil {
			return gerror.Wrapf(err, "database.default[%d] 角色校验失败", i)
		}
	}
	return nil
}

func probeDatabaseNode(ctx context.Context, node gdb.ConfigNode) (databaseRoleSecurity, error) {
	ctx, cancel := context.WithTimeout(ctx, startupProbeTimeout)
	defer cancel()
	// lib/pq 的握手需要单独设置 connect_timeout，不能只靠查询上下文。
	extra, err := url.ParseQuery(node.Extra)
	if err != nil {
		return databaseRoleSecurity{}, err
	}
	limit := int(startupProbeTimeout / time.Second)
	if n, _ := strconv.Atoi(extra.Get("connect_timeout")); n <= 0 || n > limit {
		extra.Set("connect_timeout", strconv.Itoa(limit))
	}
	node.Link = ""
	node.Extra = extra.Encode()
	db, err := gdb.New(node)
	if err != nil {
		return databaseRoleSecurity{}, err
	}
	defer db.Close(context.Background())
	return readDatabaseRoleSecurity(ctx, db)
}

// validateConfiguredDatabasePasswords 在生产模式拒绝运行账号连接组的空密码和仓库默认密码；调用前先用 g.DB 触发配置解析。
// 开发环境可视化建表所用的 ddl 连接组禁止用于生产。
func validateConfiguredDatabasePasswords(mode string) error {
	if !runmode.IsProduct(mode) {
		return nil
	}
	if _, err := gdb.GetConfigGroup("ddl"); err == nil {
		return gerror.New("生产模式禁止配置开发专用的 database.ddl")
	}
	nodes, err := gdb.GetConfigGroup(gdb.DefaultGroupName)
	if err != nil {
		return gerror.Wrap(err, "读取生产数据库配置 database.default.pass 失败")
	}
	if len(nodes) == 0 {
		return gerror.New("生产模式必须配置 database.default.pass")
	}
	for _, node := range nodes {
		// GoFrame 在 SetConfig/加载配置时已把 link 解析回 ConfigNode.Pass，
		// 因此这里只检查解析结果，不解析或打印包含凭据的原始 link。
		if err = validateServicePasswordForMode(mode, "database.default.pass", node.Pass); err != nil {
			return err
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
         session_user AS login,
         current_database() AS database_name,
         COALESCE((SELECT ssl FROM pg_catalog.pg_stat_ssl WHERE pid=pg_backend_pid()),false) AS encrypted,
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
		            WHERE managed_schema.nspname IN ('public', 'shared')
		              AND has_schema_privilege(current_user, managed_schema.oid, 'CREATE')
		       ) AS create_managed_schema,
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_class managed_table
		             JOIN pg_catalog.pg_namespace managed_schema ON managed_schema.oid = managed_table.relnamespace
		             JOIN pg_catalog.pg_roles managed_owner ON managed_owner.oid = managed_table.relowner
		            WHERE managed_table.relkind IN ('r', 'p')
		              AND managed_schema.nspname = 'shared'
		              AND pg_has_role(current_user, managed_owner.rolname, 'MEMBER')
		       ) AS can_alter_or_drop_managed_table,
		       EXISTS (
		           SELECT 1
		             FROM pg_catalog.pg_auth_members role_membership
		            WHERE role_membership.member = r.oid
		       ) AS has_any_role_membership,
		       -- vogo_schema_owner 只在开发环境建（devtool.sql），线上没有这个账号时这两项都是 false。
		       COALESCE((SELECT pg_has_role(current_user, schema_owner.oid, 'MEMBER') FROM pg_catalog.pg_roles schema_owner WHERE schema_owner.rolname = 'vogo_schema_owner'), false) AS member_of_schema_owner,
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
		               to_regprocedure('public.vogo_create_visual_table(text,jsonb,text)'),
		               'EXECUTE'
		           ),
		           false
		       ) AS visual_table_function_execute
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
	if role.VisualTableFunctionExecute {
		return gerror.Newf("生产模式的 Server 数据库角色 %q 不得执行可视化建表函数", role.Name)
	}
	return nil
}
