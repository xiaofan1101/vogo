package devtool

import (
	"database/sql/driver"
	"os/exec"
	"strings"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
)

// 主键 id 永远不作为可编辑字段：编辑请求、详情和 model 本来就带 Id（新增时为空、编辑时按它更新），生成配置把 id 设为
// 可编辑（字段属性面板允许勾选）时忽略这项配置，不能再生成一个 Id 字段。防的是 EditReq、DetailRes 出现两个 Id，
// 生成的代码编译失败；编辑弹窗也不能出现主键输入框。
func TestGeneratedCodeIgnoresEditableId(t *testing.T) {
	artifacts := renderSample(t, "admin_post", "gencheck", [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"name", "character varying", int64(64), "varchar(64)", "''::character varying", false, "名称", false, ""},
	}, []generator.GenColumn{
		{Name: "id", Dc: "ID", IsEdit: true, Required: true, IsList: true, IsPrimary: true, FormMode: consts.FormModeInputNumber},
		{Name: "name", Dc: "名称", IsEdit: true, IsList: true, FormMode: consts.FormModeInput, Required: true},
	})
	contents := map[string]string{}
	for _, artifact := range artifacts {
		contents[artifact.spec.Name] = string(artifact.content)
	}
	for _, check := range []struct{ file, typeName string }{
		{"api.go", "AdminPostEditReq"}, {"api.go", "AdminPostDetailRes"},
		{"model.go", "AdminPostEditInput"}, {"model.go", "AdminPostDetailOutput"},
	} {
		count := 0
		for _, field := range goStructFields(t, contents[check.file], check.typeName) {
			for _, name := range field.Names {
				if name.Name == "Id" {
					count++
				}
			}
		}
		if count != 1 {
			t.Errorf("%s in %s must have exactly one Id field, got %d", check.typeName, check.file, count)
		}
	}
	if strings.Contains(contents["edit.vue"], "formData.id") {
		t.Errorf("the edit modal must not render an input for the primary key:\n%s", contents["edit.vue"])
	}

	if testing.Short() {
		t.Skip("compiling the generated code runs go build")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool is not on PATH")
	}
	overlayFile, packages := generationOverlay(t, artifacts)
	cmd := exec.Command(goTool, append([]string{"build", "-overlay", overlayFile}, packages...)...)
	cmd.Dir = generatorServerRoot()
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated Go code does not compile: %v\n%s", err, output)
	}
}
