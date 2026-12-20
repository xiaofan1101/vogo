package devtool

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// useTestDDLDB 让可视化建表用测试库的默认连接组：测试环境没有单独的 DDL 登录角色，执行的仍是同一个受控建表函数。
func useTestDDLDB(t *testing.T) {
	t.Helper()
	previous := genDDLDB
	genDDLDB = func() gdb.DB { return g.DB() }
	t.Cleanup(func() { genDDLDB = previous })
}

// copyInitSQL 把仓库里的 shared.sql 抄进临时目录，让生成器读写这份副本，返回副本路径；不改仓库里的文件。
func copyInitSQL(t *testing.T, dir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(generatorServerRoot(), "manifest", "sql", "shared.sql"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "shared.sql")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	previous := genInitSQLPath
	genInitSQLPath = func() string { return path }
	t.Cleanup(func() { genInitSQLPath = previous })
	return path
}

// visualTableInput 是一张按标准列建的可视化表：雪花 ID 主键、tenant_id、业务列和审计列。
func visualTableInput(table string) model.GenCreateTableInput {
	column := func(name, sqlType, comment string, nullable bool, defaultValue string) model.GenCreateTableColumn {
		return model.GenCreateTableColumn{Name: name, SqlType: sqlType, Comment: comment, Nullable: nullable, DefaultValue: defaultValue}
	}
	return model.GenCreateTableInput{TableName: table, TableComment: "可视化示例表", Columns: []model.GenCreateTableColumn{
		{Name: "id", SqlType: "bigint", Comment: "主键", IsPrimary: true},
		column("tenant_id", "varchar(32)", "租户", false, ""),
		column("name", "varchar(64)", "名称", false, "''"),
		column("amount", "numeric(10,2)", "金额", true, "0"),
		column("enabled", "boolean", "启用", false, "true"),
		column("birthday", "date", "", true, ""),
		column("created_by", "bigint", "创建人", true, ""),
		column("updated_by", "bigint", "修改人", true, ""),
		column("deleted_by", "bigint", "删除人", true, ""),
		column("created_at", "timestamptz", "创建时间", false, "now()"),
		column("updated_at", "timestamptz", "修改时间", true, "now()"),
		column("deleted_at", "timestamptz", "删除时间", true, ""),
	}}
}

func dropTestTable(t *testing.T, table string) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DROP TABLE IF EXISTS shared."+table); err != nil {
			t.Errorf("drop %s: %v", table, err)
		}
	})
}

