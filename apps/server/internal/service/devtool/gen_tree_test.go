package devtool

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

func treeSampleData(t *testing.T) generator.TplData {
	t.Helper()
	return treeDataWithTitle(t, true)
}

// 浏览器挂载样例隐藏标题列，验证搜索路径能独立显示。连库样例保留标题列。
func treeDataWithTitle(t *testing.T, listTitle bool) generator.TplData {
	t.Helper()
	options := gjson.New(`{"tree":{"pidColumn":"pid","titleColumn":"name"},"autoOps":[],"presetStep":{"formGridCols":2}}`)
	columns, err := prepareGenColumns("admin_dept", consts.GenTypeTree, options, []generator.GenColumn{
		{Name: "id", Dc: "ID", IsPrimary: true, IsList: true},
		{Name: "pid", Dc: "上级", IsList: true, IsEdit: true, IsQuery: true, FormMode: consts.FormModePidTreeSelect},
		{Name: "name", Dc: "名称", IsList: listTitle, IsEdit: true, Required: true, IsQuery: true, QueryWhere: consts.WhereModeLikeAll, IsExport: true, FormMode: consts.FormModeInput},
		{Name: "remark", Dc: "备注", IsEdit: true, IsExport: true, FormMode: consts.FormModeInputTextarea},
	}, []parser.Column{
		{Name: "id", Type: "bigint", SqlType: "bigint", TsType: "string", GoType: "int64", IsPrimary: true},
		{Name: "pid", Type: "bigint", SqlType: "bigint", TsType: "string", GoType: "int64", IsNullable: true},
		{Name: "name", Type: "character varying", SqlType: "varchar(64)", Length: 64, TsType: "string", GoType: "string"},
		{Name: "remark", Type: "text", SqlType: "text", TsType: "string", GoType: "string", IsNullable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(columns)
	if err != nil {
		t.Fatal(err)
	}
	data, err := generator.BuildTplData("admin_dept", "gencheck", "示例树", "shared", consts.GenTypeTree, options.MustToJsonString(), string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateGenTemplate(data); err != nil {
		t.Fatal(err)
	}
	return data
}

func renderTreeSample(t *testing.T) []renderedGenerationArtifact {
	t.Helper()
	artifacts, err := renderGenerationArtifacts(treeDataWithTitle(t, false))
	if err != nil {
		t.Fatal(err)
	}
	return artifacts
}

func TestTreeIdentifiersCannotCollide(t *testing.T) {
	for _, field := range []string{"node_id", "exclude_id", "tree_parent_id", "has_children", "tree_path", "tree_parent_name"} {
		data := treeSampleData(t)
		name := generator.SnakeToPascal(field)
		col := generator.GenColumn{Name: field, GoName: name, TsName: generator.PascalToCamel(name)}
		data.ItemColumns = append(data.ItemColumns, col)
		data.QueryFields = append(data.QueryFields, generator.QueryField{Col: col, GoName: name, Param: col.TsName})
		if genParamErrorKey(validateGenIdentifiers(data)) != "devtool.identifier_conflict" {
			t.Errorf("tree field collision accepted: %s", field)
		}
	}
}

func TestGeneratedExportPermissionsFollowRegeneration(t *testing.T) {
	data := treeSampleData(t)
	spec := generationArtifact{Registry: exportPermissionRegistry, OutputPath: filepath.Join(t.TempDir(), "generated-permissions.json")}
	if err := os.WriteFile(spec.OutputPath, []byte(`{"gen_other":{"permissions":["other:list","other:export"],"titleKey":"other.generated.sample.title"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	type entry struct {
		Permissions []string
		TitleKey    string
	}
	save := func() map[string]entry {
		t.Helper()
		content, err := mergeGeneratedRegistry(spec, data)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(spec.OutputPath, content, 0600); err != nil {
			t.Fatal(err)
		}
		var permissions map[string]entry
		if err := json.Unmarshal(content, &permissions); err != nil {
			t.Fatal(err)
		}
		if permissions["gen_other"].TitleKey != "other.generated.sample.title" || !slices.Equal(permissions["gen_other"].Permissions, []string{"other:list", "other:export"}) {
			t.Fatalf("unrelated registration changed: %v", permissions)
		}
		return permissions
	}
	if got := save()["gen_admin_dept"]; got.TitleKey != "gencheck.generated.admin_dept.title" || !slices.Equal(got.Permissions, []string{"gencheck:admin-dept:list", "gencheck:admin-dept:export"}) {
		t.Fatalf("task permissions %v", got)
	}
	for i := range data.AllColumns {
		data.AllColumns[i].IsExport = false
	}
	if _, ok := save()["gen_admin_dept"]; ok {
		t.Fatal("stale export when all columns are deselected")
	}
}
