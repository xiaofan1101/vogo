package devtool

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
)

// 生成的编辑弹窗打开时按 id 取整条记录作初值，不用列表行：列表接口只返回进列表的字段，可编辑但不在列表里的字段（这里的备注）
// 用列表行作初值时是空的，保存时提交成空值，覆盖库里的数据。详情接口返回编辑接口要提交的全部字段，只在编辑权限码下放行，
// 按 id 和租户取一条。
func TestGeneratedEditModalLoadsTheFullRecord(t *testing.T) {
	contents := renderSampleArtifacts(t, "admin_sample", "system", [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"name", "character varying", int64(64), "varchar(64)", "''::character varying", false, "名称", false, ""},
		{"remark", "text", int64(0), "text", "''::text", false, "备注", false, ""},
	}, []generator.GenColumn{
		{Name: "id", Dc: "ID", IsList: true, IsPrimary: true},
		{Name: "name", Dc: "名称", IsEdit: true, IsList: true, FormMode: consts.FormModeInput},
		{Name: "remark", Dc: "备注", IsEdit: true, FormMode: consts.FormModeInputTextarea},
	})
	edit, page, frontendAPI := contents["edit.vue"], contents["index.vue"], contents["api.ts"]

	if regexp.MustCompile(`props\.record\b`).MatchString(edit) {
		t.Errorf("the edit modal must not start from the list row, it lacks the remark:\n%s", edit)
	}
	if !regexp.MustCompile(`import \{[^}]*\bgetAdminSampleDetailApi\b[^}]*\} from '#/api/system/admin_sample';`).MatchString(edit) ||
		!regexp.MustCompile(`if \(props\.recordId\) \{\s*loadRecord\(props\.recordId, openCount\);`).MatchString(edit) ||
		!regexp.MustCompile(`const record = await getAdminSampleDetailApi\(id\);\s*if \(opened === openCount\) \{\s*formData\.value = record;`).MatchString(edit) {
		t.Errorf("the edit modal must fill the form with the record loaded by id:\n%s", edit)
	}
	if !strings.Contains(page, `editRecordId.value = record.id;`) || !strings.Contains(page, `:record-id="editRecordId"`) {
		t.Errorf("the list page must hand the edit modal only the record id:\n%s", page)
	}
	if !regexp.MustCompile(`export async function getAdminSampleDetailApi\(id: string\) \{\s*` +
		`return requestClient\.get<AdminSampleApi\.EditParams>\('/admin/system/admin_sample/detail', \{ params: \{ id \} \}\);`).MatchString(frontendAPI) {
		t.Errorf("the frontend API must load the edit params from the detail route:\n%s", frontendAPI)
	}

	if meta := goStructMetaTag(t, contents["api.go"], "AdminSampleDetailReq"); !strings.Contains(meta, `path:"/detail" method:"get"`) {
		t.Errorf("the detail request must be GET /detail under the module prefix, got %s", meta)
	}
	editFields, detailFields := goStructJSONNames(t, contents["api.go"], "AdminSampleEditReq"), goStructJSONNames(t, contents["api.go"], "AdminSampleDetailRes")
	if !reflect.DeepEqual(editFields, detailFields) || detailFields["Remark"] != "remark" {
		t.Errorf("the detail must return every field the edit request submits, edit %v, detail %v", editFields, detailFields)
	}
	controller := contents["controller.go"]
	if !strings.Contains(controller, "generatedAdminSample.Detail,") ||
		!strings.Contains(controller, `middleware.RegisterPermissionRule("GET", "/admin/system/admin_sample/detail", []string{"system:admin-sample:edit"}, "", "")`) {
		t.Errorf("the detail route must be registered behind the edit permission:\n%s", controller)
	}
	if !strings.Contains(contents["service.go"], "Where(do.AdminSample{Id: id, TenantId: bizctx.TenantIDOrDefault(ctx)}).\n\t\tScan(&detail)") {
		t.Errorf("the detail must be read by id within the current tenant:\n%s", contents["service.go"])
	}
}

// 生成的 Go 代码（接口、model、service、controller）放进项目一起编译：状态接口按 integer、bigint、boolean 三种 status 列的类型
// 传值，详情接口的 Req、Res、service 返回值互相对得上；搜索栏的每一类查询（区间、IN、NOT IN、比较、布尔、日期）生成的
// 请求参数和查询条件类型对得上；引用列的登记和保存前的父记录检查对得上（用 config_namespace 表）。用已有的 admin_post、admin_role 表的 dao、do（字段是 any），
// 生成文件经 go build -overlay 加进一个不存在的模块 gencheck，不写进工作区。
func TestGeneratedGoCodeCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("compiling the generated code runs go build")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool is not on PATH")
	}
	for _, status := range [][]driver.Value{
		{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""},
		{"status", "bigint", int64(0), "bigint", "1", false, "状态", false, ""},
		{"status", "boolean", int64(0), "boolean", "true", false, "状态", false, ""},
	} {
		t.Run(status[1].(string), func(t *testing.T) {
			buildGeneratedGo(t, goTool, renderSampleSpecs(t, status))
		})
	}
	t.Run("queries", func(t *testing.T) {
		buildGeneratedGo(t, goTool, renderQuerySampleSpecs(t, true))
	})
	t.Run("references", func(t *testing.T) {
		buildGeneratedGo(t, goTool, renderReferenceSampleSpecs(t))
	})
}