// 可视化建表按标准建表模板建表（tenant_id 默认 'default'、tenant_id 索引、启用并强制 RLS、租户隔离策略），并把建表语句
// 追加进初始化 SQL 的 COMMIT; 之前：建出的表直接通过生成前的表检查；追加的语句在删掉这张表后能单独执行，重建出的表同样
// 通过检查；初始化 SQL 里已有的表不能再建。
func TestVisualTablesPassTheGenerationTableCheckPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	useTestDDLDB(t)
	path := copyInitSQL(t, t.TempDir())
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	table := fmt.Sprintf("genvisual_%d", snowflake.GenID())
	dropTestTable(t, table)

	in := visualTableInput(table)
	in.Columns = append(in.Columns,
		model.GenCreateTableColumn{Name: "files", SqlType: "jsonb", IsMultiValue: true, Nullable: true},
		model.GenCreateTableColumn{Name: "payload", SqlType: "jsonb", Nullable: true})
	if _, err := Gen().CreateTable(ctx, in); err != nil {
		t.Fatalf("create visual table: %v", err)
	}
	if err := validateGenTableSetup(ctx, "shared", table); err != nil {
		t.Fatalf("a visual table must pass the generation table check: %v", err)
	}

	cfg := primaryKeyTestConfig()
	cfg.TableName = table
	if _, err := buildGenerationData(ctx, cfg, genTableColumns); err != nil {
		t.Fatalf("a visual table must generate from its actual PostgreSQL columns: %v", err)
	}
	checkGIN := func() {
		t.Helper()
		for _, tc := range []struct {
			column, mode, target string
			indexed              bool
		}{
			{"files", "UploadImages", "", true},
			{"files", "ReferenceMultiple", "admin_user", true},
			{"payload", "UploadFiles", "", false},
			{"payload", "ReferenceMultiple", "admin_user", false},
		} {
			cfg.MasterColumns = gjson.New([]map[string]any{{"name": tc.column, "formMode": tc.mode, "isEdit": true, "refTable": tc.target}})
			data, err := buildGenerationData(ctx, cfg, genTableColumns)
			if tc.indexed {
				if err != nil || len(data.References) != 1 || !data.References[0].Col.IsArray() {
					t.Fatalf("%s %s: expected array reference, got %v, %v", tc.column, tc.mode, data.References, err)
				}
			} else if m, ok := inputerror.Message(err); !ok || m.Key != "devtool.array_reference_gin_required" || m.Params["name"] != tc.column {
				t.Fatalf("%s %s without a full GIN index should be rejected: %v", tc.column, tc.mode, err)
			}
		}
	}
	checkGIN()
	if _, err := g.DB().Exec(ctx, "CREATE INDEX ON shared."+table+" USING gin (tenant_id,payload) WHERE deleted_at IS NULL"); err != nil {
		t.Fatal(err)
	}
	checkGIN() // 部分索引覆盖不到回收站中的引用。
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	head := bytes.TrimSuffix(bytes.TrimRight(original, "\n"), []byte("COMMIT;"))
	if !bytes.HasPrefix(updated, bytes.TrimRight(head, "\n")) || !bytes.HasSuffix(updated, []byte("\n\nCOMMIT;\n")) {
		t.Fatal("the statements must be inserted before the final COMMIT; without touching the rest of the file")
	}
	block := strings.TrimSuffix(string(updated[len(bytes.TrimRight(head, "\n")):]), "COMMIT;\n")
	for _, want := range []string{
		"CREATE TABLE shared." + table + " (\n    id bigint NOT NULL,\n    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,",
		"    amount numeric(10,2) DEFAULT 0,",
		"    CONSTRAINT " + table + "_pkey PRIMARY KEY (tenant_id, id)\n) PARTITION BY LIST (tenant_id);",
		"COMMENT ON TABLE shared." + table + " IS '可视化示例表';",
		"COMMENT ON COLUMN shared." + table + ".name IS '名称';",
		"ALTER TABLE shared." + table + " ENABLE ROW LEVEL SECURITY;",
		"CREATE POLICY tenant_isolation_" + table + " ON shared." + table + " USING (",
		"ALTER TABLE shared." + table + " FORCE ROW LEVEL SECURITY;",
		"SELECT public.vogo_create_tenant_partitions('default');",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("the init SQL statements lack %q:\n%s", want, block)
		}
	}
	if strings.Contains(block, "CREATE INDEX idx_"+table+"_tenant") {
		t.Errorf("the (tenant_id, id) primary key already serves as the tenant index; no separate tenant index:\n%s", block)
	}

	if _, err := g.DB().Exec(ctx, "DROP TABLE shared."+table); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, block); err != nil {
		t.Fatalf("the appended statements must run on their own: %v\n%s", err, block)
	}
	if err := validateGenTableSetup(ctx, "shared", table); err != nil {
		t.Fatalf("the table rebuilt from the init SQL must pass the generation table check: %v", err)
	}

	checkGIN()
	_, err = Gen().CreateTable(ctx, visualTableInput(table))
	if message, ok := inputerror.Message(err); !ok || message.Key != "devtool.table_in_init_sql" {
		t.Fatalf("a table already in the init SQL must be rejected, got %v", err)
	}
	if again, _ := os.ReadFile(path); !bytes.Equal(again, updated) {
		t.Fatal("a rejected table must not change the init SQL")
	}
}

// 建表语句写不进初始化 SQL（这里是目录不可写）时整个建表回滚：报错带仓库内的相对路径，库里没有这张表，文件原样不变。
func TestVisualTableCreationRollsBackWhenTheInitSQLCannotBeWrittenPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	useTestDDLDB(t)
	dir := t.TempDir()
	path := copyInitSQL(t, dir)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	table := fmt.Sprintf("genvisual_%d", snowflake.GenID())
	dropTestTable(t, table)

	_, err = Gen().CreateTable(ctx, visualTableInput(table))
	message, ok := inputerror.Message(err)
	if !ok || message.Key != "devtool.init_sql_write_failed" || message.Params["path"] != genInitSQLDisplayPath {
		t.Fatalf("an unwritable init SQL must fail with devtool.init_sql_write_failed, got %v", err)
	}
	exists, err := g.DB().GetValue(ctx, "SELECT to_regclass($1) IS NOT NULL", "shared."+table)
	if err != nil {
		t.Fatal(err)
	}
	if exists.Bool() {
		t.Fatal("the table must not stay in the database when its statements were not written")
	}
	if again, _ := os.ReadFile(path); !bytes.Equal(again, original) {
		t.Fatal("a failed write must leave the init SQL unchanged")
	}
}

func TestQuotedTableInInitializationSQL(t *testing.T) {
	path := copyInitSQL(t, t.TempDir())
	const sql = `CREATE TABLE shared."order" (
    id bigint
);
ALTER TABLE shared."order" ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared."order" FORCE ROW LEVEL SECURITY;
CREATE POLICY order_policy ON shared."order" USING (true);
`
	if err := os.WriteFile(path, []byte(sql), 0600); err != nil {
		t.Fatal(err)
	}
	if !tableInInitSQL([]byte(sql), "order") || tableInInitSQL([]byte(sql), "ord") {
		t.Fatal("quoted table name not matched exactly")
	}
	if problems, err := initSQLTableProblems("order"); err != nil || len(problems) != 0 {
		t.Fatal(problems, err)
	}
}
