package devtool

import (
	"database/sql/driver"
	"encoding/json"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"os/exec"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"vogo/internal/library/i18n"
)

var hanCharacter = regexp.MustCompile(`\p{Han}`)

var serviceFieldKey = regexp.MustCompile(`"(gencheck[.]generated[.][a-z0-9_.]+)"`)

var tableNameKeyLiteral = regexp.MustCompile(`relations\.RegisterGeneratedTableName\("[^"]+", "([^"]+)"\)`)

// 生成的接口校验标签按项目约定每条规则都写编码，不写中文原文，编码登记在中英文翻译表里：通用提示（页码、ID、状态、批量上限）
// 复用已登记的编码，字段的必填和长度提示由生成器写进模块的翻译表 internal/library/i18n/locales/<语言>/<模块>.json。
// 这里对生成的模块套用 internal/library/i18n 覆盖测试的规则：引用的编码都已登记、生成的编码都被用到、
// 编码以模块名开头、中英文编码相同、英文里没有中文。防的是生成的接口在英文界面返回中文提示，或接入后覆盖测试失败。
func TestGeneratedValidationUsesRegisteredKeys(t *testing.T) {
	checkGeneratedValidationKeys(t, renderControlsSample(t))
	zh, en := checkGeneratedValidationKeys(t, renderSampleSpecs(t, []driver.Value{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""}))
	for key, want := range map[string][2]string{
		"gencheck.generated.admin_post.name_required": {"名称不能为空", "Name is required."},
		"gencheck.generated.admin_post.name_too_long": {"名称不能超过64个字符", "Name cannot exceed 64 characters."},
	} {
		if zh[key] != want[0] || en[key] != want[1] {
			t.Errorf("%s must read %q / %q, got %q / %q", key, want[0], want[1], zh[key], en[key])
		}
	}
	// 搜索栏的 IN、NOT IN 限条数，文字的每个值限长；区间的起止参数复用已登记的时间格式提示。
	zh, en = checkGeneratedValidationKeys(t, renderQuerySampleSpecs(t, true))
	if zh["gencheck.generated.admin_role.code_too_many"] != "编码最多填写100个值" || en["gencheck.generated.admin_role.code_too_many"] != "Code can contain at most 100 values." {
		t.Errorf("IN must register its count limit, got %q / %q", zh["gencheck.generated.admin_role.code_too_many"], en["gencheck.generated.admin_role.code_too_many"])
	}
	// 引用列的父记录不在时，生成的保存报字段自己的提示。
	zh, en = checkGeneratedValidationKeys(t, renderReferenceSampleSpecs(t))
	if key := "gencheck.generated.admin_user.password_change_request_id_reference_missing"; zh[key] == "" || en[key] != "Password change request id: the referenced record does not exist or has been deleted. Choose another one." {
		t.Errorf("reference columns must register their missing-parent message, got %q / %q", zh[key], en[key])
	}
	// 有引用列的表登记自己在删除被拦的提示里的名称（引用方），中英文都有。
	if key := "gencheck.generated.admin_user.table_name"; zh[key] == "" || en[key] == "" {
		t.Errorf("a table with references must register its name for the dependents message, got %q / %q", zh[key], en[key])
	}
}

// checkGeneratedValidationKeys 对一个生成的模块套用 i18n 覆盖测试的规则，返回生成的中英文翻译表。
func checkGeneratedValidationKeys(t *testing.T, artifacts []renderedGenerationArtifact) (map[string]string, map[string]string) {
	t.Helper()
	contents := map[string]string{}
	for _, artifact := range artifacts {
		contents[artifact.spec.Name] = string(artifact.content)
	}
	catalogs := map[i18n.Lang]map[string]string{}
	for _, lang := range i18n.Languages {
		catalogs[lang] = map[string]string{}
		raw, ok := contents["server/"+string(lang)+"/gencheck.json"]
		if !ok {
			t.Errorf("generation must register the module texts in server/%s/gencheck.json", lang)
			continue
		}
		var messages map[string]string
		if err := json.Unmarshal([]byte(raw), &messages); err != nil {
			t.Fatalf("%s/gencheck.json is not a key to text object: %v", lang, err)
		}
		catalogs[lang] = messages
	}

	used := map[string]bool{}
	// service 中也会直接使用引用、取值和唯一性校验提示。
	// 删除被拦的提示里这张表的名称编码也在 service 的 init 里登记。
	for _, pattern := range []*regexp.Regexp{serviceFieldKey, tableNameKeyLiteral} {
		for _, match := range pattern.FindAllStringSubmatch(contents["service.go"], -1) {
			used[match[1]] = true
		}
	}
	var tags []string
	for name, source := range contents {
		if strings.HasPrefix(name, "api") && strings.HasSuffix(name, ".go") {
			tags = append(tags, goValidationTags(t, source)...)
		}
	}
	if len(tags) == 0 {
		t.Fatal("generated API has no validation tags")
	}
	for _, tag := range tags {
		rules, keys := splitValidationTag(tag)
		if len(keys) != len(rules) {
			t.Errorf("every rule needs its own key, got %q", tag)
		}
		for _, key := range keys {
			if key == "" {
				continue
			} // foreach 没有独立提示
			used[key] = true
			if hanCharacter.MatchString(key) {
				t.Errorf("validation messages must be keys, not Chinese text: %q", tag)
				continue
			}
			for _, lang := range i18n.Languages {
				if _, generated := catalogs[lang][key]; !generated && !i18n.Has(key) {
					t.Errorf("key %s used by %q is registered neither in the generated %s texts nor in the catalog", key, tag, lang)
				}
			}
		}
	}

	zh, en := catalogs[i18n.ZhCN], catalogs[i18n.EnUS]
	if !reflect.DeepEqual(sortedTextKeys(zh), sortedTextKeys(en)) {
		t.Errorf("zh-CN and en-US must register the same keys, got %v and %v", sortedTextKeys(zh), sortedTextKeys(en))
	}
	for key, text := range en {
		if hanCharacter.MatchString(text) {
			t.Errorf("en-US text of %s contains Chinese: %q", key, text)
		}
	}
	for key := range zh {
		if !strings.HasPrefix(key, "gencheck.") {
			t.Errorf("key %s must start with the module domain gencheck.", key)
		}
		if !used[key] {
			t.Errorf("generated key %s is not used by the generated code", key)
		}
	}
	return zh, en
}

