package devtool

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"io"
	"regexp"
	"strings"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

// PostgreSQL 的约束连接可能为同一列返回多行，主键标记不能被联合唯一约束覆盖。
func TestImportColumnsWithOverlappingConstraints(t *testing.T) {
	db := sql.OpenDB(tableStructureConnector{columns: [][]driver.Value{
		{"tenant_id", "character varying", int64(32), "varchar(32)", "", false, "Tenant", false, "UNIQUE"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "", false, "Tenant", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "", false, "Tenant", false, "UNIQUE"},
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"code", "text", int64(0), "text", "", false, "Code", false, "UNIQUE"},
	}})
	defer db.Close()
	table, err := parser.ParseTableWithDB(db, "shared", "admin_sample")
	if err != nil {
		t.Fatal(err)
	}
	cols := table.Columns
	if len(cols) != 3 || !cols[0].IsPrimary || cols[0].Index != "PRI" || cols[1].Name != "id" || cols[2].Index != "UNI" {
		t.Fatalf("unexpected column order or constraints: %+v", cols)
	}
}

func TestListColumnWidthsOnImportAndSync(t *testing.T) {
	columns := []parser.Column{
		{Name: "id", GoType: "int64", IsPrimary: true},
		{Name: "customer_id", GoType: "int64"},
		{Name: "order_no", GoType: "string"},
		{Name: "email", GoType: "string"},
		{Name: "status", GoType: "int"},
	}
	imported := InferColumns("test_order", columns, consts.GenTypeCrud)
	for i, want := range []int{200, 200, 320, 240, 100} {
		if got := imported[i]["width"]; got != want {
			t.Errorf("import %s width = %v, want %d", columns[i].Name, got, want)
		}
	}
	if got := generator.ListColumnWidth(generator.GenColumn{Name: "id", Width: 125}); got != 125 {
		t.Errorf("configured width was overridden during generation: %d", got)
	}
	imported[0]["width"] = 225
	synced := SyncColumns("test_order", imported[:1], columns, consts.GenTypeCrud)
	if synced[0]["width"] != 225 || synced[2]["width"] != 320 {
		t.Errorf("sync: configured id width = %v, new order width = %v", synced[0]["width"], synced[2]["width"])
	}
}

// 整数列从读表结构到生成代码都要保持数字：integer 的状态列生成 Go int、JSON 输出数字、TS 是 number，列表页的状态开关
// 按数字比较才会显示「开」；bigint 的 ID 仍按字符串输出，避免前端丢精度。
// 防的是 integer 被当成 bigint 输出成字符串 "1"，开关的 record.status === 1 永远不成立。
func TestGeneratedCodeKeepsIntegerColumnsNumeric(t *testing.T) {
	db := sql.OpenDB(tableStructureConnector{columns: [][]driver.Value{
		// 列名、data_type、长度、SQL 类型、默认值、可空、注释、是否主键、约束类型，与 ParseTableWithDB 的查询列一致。
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""},
	}})
	defer db.Close()
	table, err := parser.ParseTableWithDB(db, "shared", "admin_sample")
	if err != nil {
		t.Fatal(err)
	}
	columns, err := reconcileGenColumns([]generator.GenColumn{
		{Name: "id", Dc: "ID", IsList: true, IsPrimary: true},
		{Name: "status", Dc: "状态", IsList: true, IsQuery: true, QueryWhere: consts.WhereModeEq, FormMode: consts.FormModeSelect},
	}, table.Columns)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(columns)
	if err != nil {
		t.Fatal(err)
	}
	data, err := generator.BuildTplData("admin_sample", "system", "示例管理", "shared", consts.GenTypeCrud, `{"autoOps":[]}`, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		t.Fatal(err)
	}
	contents := make(map[string]string, len(artifacts))
	for _, artifact := range artifacts {
		contents[artifact.spec.Name] = string(artifact.content)
	}

	if goType, tag := goStructField(t, contents["api.go"], "AdminSampleItem", "Status"); goType != "int" || tag != `json:"status"` {
		t.Errorf("integer status must be a plain Go int in the list item, got %s `%s`", goType, tag)
	}
	if goType, tag := goStructField(t, contents["api.go"], "AdminSampleItem", "Id"); goType != "int64" || tag != `json:"id,string"` {
		t.Errorf("bigint id must stay int64 and be written as a JSON string, got %s `%s`", goType, tag)
	}
	item := tsInterfaceBody(t, contents["api.ts"], "Item")
	if !strings.Contains(item, "status?: number;") || !strings.Contains(item, "id: string;") {
		t.Errorf("generated TS item must type integer status as number and bigint id as string:\n%s", item)
	}
	compared := regexp.MustCompile(`:checked="record\.status === ([^"]+)"`).FindStringSubmatch(contents["index.vue"])
	if compared == nil || !regexp.MustCompile(`^[0-9]+$`).MatchString(compared[1]) {
		t.Errorf("status switch must compare the numeric status with a number literal, got %v", compared)
	}
}

