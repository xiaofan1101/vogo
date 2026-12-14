package devtool

import (
	"database/sql/driver"
	"regexp"
	"strings"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
)

// 生成的列表页用 record.id 调编辑、删除和状态接口，列表项（Go 的接口 Item、model Item 和前端 Item 类型）必须始终带 id；
// 「列表显示」只决定表格里显示哪些列。防的是生成配置把 id 设为不在列表显示时，列表接口不返回 id，编辑、删除、状态开关全部失效。
func TestGeneratedListItemAlwaysCarriesId(t *testing.T) {
	contents := renderSampleArtifacts(t, "admin_sample", "system", [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"name", "character varying", int64(64), "varchar(64)", "''::character varying", false, "名称", false, ""},
		{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""},
	}, []generator.GenColumn{
		{Name: "id", Dc: "ID", IsPrimary: true},
		{Name: "name", Dc: "名称", IsEdit: true, IsList: true, FormMode: consts.FormModeInput},
		{Name: "status", Dc: "状态", IsEdit: true, IsList: true, FormMode: consts.FormModeSwitch},
	})

	if goType, tag := goStructField(t, contents["api.go"], "AdminSampleItem", "Id"); goType != "int64" || tag != `json:"id,string"` {
		t.Errorf("the list item must carry the id as int64 written as a JSON string, got %s `%s`", goType, tag)
	}
	if goType, tag := goStructField(t, contents["model.go"], "AdminSampleItem", "Id"); goType != "int64" || tag != `json:"id"` {
		t.Errorf("the service list item must scan the id column, got %s `%s`", goType, tag)
	}
	if !regexp.MustCompile(`v1\.AdminSampleItem\{[^}]*\n\s*Id:\s+item\.Id,`).MatchString(contents["controller.go"]) {
		t.Errorf("the controller must copy the id into the list item:\n%s", contents["controller.go"])
	}
	if item := tsInterfaceBody(t, contents["api.ts"], "Item"); !strings.Contains(item, "id: string;") {
		t.Errorf("the frontend list item must carry the id as a string:\n%s", item)
	}

	page := contents["index.vue"]
	if strings.Contains(page, `data-index="id"`) {
		t.Errorf("the id column is not configured to show, the table must not render it:\n%s", page)
	}
	for _, call := range []string{`editRecordId.value = record.id;`, `deleteAdminSampleApi([record.id])`, `setAdminSampleStatusApi([record.id], status)`} {
		if !strings.Contains(page, call) {
			t.Errorf("the list page must still call %s with the row id:\n%s", call, page)
		}
	}
}