// 生成的翻译表放进项目后，i18n 的翻译表一致性测试 TestCatalogFilesAreConsistent（编码以文件名开头、中英文编码和参数相同、
// 文案不为空、英文里没有中文）照样通过：翻译表经 go test -overlay 换进翻译表目录，不写进工作区。覆盖测试的另外两条
// （代码用到的编码都已登记、登记的编码都被用到）运行时读磁盘上的源码，overlay 换不进去，由上面的测试对生成的模块套用。
func TestGeneratedTextsPassTheCatalogConsistencyTest(t *testing.T) {
	if testing.Short() {
		t.Skip("running the i18n catalog test runs go test")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool is not on PATH")
	}
	for _, artifacts := range [][]renderedGenerationArtifact{
		renderSampleSpecs(t, []driver.Value{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""}),
		renderQuerySampleSpecs(t, true),
		renderReferenceSampleSpecs(t),
	} {
		catalogs := 0
		for _, artifact := range artifacts {
			if artifact.spec.Language != "" && !artifact.spec.Web {
				catalogs++
			}
		}
		if catalogs != len(i18n.Languages) {
			t.Fatalf("generation must write a text catalog per language, got %d", catalogs)
		}
		overlayFile, _ := generationOverlay(t, artifacts)
		cmd := exec.Command(goTool, "test", "-overlay", overlayFile, "-count=1", "-run", "^TestCatalogFilesAreConsistent$", "./internal/library/i18n")
		cmd.Dir = generatorServerRoot()
		output, err := cmd.CombinedOutput()
		if err != nil || strings.Contains(string(output), "no tests to run") {
			t.Fatalf("the generated text catalogs fail the i18n catalog test: %v\n%s", err, output)
		}
	}
}

// goValidationTags 返回生成的 Go 源码里全部 v 校验标签。
func goValidationTags(t *testing.T, source string) []string {
	t.Helper()
	file, err := goparser.ParseFile(token.NewFileSet(), "api.go", source, 0)
	if err != nil {
		t.Fatalf("parse generated Go: %v", err)
	}
	var tags []string
	ast.Inspect(file, func(node ast.Node) bool {
		field, ok := node.(*ast.Field)
		if !ok || field.Tag == nil {
			return true
		}
		raw, err := strconv.Unquote(field.Tag.Value)
		if err != nil {
			t.Fatalf("unquote tag %s: %v", field.Tag.Value, err)
		}
		if rules, ok := reflect.StructTag(raw).Lookup("v"); ok {
			tags = append(tags, rules)
		}
		return true
	})
	return tags
}

// splitValidationTag 把 v 标签拆成规则和提示编码，与 i18n 覆盖测试的拆法一致：bail、ci、foreach 是开关，不需要提示，
// 它们在提示里的位置留空（max-length:100|foreach|length:0,64#条数||长度）。
func splitValidationTag(tag string) (rules, keys []string) {
	rulePart, messagePart, hasMessages := strings.Cut(tag, "#")
	for rule := range strings.SplitSeq(rulePart, "|") {
		name, _, _ := strings.Cut(strings.TrimSpace(rule), ":")
		if name != "" && name != "bail" && name != "ci" && name != "foreach" {
			rules = append(rules, rule)
		}
	}
	if hasMessages {
		for key := range strings.SplitSeq(messagePart, "|") {
			if key = strings.TrimSpace(key); key != "" {
				keys = append(keys, key)
			}
		}
	}
	return rules, keys
}

func sortedTextKeys(messages map[string]string) []string {
	keys := make([]string, 0, len(messages))
	for key := range messages {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