// buildGeneratedGo 把生成的 Go 文件经 overlay 放进项目编译。
func buildGeneratedGo(t *testing.T, goTool string, artifacts []renderedGenerationArtifact) {
	t.Helper()
	overlayFile, packages := generationOverlay(t, artifacts)
	cmd := exec.Command(goTool, append([]string{"build", "-overlay", overlayFile}, packages...)...)
	cmd.Dir = generatorServerRoot()
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated Go code does not compile: %v\n%s", err, output)
	}
}

// generationOverlay 把生成的 Go 文件、后端翻译表和「更多筛选」目录（都嵌进后端程序）写进临时目录，返回 go build/test 的
// -overlay 文件和生成的 Go 包；不写进工作区，也不能遮住工作区里已有的源码文件。翻译表和目录是合并后的内容，可以遮住已有文件。
// 前端文件和字段权限目录脚本读的清单与 Go 程序无关，不放进去。
func generationOverlay(t *testing.T, artifacts []renderedGenerationArtifact) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	overlay := map[string]map[string]string{"Replace": {}}
	var packages []string
	for index, artifact := range artifacts {
		isGo := filepath.Ext(artifact.spec.OutputPath) == ".go"
		embedded := (artifact.spec.Language != "" && !artifact.spec.Web) || artifact.spec.Registry == listFilterRegistry
		if !isGo && !embedded {
			continue
		}
		if _, err := os.Stat(artifact.spec.OutputPath); isGo && !os.IsNotExist(err) {
			t.Fatalf("the overlay must not shadow an existing file %s", artifact.spec.DisplayPath)
		}
		backing := filepath.Join(dir, fmt.Sprintf("%d%s", index, filepath.Ext(artifact.spec.OutputPath)))
		if err := os.WriteFile(backing, artifact.content, 0o600); err != nil {
			t.Fatal(err)
		}
		overlay["Replace"][artifact.spec.OutputPath] = backing
		if isGo {
			packages = append(packages, "./"+filepath.ToSlash(mustRel(t, generatorServerRoot(), filepath.Dir(artifact.spec.OutputPath))))
		}
	}
	overlayFile := filepath.Join(dir, "overlay.json")
	raw, err := json.Marshal(overlay)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(overlayFile, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return overlayFile, packages
}

// renderSampleSpecs 按 admin_post 的表结构渲染模块 gencheck 的生成文件：名称、编码、排序、备注进编辑表单，status 是给定的列。
func renderSampleSpecs(t *testing.T, status []driver.Value) []renderedGenerationArtifact {
	t.Helper()
	return renderSample(t, "admin_post", "gencheck", [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"name", "character varying", int64(64), "varchar(64)", "''::character varying", false, "名称", false, ""},
		{"code", "character varying", int64(64), "varchar(64)", "''::character varying", false, "编码", false, ""},
		{"sort", "integer", int64(0), "integer", "0", false, "排序", false, ""},
		{"remark", "character varying", int64(500), "varchar(500)", "''::character varying", false, "备注", false, ""},
		status,
	}, []generator.GenColumn{
		{Name: "id", Dc: "ID", IsList: true, IsPrimary: true, IsSort: true},
		{Name: "name", Dc: "名称", IsEdit: true, IsList: true, IsQuery: true, QueryWhere: consts.WhereModeLikeAll, FormMode: consts.FormModeInput, Required: true},
		{Name: "code", Dc: "编码", IsEdit: true, IsList: true, FormMode: consts.FormModeInput},
		{Name: "sort", Dc: "排序", IsEdit: true, IsList: true, FormMode: consts.FormModeInputNumber},
		{Name: "remark", Dc: "备注", IsEdit: true, FormMode: consts.FormModeInputTextarea},
		{Name: "status", Dc: "状态", IsEdit: true, IsList: true, IsQuery: true, QueryWhere: consts.WhereModeEq, FormMode: consts.FormModeSwitch},
	})
}

func mustRel(t *testing.T, base, target string) string {
	t.Helper()
	rel, err := filepath.Rel(base, target)
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

// goStructJSONNames 解析生成的 Go 源码，返回结构体各字段（不含 g.Meta）的 json 名，键是字段名。
func goStructJSONNames(t *testing.T, source, typeName string) map[string]string {
	t.Helper()
	names := map[string]string{}
	for _, field := range goStructFields(t, source, typeName) {
		if len(field.Names) != 1 || field.Tag == nil {
			continue
		}
		tag := reflect.StructTag(strings.Trim(field.Tag.Value, "`"))
		names[field.Names[0].Name] = strings.Split(tag.Get("json"), ",")[0]
	}
	return names
}

// goStructMetaTag 返回结构体里 g.Meta 字段的标签。
func goStructMetaTag(t *testing.T, source, typeName string) string {
	t.Helper()
	for _, field := range goStructFields(t, source, typeName) {
		if selector, ok := field.Type.(*ast.SelectorExpr); ok && selector.Sel.Name == "Meta" && len(field.Names) == 0 && field.Tag != nil {
			return field.Tag.Value
		}
	}
	t.Fatalf("generated %s has no g.Meta", typeName)
	return ""
}

func goStructFields(t *testing.T, source, typeName string) []*ast.Field {
	t.Helper()
	file, err := goparser.ParseFile(token.NewFileSet(), "api.go", source, 0)
	if err != nil {
		t.Fatalf("parse generated Go: %v", err)
	}
	object := file.Scope.Lookup(typeName)
	if object == nil {
		t.Fatalf("generated Go has no type %s", typeName)
	}
	spec, ok := object.Decl.(*ast.TypeSpec)
	if !ok {
		t.Fatalf("generated Go has no type %s", typeName)
	}
	return spec.Type.(*ast.StructType).Fields.List
}
