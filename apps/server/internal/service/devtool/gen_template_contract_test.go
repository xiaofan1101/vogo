package devtool

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/hack/cli/generator"
	"vogo/internal/consts"
)

func TestGeneratorTemplatesFollowProjectLayering(t *testing.T) {
	serviceTemplate := readGeneratorTemplate(t, "../../../hack/cli/tpl/go/service.tpl")
	if strings.Contains(serviceTemplate, "g.Map") || strings.Contains(serviceTemplate, "g.DB().Ctx(ctx).Model") {
		t.Fatal("generated service must use generated DAO and DO instead of maps or generic table models")
	}
	for _, expected := range []string{`"vogo/internal/dao"`, `"vogo/internal/model/do"`, `"vogo/internal/model"`} {
		if !strings.Contains(serviceTemplate, expected) {
			t.Fatalf("generated service is missing %s", expected)
		}
	}

	apiTemplate := readGeneratorTemplate(t, "../../../hack/cli/tpl/go/api.tpl")
	if strings.Contains(apiTemplate, `path:"/admin/`) {
		t.Fatal("generated API metadata paths must be relative to the registered controller group")
	}
	controllerTemplate := readGeneratorTemplate(t, "../../../hack/cli/tpl/go/controller.tpl")
	if !strings.Contains(controllerTemplate, "RegisterGeneratedRoute") || !strings.Contains(controllerTemplate, "RegisterPermissionRule") {
		t.Fatal("generated controller must register routes and permission rules")
	}
	readGeneratorTemplate(t, "../../../hack/cli/tpl/go/model.tpl")

	frontendAPI := readGeneratorTemplate(t, "../../../hack/cli/tpl/frontend/antd/api.ts.tpl")
	if !strings.Contains(frontendAPI, "id?: string") || strings.Contains(frontendAPI, "ids: number[]") {
		t.Fatal("generated frontend API must preserve int64 identifiers as strings")
	}
	frontendPage := readGeneratorTemplate(t, "../../../hack/cli/tpl/frontend/antd/index.vue.tpl")
	for _, permission := range []string{":add'", ":edit'", ":delete'", ":status'"} {
		if !strings.Contains(frontendPage, permission) {
			t.Fatalf("generated page is missing button permission %s", permission)
		}
	}
}

func TestGeneratorTargetsVogoApplicationOnly(t *testing.T) {
	source, err := os.ReadFile("gen.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, forbidden := range []string{"api/admin/v1", "web-antd\"", `[]string{"antd", "ele", "naive", "tdesign"}`} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("generator still contains obsolete target %q", forbidden)
		}
	}
	if !strings.Contains(text, "web-antd-vogo") {
		t.Fatal("generator must target apps/web-antd-vogo")
	}
}

func TestGeneratorRendersAllApplicationArtifacts(t *testing.T) {
	data, err := generator.BuildTplDataV2(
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
	if len(artifacts) != 7 {
		t.Fatalf("expected 7 generated artifacts, got %d", len(artifacts))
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
	if !strings.Contains(contents["controller.go"], data.ModulePath+":"+data.ShortTable+":list") {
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

func TestGeneratorOptionsAreRequiredByInitializationSQL(t *testing.T) {
	content, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, expected := range []string{
		"options jsonb DEFAULT",
		"::jsonb NOT NULL",
		"CONSTRAINT chk_gen_codes_options CHECK",
		"CONSTRAINT chk_gen_codes_master_columns CHECK",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("generator SQL contract is missing %q", expected)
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
