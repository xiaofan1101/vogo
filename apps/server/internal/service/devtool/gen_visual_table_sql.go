package devtool

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
)

// 可视化建表在数据库里建好表后，把这张表的建表语句追加进初始化 SQL（manifest/sql/shared.sql）：项目的数据库结构以
// 初始化 SQL 为准，新环境按它建库，生成前的表检查（validateGenTableSetup）和租户表白名单的一致性检查也按它。语句从
// 数据库目录读出（列、注释、约束、索引、行级安全和租户隔离策略），写法与 shared.sql 现有的表一致。建表和写文件放在
// 同一个 DDL 事务里：写不进文件就回滚建表；文件写好后提交失败，就把文件还原，不留半截内容。

// genDDLDB 返回执行可视化建表的数据库连接组（只能执行受控建表函数的 vogo_ddl）。测试换成测试库的默认连接组。
var genDDLDB = func() gdb.DB { return g.DB("ddl") }

// genInitSQLMu 串行化对初始化 SQL 的读改写，两个建表请求不会互相覆盖对方追加的语句。
var genInitSQLMu sync.Mutex

// genInitSQLDisplayPath 是报错里给出的初始化 SQL 路径：只带仓库内的相对路径。
var genInitSQLDisplayPath = filepath.Join("apps", "server", "manifest", "sql", "shared.sql")

// tableInInitSQL 报告初始化 SQL 里是否已有这张表的建表语句。
func tableInInitSQL(sql []byte, table string) bool {
	return regexp.MustCompile(`(?m)^CREATE TABLE shared\.` + regexp.QuoteMeta(quoteGenIdentifier(table)) + ` \(`).Match(sql)
}

// quoteGenIdentifier 按 PostgreSQL 的规则写出标识符：全是小写字母、数字、下划线时原样，否则加双引号。
func quoteGenIdentifier(name string) string {
	if regexp.MustCompile(`^[a-z_][a-z0-9_]*$`).MatchString(name) {
		return name
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// createVisualTableWithInitSQL 在 DDL 事务里执行受控建表函数，读出新表的建表语句追加进初始化 SQL，写不进就回滚建表。
// 初始化 SQL 里已有同名表时拒绝，不重复写。
func createVisualTableWithInitSQL(ctx context.Context, tableName, columnsJSON, comment string) error {
	genInitSQLMu.Lock()
	defer genInitSQLMu.Unlock()
	path := genInitSQLPath()
	original, err := os.ReadFile(path)
	if err != nil {
		g.Log().Errorf(ctx, "可视化建表读取初始化 SQL 失败 table=%s error=%s", tableName, safelog.DiagnosticError(err))
		return newGenParamError("devtool.init_sql_unavailable", i18n.Params{"path": genInitSQLDisplayPath})
	}
	if tableInInitSQL(original, tableName) {
		return newGenParamError("devtool.table_in_init_sql", i18n.Params{"table": tableName, "path": genInitSQLDisplayPath})
	}
	written := false
	err = genDDLDB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO pg_catalog, pg_temp"); err != nil {
			return gerror.Wrap(err, "收紧可视化建表 search_path 失败")
		}
		if _, err := tx.ExecContext(ctx, "SELECT public.vogo_create_visual_table($1, $2::jsonb, $3)", tableName, columnsJSON, comment); err != nil {
			return gerror.Wrap(err, "执行受控可视化建表失败")
		}
		block, err := visualTableInitSQL(ctx, tx, tableName)
		if err != nil {
			return gerror.Wrap(err, "读取可视化建表的表结构失败")
		}
		updated, err := insertBeforeFinalCommit(original, block)
		if err != nil {
			g.Log().Errorf(ctx, "初始化 SQL 结尾不是 COMMIT，不能追加可视化建表 table=%s", tableName)
			return newGenParamError("devtool.init_sql_write_failed", i18n.Params{"table": tableName, "path": genInitSQLDisplayPath})
		}
		if err := writeFileAtomically(path, updated); err != nil {
			g.Log().Errorf(ctx, "可视化建表写入初始化 SQL 失败 table=%s error=%s", tableName, safelog.DiagnosticError(err))
			return newGenParamError("devtool.init_sql_write_failed", i18n.Params{"table": tableName, "path": genInitSQLDisplayPath})
		}
		written = true
		return nil
	})
	if err != nil && written {
		// 文件已写好但建表没有提交：还原文件，初始化 SQL 里不能有库里不存在的表。
		if restoreErr := writeFileAtomically(path, original); restoreErr != nil {
			g.Log().Errorf(ctx, "可视化建表失败后还原初始化 SQL 失败 table=%s error=%s", tableName, safelog.DiagnosticError(restoreErr))
		}
	}
	return err
}

