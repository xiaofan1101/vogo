package devtool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

// 模块名和表名会拼进输出路径和生成的代码：只允许小写字母、数字（表名另允许下划线），借 // 注释和 .. 跳出生成目录的写法一律拒绝。
func TestGenerationNamesRejectPathTraversal(t *testing.T) {
	for _, module := range []string{"func", "type", "go", "main", "dao //../../../internal/dao", "../x", "a/b", "Tenant", "1abc", "", strings.Repeat("a", 33)} {
		if err := validateGenNames(module, "admin_user"); err == nil {
			t.Errorf("module name %q was accepted", module)
		}
	}
	for _, table := range []string{"../admin_user", "admin-user", "Admin", "a b", "", "system_123", "system_func", "system_main", "system_order_test"} {
		if err := validateGenNames("system", table); err == nil {
			t.Errorf("table name %q was accepted", table)
		}
	}
	if err := validateGenNames("system", "sys_post"); err != nil {
		t.Fatalf("a plain module and table were rejected: %v", err)
	}
}

// 字段说明、表注释、菜单名原样拼进 Go 和 Vue 源码：拒绝能打破字符串、结构体标签或 Vue 插值的字符。
func TestGenerationDisplayTextRejectsCodeBreakingCharacters(t *testing.T) {
	for _, text := range []string{"标题` }; func init() {", "备注' + fetch('x') + '", `说明"`, `a\b`, "<script>", "{{x}}", "${x}", "换\n行"} {
		if err := validateGenDisplayText("devtool.label_column_comment", text); err == nil {
			t.Errorf("display text %q was accepted", text)
		}
	}
	if err := validateGenDisplayText("devtool.label_column_comment", "用户名称（必填）"); err != nil {
		t.Fatalf("a plain label was rejected: %v", err)
	}
}

// 字段的标识符和类型按真实表结构重算，不采用客户端提交的值；不在表里的字段拒绝。
func TestReconcileGenColumnsUsesTheTableStructure(t *testing.T) {
	actual := []parser.Column{{Name: "user_name", Type: "character varying", SqlType: "varchar(64)", Length: 64, GoType: "string", TsType: "string"}}
	columns, err := reconcileGenColumns([]generator.GenColumn{{Name: "user_name", GoName: "X string `json:\"x\"`; Y", GoType: "string; func init(){}", TsName: "x: 1 }", Dc: "用户名", Align: "left"}}, actual)
	if err != nil {
		t.Fatal(err)
	}
	if got := columns[0]; got.GoName != "UserName" || got.GoType != "string" || got.TsName != "userName" || got.Length != 64 {
		t.Fatalf("reconciled column = %+v, want identifiers from the table structure", got)
	}
	for name, configured := range map[string]generator.GenColumn{
		"unknown column": {Name: "missing", Dc: "x"},
		"injected label": {Name: "user_name", Dc: "标题`"},
		"align":          {Name: "user_name", Dc: "x", Align: "left\" onclick=\"x"},
	} {
		if _, err := reconcileGenColumns([]generator.GenColumn{configured}, actual); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// 强制覆盖只能覆盖代码生成写出的文件（带生成标记），不能覆盖手写源码。
func TestForcedCoverOnlyOverwritesGeneratedFiles(t *testing.T) {
	dir := t.TempDir()
	generated, handwritten := filepath.Join(dir, "generated.go"), filepath.Join(dir, "handwritten.go")
	if err := os.WriteFile(generated, []byte(generatedFileMarkerGo+"\n\npackage x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(handwritten, []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ensureGeneratedFileOverwritable(generated, "generated.go"); err != nil {
		t.Fatalf("a generated file could not be overwritten: %v", err)
	}
	if err := ensureGeneratedFileOverwritable(handwritten, "handwritten.go"); err == nil {
		t.Fatal("a handwritten file was allowed to be overwritten")
	}
}

// 渲染出的每个源码文件都带生成标记（翻译表和共用登记表是合并写入、不整个覆盖，不带标记），输出路径都落在各自的生成目录内；
// 生成的接口带输入上限和批量 ID 上限。
func TestRenderedArtifactsAreMarkedBoundedAndContained(t *testing.T) {
	data, err := generator.BuildTplData("admin_sample", "system", "示例管理", "shared", 10, `{"autoOps":[]}`,
		`[{"name":"id","goName":"Id","goType":"int64","tsName":"id","tsType":"string","isList":true,"isPrimary":true,"dc":"ID"},
		  {"name":"name","goName":"Name","goType":"string","tsName":"name","tsType":"string","sqlType":"varchar(64)","length":64,"isEdit":true,"isList":true,"isQuery":true,"queryWhere":"LIKE %...%","formMode":"Input","required":true,"dc":"名称"}]`)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		t.Fatal(err)
	}
	contents := map[string]string{}
	for _, artifact := range artifacts {
		contents[artifact.spec.Name] = string(artifact.content)
		if artifact.spec.Name == "interface.go" {
			if !strings.HasPrefix(string(artifact.content), goFrameInterfaceHeader) {
				t.Error("GoFrame interface header missing")
			}
			continue
		}
		if !artifact.spec.merged() && !strings.Contains(string(artifact.content), "vogo:generated") {
			t.Errorf("%s does not carry the generator marker", artifact.spec.Name)
		}
	}
	if err := validateArtifactPaths(generationArtifacts(data)); err != nil {
		t.Fatalf("valid artifacts were rejected: %v", err)
	}
	escaped := data
	escaped.ModulePath = "../../x"
	if err := validateArtifactPaths(generationArtifacts(escaped)); err == nil {
		t.Fatal("artifacts outside the generation roots were accepted")
	}
	if !strings.Contains(contents["api_delete.go"], `v:"required|max-length:100`) || !strings.Contains(contents["api.go"], `max-length:64`) {
		t.Fatalf("generated API must bound batch ids and string lengths:\n%s", contents["api.go"])
	}
	if !strings.Contains(contents["service.go"], "batchids.NormalizeInt64") {
		t.Fatal("generated service must normalize batch ids")
	}
}

func TestGenerationRejectsDuplicateColumns(t *testing.T) {
	_, err := reconcileGenColumns([]generator.GenColumn{{Name: "code"}, {Name: "code"}}, []parser.Column{{Name: "code", GoType: "string"}})
	if err == nil {
		t.Fatal("duplicate config would generate duplicate fields")
	}
	for _, names := range [][2]string{{"title2", "title_2"}, {"created_by", "created__by"}} {
		_, err := reconcileGenColumns([]generator.GenColumn{{Name: names[1], IsEdit: true}},
			[]parser.Column{{Name: names[0]}, {Name: names[1]}})
		if err == nil {
			t.Errorf("database columns %v would produce the same generated identifier", names)
		}
	}
}

func TestGeneratedEditOnlyIncludesBusinessColumns(t *testing.T) {
	data, err := generator.BuildTplData("shop_order", "shop", "订单", "shared", 10, "{}", `[
 {"name":"id","isEdit":true},{"name":"tenant_id","isEdit":true},
 {"name":"created_by","isEdit":true},{"name":"updated_by","isEdit":true},{"name":"deleted_by","isEdit":true},
 {"name":"created_at","isEdit":true},{"name":"updated_at","isEdit":true},{"name":"deleted_at","isEdit":true},
 {"name":"delete_batch_id","isEdit":true},{"name":"code","isEdit":true}]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.EditColumns) != 1 || data.EditColumns[0].Name != "code" {
		t.Fatalf("edit columns contain server-managed values: %v", data.EditColumns)
	}
}
