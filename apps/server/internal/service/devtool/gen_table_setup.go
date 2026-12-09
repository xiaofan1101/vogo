package devtool

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/i18n"
)

// genTenantSchema 是租户业务表所在的 schema，生成的模块只接这里的表（租户之间按 tenant_id + RLS 隔离）。
const genTenantSchema = "shared"

// genInitSQLPath 返回初始化 SQL 的路径：生成的表必须写在这里，随版本发布、新环境按它建库。测试换成临时文件。
var genInitSQLPath = func() string {
	return filepath.Join(generatorServerRoot(), "manifest", "sql", "shared.sql")
}

// validateGenTableSetup 在预览和执行生成前检查表是不是按数据库规范的标准建表模板建的租户业务表：生成器写不了建表语句、
// RLS 和索引，只能按初始化 SQL 和数据库目录核对，缺的项一起列出并拒绝生成。生成的模块把表登记进租户业务表白名单
// （备份、恢复、导出、清理按它逐表处理），白名单又要与初始化 SQL 里启用 RLS 的表一致（repocheck），所以这些条件缺一不可：
//   - 表在 shared schema；
//   - 初始化 SQL（manifest/sql/shared.sql）里有建表语句、ENABLE 和 FORCE ROW LEVEL SECURITY、租户隔离策略；
//   - 数据库里启用并强制了行级安全，有按 current_setting('app.tenant_id', true) 比较 tenant_id 的租户隔离策略
//     （FOR ALL；WITH CHECK 不写时 PostgreSQL 用 USING 检查写入）；
//   - tenant_id 不能为空，有以 tenant_id 开头的索引；
//   - 没有数据库外键（项目禁止外键）。
func validateGenTableSetup(ctx context.Context, schema, table string) error {
	if schema != genTenantSchema {
		return tableSetupError(table, i18n.List{i18n.M("devtool.table_setup.schema", i18n.Params{"schema": schema})})
	}
	problems, err := initSQLTableProblems(table)
	if err != nil {
		return err
	}
	catalog, err := catalogTableProblems(ctx, table)
	if err != nil {
		return err
	}
	problems = append(problems, catalog...)
	if len(problems) > 0 {
		return tableSetupError(table, problems)
	}
	return nil
}

func tableSetupError(table string, problems i18n.List) error {
	return newGenParamError("devtool.table_setup_incomplete", i18n.Params{"table": table, "problems": problems})
}

// initSQLTableProblems 检查初始化 SQL 里有没有这张表的建表语句、行级安全和租户隔离策略。
func initSQLTableProblems(table string) (i18n.List, error) {
	raw, err := os.ReadFile(genInitSQLPath())
	if err != nil {
		return nil, err
	}
	sql := string(raw)
	name := regexp.QuoteMeta("shared." + table)
	var problems i18n.List
	for _, check := range []struct {
		pattern string
		key     string
	}{
		{`(?m)^CREATE TABLE ` + name + ` \(`, "devtool.table_setup.sql_create"},
		{`(?m)^ALTER TABLE ` + name + ` ENABLE ROW LEVEL SECURITY;`, "devtool.table_setup.sql_rls"},
		{`(?m)^ALTER TABLE ` + name + ` FORCE ROW LEVEL SECURITY;`, "devtool.table_setup.sql_force_rls"},
		{`(?m)^CREATE POLICY \S+ ON ` + name + ` `, "devtool.table_setup.sql_policy"},
	} {
		if !regexp.MustCompile(check.pattern).MatchString(sql) {
			problems = append(problems, i18n.M(check.key))
		}
	}
	return problems, nil
}

// catalogTableProblems 按数据库目录检查行级安全、租户隔离策略、tenant_id 和外键。
func catalogTableProblems(ctx context.Context, table string) (i18n.List, error) {
	var problems i18n.List
	security, err := g.DB().GetOne(ctx, `SELECT c.relrowsecurity, c.relforcerowsecurity FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2 AND c.relkind IN ('r', 'p')`, genTenantSchema, table)
	if err != nil {
		return nil, err
	}
	if !security["relrowsecurity"].Bool() {
		problems = append(problems, i18n.M("devtool.table_setup.rls_disabled"))
	}
	if !security["relforcerowsecurity"].Bool() {
		problems = append(problems, i18n.M("devtool.table_setup.rls_not_forced"))
	}

	policies, err := g.DB().GetAll(ctx, `SELECT cmd, permissive, COALESCE(qual, '') AS qual, COALESCE(with_check, '') AS with_check
		FROM pg_catalog.pg_policies WHERE schemaname = $1 AND tablename = $2`, genTenantSchema, table)
	if err != nil {
		return nil, err
	}
	isolated := false
	for _, policy := range policies {
		checks := policy["with_check"].String()
		if policy["cmd"].String() == "ALL" && policy["permissive"].String() == "PERMISSIVE" &&
			isTenantPredicate(policy["qual"].String()) && (checks == "" || isTenantPredicate(checks)) {
			isolated = true
			break
		}
	}
	if !isolated {
		problems = append(problems, i18n.M("devtool.table_setup.policy_missing"))
	}

	nullable, err := g.DB().GetValue(ctx, `SELECT is_nullable FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = $2 AND column_name = 'tenant_id'`, genTenantSchema, table)
	if err != nil {
		return nil, err
	}
	if nullable.String() != "NO" {
		problems = append(problems, i18n.M("devtool.table_setup.tenant_id_nullable"))
	}
	indexed, err := g.DB().GetValue(ctx, `SELECT COUNT(*) FROM pg_catalog.pg_index i
		JOIN pg_catalog.pg_class t ON t.oid = i.indrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = t.relnamespace
		JOIN pg_catalog.pg_attribute a ON a.attrelid = t.oid AND a.attnum = i.indkey[0]
		WHERE n.nspname = $1 AND t.relname = $2 AND a.attname = 'tenant_id'`, genTenantSchema, table)
	if err != nil {
		return nil, err
	}
	if indexed.Int() == 0 {
		problems = append(problems, i18n.M("devtool.table_setup.tenant_index_missing"))
	}

	foreignKeys, err := g.DB().GetArray(ctx, `SELECT con.conname FROM pg_catalog.pg_constraint con
		JOIN pg_catalog.pg_class t ON t.oid = con.conrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = t.relnamespace
		WHERE n.nspname = $1 AND t.relname = $2 AND con.contype = 'f' ORDER BY con.conname`, genTenantSchema, table)
	if err != nil {
		return nil, err
	}
	for _, name := range foreignKeys {
		problems = append(problems, i18n.M("devtool.table_setup.foreign_key", i18n.Params{"name": name.String()}))
	}
	return problems, nil
}

// isTenantPredicate 报告策略表达式是不是按请求事务的 app.tenant_id 比较 tenant_id（PostgreSQL 展开后的写法带类型转换，
// 如 ((tenant_id)::text = current_setting('app.tenant_id'::text, true))）。
func isTenantPredicate(expression string) bool {
	return strings.Contains(expression, "tenant_id") && strings.Contains(expression, "current_setting('app.tenant_id'")
}