// visualTableInitSQL 按数据库目录写出一张 shared 表的建表语句：列（类型、标识列、默认值、非空）、约束、表和列的注释、
// 索引（约束自带的除外）、行级安全和策略，写法与 shared.sql 现有的表一致（pg_dump 的类型和表达式写法）。
func visualTableInitSQL(ctx context.Context, tx gdb.TX, table string) (string, error) {
	tx = tx.Ctx(ctx)
	relation, err := tx.GetOne(`SELECT c.oid, pg_catalog.quote_ident(c.relname) AS name, c.relrowsecurity, c.relforcerowsecurity,
		COALESCE(pg_catalog.obj_description(c.oid, 'pg_class'), '') AS comment
		FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'shared' AND c.relname = $1 AND c.relkind = 'p'`, table)
	if err != nil {
		return "", err
	}
	if relation.IsEmpty() {
		return "", gerror.Newf("表 shared.%s 不存在", table)
	}
	oid, qualified := relation["oid"].Int64(), "shared."+relation["name"].String()
	columns, err := tx.GetAll(`SELECT pg_catalog.quote_ident(a.attname) AS name, pg_catalog.format_type(a.atttypid, a.atttypmod) AS type,
		a.attnotnull, a.attidentity, COALESCE(pg_catalog.pg_get_expr(d.adbin, d.adrelid), '') AS default_expr,
		COALESCE(pg_catalog.col_description(a.attrelid, a.attnum), '') AS comment
		FROM pg_catalog.pg_attribute a LEFT JOIN pg_catalog.pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		WHERE a.attrelid = $1 AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`, oid)
	if err != nil {
		return "", err
	}
	constraints, err := tx.GetAll(`SELECT pg_catalog.quote_ident(conname) AS name, pg_catalog.pg_get_constraintdef(oid) AS definition
		FROM pg_catalog.pg_constraint WHERE conrelid = $1 AND contype IN ('p', 'u', 'c', 'x') ORDER BY contype = 'p' DESC, conname`, oid)
	if err != nil {
		return "", err
	}
	indexes, err := tx.GetAll(`SELECT pg_catalog.pg_get_indexdef(i.indexrelid) AS definition FROM pg_catalog.pg_index i
		JOIN pg_catalog.pg_class index_relation ON index_relation.oid = i.indexrelid
		WHERE i.indrelid = $1 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_constraint con WHERE con.conindid = i.indexrelid)
		ORDER BY index_relation.relname`, oid)
	if err != nil {
		return "", err
	}
	policies, err := tx.GetAll(`SELECT pg_catalog.quote_ident(policyname) AS name, permissive, cmd,
		COALESCE(qual, '') AS qual, COALESCE(with_check, '') AS with_check
		FROM pg_catalog.pg_policies WHERE schemaname = 'shared' AND tablename = $1 ORDER BY policyname`, table)
	if err != nil {
		return "", err
	}

	var out strings.Builder
	out.WriteString("-- " + qualified + "（可视化建表写入）\n")
	out.WriteString("CREATE TABLE " + qualified + " (\n")
	lines := make([]string, 0, len(columns)+len(constraints))
	for _, column := range columns {
		line := "    " + column["name"].String() + " " + column["type"].String()
		switch column["attidentity"].String() {
		case "a":
			line += " GENERATED ALWAYS AS IDENTITY"
		case "d":
			line += " GENERATED BY DEFAULT AS IDENTITY"
		}
		if expr := column["default_expr"].String(); expr != "" {
			line += " DEFAULT " + expr
		}
		if column["attnotnull"].Bool() {
			line += " NOT NULL"
		}
		lines = append(lines, line)
	}
	for _, constraint := range constraints {
		lines = append(lines, "    CONSTRAINT "+constraint["name"].String()+" "+constraint["definition"].String())
	}
	out.WriteString(strings.Join(lines, ",\n") + "\n) PARTITION BY LIST (tenant_id);\n")
	if comment := relation["comment"].String(); comment != "" {
		out.WriteString("COMMENT ON TABLE " + qualified + " IS " + quotePgLiteral(comment) + ";\n")
	}
	for _, column := range columns {
		if comment := column["comment"].String(); comment != "" {
			out.WriteString("COMMENT ON COLUMN " + qualified + "." + column["name"].String() + " IS " + quotePgLiteral(comment) + ";\n")
		}
	}
	for _, index := range indexes {
		// 分区父表上的索引读出来是 CREATE INDEX ... ON ONLY shared.x：ONLY 表示只建在父表上、不给已有分区建。
		// 初始化时父表还没有分区，写成普通的 ON，之后挂上的分区自动建同样的索引。
		out.WriteString(strings.Replace(index["definition"].String(), " ON ONLY ", " ON ", 1) + ";\n")
	}
	if relation["relrowsecurity"].Bool() {
		out.WriteString("ALTER TABLE " + qualified + " ENABLE ROW LEVEL SECURITY;\n")
	}
	for _, policy := range policies {
		statement := "CREATE POLICY " + policy["name"].String() + " ON " + qualified
		if policy["permissive"].String() != "PERMISSIVE" {
			statement += " AS RESTRICTIVE"
		}
		if cmd := policy["cmd"].String(); cmd != "ALL" {
			statement += " FOR " + cmd
		}
		if qual := policy["qual"].String(); qual != "" {
			statement += " USING (" + qual + ")"
		}
		if check := policy["with_check"].String(); check != "" {
			statement += " WITH CHECK (" + check + ")"
		}
		out.WriteString(statement + ";\n")
	}
	if relation["relforcerowsecurity"].Bool() {
		out.WriteString("ALTER TABLE " + qualified + " FORCE ROW LEVEL SECURITY;\n")
	}
	// 追加的表在 shared.sql 里给平台租户 default 建分区的语句之后，自己再给 default 建一次（已有的分区只同步）。
	out.WriteString("SELECT public.vogo_create_tenant_partitions('default');\n")
	return out.String(), nil
}

// insertBeforeFinalCommit 把语句块插在初始化 SQL 最后的 COMMIT; 前面（shared.sql 整个脚本在一个事务里），前后各空一行。
func insertBeforeFinalCommit(original []byte, block string) ([]byte, error) {
	body := bytes.TrimRight(original, " \t\r\n")
	if !bytes.HasSuffix(body, []byte("COMMIT;")) {
		return nil, gerror.New("初始化 SQL 不以 COMMIT; 结尾")
	}
	head := bytes.TrimRight(body[:len(body)-len("COMMIT;")], " \t\r\n")
	var out bytes.Buffer
	out.Write(head)
	out.WriteString("\n\n" + strings.TrimRight(block, "\n") + "\n\nCOMMIT;\n")
	return out.Bytes(), nil
}

// writeFileAtomically 先写同目录的临时文件再改名替换：中途失败时原文件不变，不会留下半截内容。
func writeFileAtomically(path string, content []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if _, err := temp.Write(content); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(name, path)
}
