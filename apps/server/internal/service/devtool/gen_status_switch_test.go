package devtool

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"strings"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

// 列表页的状态开关和状态接口按 status 列的类型取值：integer 开 = 1、关 = 2（Go int、TS number），bigint 是 '1'、'2'
// （Go int64，前端按字符串传），boolean 是 true、false（Go bool、TS boolean）。开关比较的值、切换后提交的值、状态接口 Req
// 和 service 参数的类型、前端状态接口参数的类型必须一致；其他类型的 status 列不生成开关、状态接口和状态按钮。
// 防的是不论类型一律按 record.status === 1 比较、状态接口收 int：bigint 的 '1' 和 boolean 的 true 永远显示「关」，
// 切换后提交 1、2，boolean 列写不进去。
func TestGeneratedStatusSwitchFollowsColumnType(t *testing.T) {
	for _, tc := range []struct {
		column                  []driver.Value
		goType, tsType, on, off string
	}{
		{[]driver.Value{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""}, "int", "number", "1", "2"},
		{[]driver.Value{"status", "bigint", int64(0), "bigint", "1", false, "状态", false, ""}, "int64", "string", "'1'", "'2'"},
		{[]driver.Value{"status", "boolean", int64(0), "boolean", "true", false, "状态", false, ""}, "bool", "boolean", "true", "false"},
	} {
		t.Run(tc.column[1].(string), func(t *testing.T) {
			contents := renderStatusSample(t, tc.column)

			for _, want := range []string{
				fmt.Sprintf(`:checked="record.status === %s"`, tc.on),
				fmt.Sprintf(`const status = checked ? %s : %s;`, tc.on, tc.off),
				fmt.Sprintf(`statusRequest: (ids, enabled) => setAdminSampleStatusApi(ids, enabled ? %s : %s)`, tc.on, tc.off),
			} {
				if !strings.Contains(contents["index.vue"], want) {
					t.Errorf("the list switch and batch status must compare and send the %s status with %s/%s, want %s in:\n%s",
						tc.column[1], tc.on, tc.off, want, contents["index.vue"])
				}
			}
			if !strings.Contains(tsInterfaceBody(t, contents["api.ts"], "Item"), "status?: "+tc.tsType+";") {
				t.Errorf("the list item must type status as %s:\n%s", tc.tsType, contents["api.ts"])
			}
			if !strings.Contains(contents["api.ts"], "export async function setAdminSampleStatusApi(ids: string[], status: "+tc.tsType+")") {
				t.Errorf("the status API must send the status as %s:\n%s", tc.tsType, contents["api.ts"])
			}
			if goType, _ := goStructField(t, contents["api.go"], "AdminSampleStatusReq", "Status"); goType != tc.goType {
				t.Errorf("the status request must bind the status as %s like the column, got %s", tc.goType, goType)
			}
			if goType := goMethodParamType(t, contents["service.go"], "SetStatus", "status"); goType != tc.goType {
				t.Errorf("the service must write the status as %s like the column, got %s", tc.goType, goType)
			}
		})
	}

	t.Run("character varying", func(t *testing.T) {
		contents := renderStatusSample(t, []driver.Value{"status", "character varying", int64(16), "varchar(16)", "'on'::character varying", false, "状态", false, ""})
		for name, marker := range map[string]string{
			"index.vue":     "handleStatusChange",
			"api.ts":        "StatusApi",
			"api.go":        "StatusReq",
			"controller.go": "/status",
			"service.go":    "SetStatus",
		} {
			if strings.Contains(contents[name], marker) {
				t.Errorf("a text status column has no on/off values, %s must not contain %s:\n%s", name, marker, contents[name])
			}
		}
	})
}

// renderStatusSample 渲染表 admin_sample（模块 system）的生成结果：主键 id、名称 name 和给定的 status 列，status 进列表和编辑表单。
func renderStatusSample(t *testing.T, status []driver.Value) map[string]string {
	t.Helper()
	return renderSampleArtifacts(t, "admin_sample", "system", [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"name", "character varying", int64(64), "varchar(64)", "''::character varying", false, "名称", false, ""},
		status,
	}, []generator.GenColumn{
		{Name: "id", Dc: "ID", IsList: true, IsPrimary: true},
		{Name: "name", Dc: "名称", IsEdit: true, IsList: true, FormMode: consts.FormModeInput},
		{Name: "status", Dc: "状态", IsEdit: true, IsList: true, FormMode: consts.FormModeSwitch},
	})
}

// renderSampleArtifacts 同 renderSample，返回文件名到内容的对应。
func renderSampleArtifacts(t *testing.T, table, module string, columns [][]driver.Value, configured []generator.GenColumn) map[string]string {
	t.Helper()
	artifacts := renderSample(t, table, module, columns, configured)
	contents := make(map[string]string, len(artifacts))
	for _, artifact := range artifacts {
		contents[artifact.spec.Name] = string(artifact.content)
	}
	return contents
}

// renderSample 用只回答表结构查询的假连接读表（行的格式同 tableStructureConnector），按真实解析器和生成配置渲染全部生成文件。
func renderSample(t *testing.T, table, module string, columns [][]driver.Value, configured []generator.GenColumn) []renderedGenerationArtifact {
	t.Helper()
	db := sql.OpenDB(tableStructureConnector{columns: columns})
	defer db.Close()
	info, err := parser.ParseTableWithDB(db, "shared", table)
	if err != nil {
		t.Fatal(err)
	}
	reconciled, err := reconcileGenColumns(configured, info.Columns)
	if err != nil {
		t.Fatal(err)
	}
	for i := range reconciled {
		reconciled[i].SetControlTypes()
	}
	if reconciled, err = resolveGenReferences(table, reconciled, info.Columns); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(reconciled)
	if err != nil {
		t.Fatal(err)
	}
	data, err := generator.BuildTplData(table, module, "示例管理", "shared", consts.GenTypeCrud, `{"autoOps":[]}`, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		t.Fatal(err)
	}
	return artifacts
}

// goMethodParamType 解析生成的 Go 源码，返回方法某个参数的类型名。
func goMethodParamType(t *testing.T, source, method, param string) string {
	t.Helper()
	file, err := goparser.ParseFile(token.NewFileSet(), "service.go", source, 0)
	if err != nil {
		t.Fatalf("parse generated Go: %v", err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != method {
			continue
		}
		for _, field := range fn.Type.Params.List {
			for _, name := range field.Names {
				if name.Name == param {
					ident, _ := field.Type.(*ast.Ident)
					if ident == nil {
						t.Fatalf("%s parameter %s is not a named type", method, param)
					}
					return ident.Name
				}
			}
		}
	}
	t.Fatalf("generated Go has no method %s with parameter %s", method, param)
	return ""
}
