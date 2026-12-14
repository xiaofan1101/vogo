package devtool

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/service/devtool/parser"
)

// primaryKeyTestOptions 是能通过校验的生成选项（不运行 gf gen dao）。
const primaryKeyTestOptions = `{"tree":{"titleColumn":"","styleType":1},"headOps":[],"columnOps":[],"autoOps":[],` +
	`"menu":{"pid":"0","icon":"","name":"","sort":0},"presetStep":{"formGridCols":2}}`

// 生成的代码按雪花 ID 写主键（service 新增时 snowflake.GenID()），前后端把主键当 int64、字符串传；租户表的主键以 tenant_id 开头，
// 按 id 排序取数才只扫本租户的行：表的主键必须是 (tenant_id, id)、id 是 bigint，否则在预览和执行生成都经过的 buildGenerationData
// 里拒绝，报错带表名和实际主键，不产出可渲染的数据，也就不会写文件。
// 防的是 integer 主键的表生成出插入必失败（雪花 ID 超出 integer 范围）、前端类型对不上的代码，以及主键只建在 id 上、
// 列表按 id 倒序分页时扫过别的租户的行。
func TestGenerationRequiresTenantAndBigintIdPrimaryKey(t *testing.T) {
	tenant := []driver.Value{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", false, ""}
	tenantKey := []driver.Value{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"}
	name := []driver.Value{"name", "character varying", int64(64), "varchar(64)", "''::character varying", false, "名称", false, ""}
	bigintID := []driver.Value{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"}
	for _, tc := range []struct {
		name           string
		keyColumns     [][]driver.Value
		wantKey        string
		wantPrimaryKey string
	}{
		{"id only", [][]driver.Value{bigintID, tenant},
			"devtool.primary_key_not_tenant_and_id", "id bigint"},
		{"integer id", [][]driver.Value{{"id", "integer", int64(0), "integer", "nextval('admin_sample_id_seq'::regclass)", false, "ID", true, "PRIMARY KEY"}, tenantKey},
			"devtool.primary_key_not_tenant_and_id", "id integer, tenant_id varchar(32)"},
		{"bigint key not named id", [][]driver.Value{{"id", "bigint", int64(0), "bigint", "", false, "ID", false, ""}, {"sample_id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"}, tenantKey},
			"devtool.primary_key_not_tenant_and_id", "sample_id bigint, tenant_id varchar(32)"},
		{"extra key column", [][]driver.Value{bigintID, tenantKey, {"code", "character varying", int64(32), "varchar(32)", "", false, "编码", true, "PRIMARY KEY"}},
			"devtool.primary_key_not_tenant_and_id", "id bigint, tenant_id varchar(32), code varchar(32)"},
		{"no primary key", [][]driver.Value{{"id", "bigint", int64(0), "bigint", "", false, "ID", false, ""}, tenant},
			"devtool.primary_key_missing", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			columns := append(append([][]driver.Value{}, tc.keyColumns...), name)
			data, err := buildGenerationData(context.Background(), primaryKeyTestConfig(), fakeTableReader(t, columns))
			message, ok := inputerror.Message(err)
			if !ok || message.Key != tc.wantKey {
				t.Fatalf("generation must be rejected with %s, got %v", tc.wantKey, err)
			}
			if message.Params["table"] != "admin_sample" || (tc.wantPrimaryKey != "" && message.Params["primaryKey"] != tc.wantPrimaryKey) {
				t.Errorf("the error must name the table and its actual primary key %q, got %v", tc.wantPrimaryKey, message.Params)
			}
			if data.Table != "" || len(data.AllColumns) != 0 {
				t.Errorf("a rejected table must not produce template data, got %+v", data)
			}
		})
	}

	data, err := buildGenerationData(context.Background(), primaryKeyTestConfig(), fakeTableReader(t, append([][]driver.Value{bigintID, tenantKey, name}, auditColumnRows()...)))
	if err != nil {
		t.Fatalf("a (tenant_id, id) primary key with a bigint id must be generated: %v", err)
	}
	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range artifacts {
		if artifact.spec.Name == "service.go" && !strings.Contains(string(artifact.content), "snowflake.GenID()") {
			t.Errorf("the generated service must insert snowflake ids:\n%s", artifact.content)
		}
	}
}

// auditColumnRows 是生成的模块要求的创建人、修改人、删除人和三个时间列（表结构查询的行，格式同 tableStructureConnector）。
func auditColumnRows() [][]driver.Value {
	rows := [][]driver.Value{}
	for _, name := range []string{"created_by", "updated_by", "deleted_by"} {
		rows = append(rows, []driver.Value{name, "bigint", int64(0), "bigint", "", true, name, false, ""})
	}
	for _, name := range []string{"created_at", "updated_at", "deleted_at"} {
		rows = append(rows, []driver.Value{name, "timestamp with time zone", int64(0), "timestamptz", "", true, name, false, ""})
	}
	return rows
}

// primaryKeyTestConfig 是一份已保存的生成配置：表 admin_sample 的 id、name 两个字段。
func primaryKeyTestConfig() genConfigRow {
	return genConfigRow{
		TableName: "admin_sample", TableComment: "示例管理", ModuleName: "system", SchemaName: "shared",
		GenType: consts.GenTypeCrud, Options: gjson.New(primaryKeyTestOptions),
		MasterColumns: gjson.New(`[{"name":"id","dc":"ID","isList":true,"isPrimary":true},` +
			`{"name":"name","dc":"名称","isEdit":true,"isList":true,"formMode":"Input"}]`),
	}
}

// fakeTableReader 用只回答表结构查询的假连接读表，行的格式同 tableStructureConnector。
func fakeTableReader(t *testing.T, columns [][]driver.Value) genTableReader {
	t.Helper()
	db := sql.OpenDB(tableStructureConnector{columns: columns})
	t.Cleanup(func() { _ = db.Close() })
	return func(_ context.Context, schema, table string) (*parser.TableInfo, error) {
		return parser.ParseTableWithDB(db, schema, table)
	}
}

// 生成的模块按租户条件查询，新增、编辑、删除写创建人、修改人、删除人，删除是软删除、删除的记录进回收站：表缺任何一个标准列
// （这里缺删除人和删除时间）都在预览和执行生成都经过的 buildGenerationData 里拒绝，报错列出缺的列，不生成编译不过或删除后
// 无法恢复的模块。
func TestGenerationRequiresStandardColumns(t *testing.T) {
	columns := [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"name", "character varying", int64(64), "varchar(64)", "''::character varying", false, "名称", false, ""},
	}
	for _, row := range auditColumnRows() {
		if row[0] != "deleted_by" && row[0] != "deleted_at" {
			columns = append(columns, row)
		}
	}
	data, err := buildGenerationData(context.Background(), primaryKeyTestConfig(), fakeTableReader(t, columns))
	message, ok := inputerror.Message(err)
	if !ok || message.Key != "devtool.standard_columns_missing" {
		t.Fatalf("generation must be rejected with devtool.standard_columns_missing, got %v", err)
	}
	if message.Params["table"] != "admin_sample" || message.Params["columns"] != "deleted_by, deleted_at" {
		t.Errorf("the error must name the table and the missing columns, got %v", message.Params)
	}
	if data.Table != "" {
		t.Errorf("a rejected table must not produce template data, got %+v", data)
	}
}
