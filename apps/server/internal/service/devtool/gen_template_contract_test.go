package devtool

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/service/devtool/generator"
)

func TestGeneratorTemplatesFollowProjectLayering(t *testing.T) {
	serviceTemplate := readGeneratorTemplate(t, "tpl/go/service.tpl")
	if strings.Contains(serviceTemplate, "g.Map") || strings.Contains(serviceTemplate, "g.DB().Ctx(ctx).Model") {
		t.Fatal("generated service must use generated DAO and DO instead of maps or generic table models")
	}
	for _, expected := range []string{`"vogo/internal/dao"`, `"vogo/internal/model/do"`, `"vogo/internal/model"`} {
		if !strings.Contains(serviceTemplate, expected) {
			t.Fatalf("generated service is missing %s", expected)
		}
	}

	apiTemplate := readGeneratorTemplate(t, "tpl/go/api.tpl")
	if strings.Contains(apiTemplate, `path:"/admin/`) {
		t.Fatal("generated API metadata paths must be relative to the registered controller group")
	}
	controllerTemplate := readGeneratorTemplate(t, "tpl/go/controller.tpl")
	if !strings.Contains(controllerTemplate, "RegisterGeneratedRoute") || !strings.Contains(controllerTemplate, "RegisterPermissionRule") {
		t.Fatal("generated controller must register routes and permission rules")
	}

	frontendAPI := readGeneratorTemplate(t, "tpl/frontend/api.ts.tpl")
	if strings.Contains(frontendAPI, "ids: number[]") {
		t.Fatal("generated frontend API must preserve int64 identifiers as strings")
	}
	frontendPage := readGeneratorTemplate(t, "tpl/frontend/index.vue.tpl")
	for _, permission := range []string{":add'", ":edit'", ":delete'"} {
		if !strings.Contains(frontendPage, permission) {
			t.Fatalf("generated page is missing button permission %s", permission)
		}
	}
	// 改状态按编辑权限放行，没有单独的状态权限码。
	if strings.Contains(frontendPage, ":status'") || strings.Contains(controllerTemplate, ":status\"") {
		t.Fatal("generated status switch must use the edit permission")
	}
}

func TestGeneratorRendersAllApplicationArtifacts(t *testing.T) {
	data, err := generator.BuildTplData(
		"admin_sample",
		"system",
		"示例管理",
		"shared",
		10,
		`{"autoOps":["runDao"]}`,
		`[
			{"name":"id","goName":"Id","goType":"int64","tsName":"id","tsType":"string","isList":true,"isPrimary":true,"dc":"ID"},
			{"name":"name","goName":"Name","goType":"string","tsName":"name","tsType":"string","isEdit":true,"isList":true,"isQuery":true,"queryWhere":"LIKE %...%","formMode":"Input","required":true,"dc":"名称"},
			{"name":"status","goName":"Status","goType":"int","tsName":"status","tsType":"number","isEdit":true,"isList":true,"formMode":"Switch","dc":"状态"}
		]`,
	)
	if err != nil {
		t.Fatal(err)
	}

	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		t.Fatal(err)
	}
	// 7 个源码文件、每种语言各一份后端翻译表和前端语言包、2 个共享登记表。
	if want := 7 + 2*len(i18n.Languages) + 2; len(artifacts) != want {
		t.Fatalf("expected 7 source files, %d server text catalogs, %d frontend catalogs and 2 shared registries, got %d",
			len(i18n.Languages), len(i18n.Languages), len(artifacts))
	}

	contents := make(map[string]string, len(artifacts))
	for _, artifact := range artifacts {
		contents[artifact.spec.Name] = string(artifact.content)
		if artifact.spec.Name == "service.go" && !strings.Contains(artifact.spec.OutputPath, "/internal/service/"+data.ModulePath+"/") {
			t.Fatal("generated service must belong to its business module")
		}
	}
	if !strings.Contains(contents["service.go"], "dao.AdminSample") {
		t.Fatal("generated service does not use the table DAO")
	}
	if !strings.Contains(contents["service.go"], "package "+data.ModulePath) ||
		!strings.Contains(contents["service.go"], "bizctx.TenantIDOrDefault(ctx)") ||
		!strings.Contains(contents["controller.go"], `"vogo/internal/service/`+data.ModulePath+`"`) {
		t.Fatal("generated module must use shared context and its own service import")
	}
	if !strings.Contains(contents["controller.go"], data.Resource+":list") {
		t.Fatal("generated controller does not register module permissions")
	}
	if !strings.Contains(contents["api.ts"], "id?: string") {
		t.Fatal("generated frontend must preserve bigint identifiers as strings")
	}
}

func TestGeneratorRejectsUnsupportedGenerationTypes(t *testing.T) {
	if err := validateGenerationType(10); err != nil {
		t.Fatalf("CRUD generation must remain supported: %v", err)
	}
	if err := validateGenerationType(11); err == nil {
		t.Fatal("tree generation must not silently emit CRUD code")
	} else if gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("unsupported generation type must be a client-safe parameter error, got %v", err)
	}
}

func TestGeneratorOptionsRequireFormalShape(t *testing.T) {
	valid := `{
		"tree":{"titleColumn":"","styleType":1},
		"headOps":[],"columnOps":[],"autoOps":[],
		"menu":{"pid":"0","icon":"","name":"","sort":0},
		"presetStep":{"formGridCols":2}
	}`
	if _, err := parseGenOptions(valid); err != nil {
		t.Fatalf("formal generator options were rejected: %v", err)
	}
	for _, invalid := range []string{
		`{}`,
		`{"tree":{},"headOps":[],"columnOps":[],"autoOps":[],"menu":{},"presetStep":{"formGridCols":2}}`,
		`{"tree":{"titleColumn":"","styleType":1},"headOps":{},"columnOps":[],"autoOps":[],"menu":{"pid":"0","icon":"","name":"","sort":0},"presetStep":{"formGridCols":2}}`,
	} {
		if _, err := parseGenOptions(invalid); err == nil {
			t.Fatalf("incomplete generator options were accepted: %s", invalid)
		}
	}
}

func readGeneratorTemplate(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