// 整数列手动设成开关时，生成的表单按项目统一的状态值取值：开 = 1、关 = 2（sys_common_status 的启用、停用），新增时默认开；
// bigint 在前端按字符串传，取值写成字符串。bool 列仍是 true/false，不带取值属性。
// 防的是开关按 true/false 取值：整数 1 显示成「关」，切换后提交 true/false。
func TestGeneratedIntegerSwitchUsesStatusValues(t *testing.T) {
	db := sql.OpenDB(tableStructureConnector{columns: [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""},
		{"recommend", "bigint", int64(0), "bigint", "2", false, "推荐", false, ""},
		{"enabled", "boolean", int64(0), "boolean", "false", false, "启用", false, ""},
	}})
	defer db.Close()
	table, err := parser.ParseTableWithDB(db, "shared", "admin_sample")
	if err != nil {
		t.Fatal(err)
	}
	configured := []generator.GenColumn{{Name: "id", Dc: "ID", IsList: true, IsPrimary: true}}
	for _, name := range []string{"status", "recommend", "enabled"} {
		configured = append(configured, generator.GenColumn{Name: name, Dc: name, IsEdit: true, FormMode: consts.FormModeSwitch})
	}
	columns, err := reconcileGenColumns(configured, table.Columns)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(columns)
	if err != nil {
		t.Fatal(err)
	}
	data, err := generator.BuildTplData("admin_sample", "system", "示例管理", "shared", consts.GenTypeCrud, `{"autoOps":[]}`, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		t.Fatal(err)
	}
	var edit string
	for _, artifact := range artifacts {
		if artifact.spec.Name == "edit.vue" {
			edit = string(artifact.content)
		}
	}

	for field, want := range map[string]string{
		"status":    ` :checked-value="1" :un-checked-value="2" `,
		"recommend": ` :checked-value="'1'" :un-checked-value="'2'" `,
		"enabled":   ` `,
	} {
		switchTag := regexp.MustCompile(`<a-switch v-model:checked="formData\.` + field + `"([^/]*)/>`).FindStringSubmatch(edit)
		if switchTag == nil || switchTag[1] != want {
			t.Errorf("the %s switch must carry attributes %q, got %v", field, want, switchTag)
		}
	}
	if !strings.Contains(edit, "} else {\n    formData.value = { status: 1, recommend: '1' };") {
		t.Errorf("a new record must start with the integer switches on (1) and leave the bool switch unset:\n%s", edit)
	}
}

// goStructField 解析生成的 Go 源码，返回结构体字段的类型和标签。
func goStructField(t *testing.T, source, typeName, fieldName string) (string, string) {
	t.Helper()
	file, err := goparser.ParseFile(token.NewFileSet(), "api.go", source, 0)
	if err != nil {
		t.Fatalf("parse generated Go: %v", err)
	}
	spec, ok := file.Scope.Lookup(typeName).Decl.(*ast.TypeSpec)
	if !ok {
		t.Fatalf("generated Go has no type %s", typeName)
	}
	for _, field := range spec.Type.(*ast.StructType).Fields.List {
		if len(field.Names) == 1 && field.Names[0].Name == fieldName {
			ident, _ := field.Type.(*ast.Ident)
			if ident == nil || field.Tag == nil {
				t.Fatalf("%s.%s is not a tagged named type", typeName, fieldName)
			}
			return ident.Name, strings.Trim(field.Tag.Value, "`")
		}
	}
	t.Fatalf("generated %s has no field %s", typeName, fieldName)
	return "", ""
}

// tsInterfaceBody 返回生成的 TS 里某个 interface 的花括号内容。
func tsInterfaceBody(t *testing.T, source, name string) string {
	t.Helper()
	location := regexp.MustCompile(`export interface ` + name + `\b[^{]*\{`).FindStringIndex(source)
	if location == nil {
		t.Fatalf("generated TS has no interface %s", name)
	}
	body := source[location[0]:]
	return body[:strings.Index(body, "}")+1]
}

// tableStructureConnector 是只回答 ParseTableWithDB 两条查询的数据库连接：表注释，以及按给定的行返回列信息。
type tableStructureConnector struct{ columns [][]driver.Value }

func (c tableStructureConnector) Connect(context.Context) (driver.Conn, error) {
	return tableStructureConn(c), nil
}

func (tableStructureConnector) Driver() driver.Driver { return nil }

type tableStructureConn struct{ columns [][]driver.Value }

func (c tableStructureConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, "obj_description") {
		return &staticRows{width: 1, values: [][]driver.Value{{"示例管理"}}}, nil
	}
	// 模拟约束列顺序，物理列通常按 id、tenant_id 排列，主键顺序相反。
	values := make([][]driver.Value, 0, len(c.columns))
	for _, row := range c.columns {
		position := int64(0)
		if row[7] == true {
			switch row[0] {
			case "tenant_id":
				position = 1
			case "id":
				position = 2
			default:
				position = 3
			}
		}
		values = append(values, append(append([]driver.Value{}, row...), position, false, row[1] == "jsonb"))
	}
	return &staticRows{width: 12, values: values}, nil
}

func (tableStructureConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepared statements are not supported")
}

func (tableStructureConn) Close() error { return nil }

func (tableStructureConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported")
}

type staticRows struct {
	width  int
	values [][]driver.Value
	next   int
}

func (r *staticRows) Columns() []string { return make([]string, r.width) }

func (r *staticRows) Close() error { return nil }

func (r *staticRows) Next(dest []driver.Value) error {
	if r.next >= len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.next])
	r.next++
	return nil
}
