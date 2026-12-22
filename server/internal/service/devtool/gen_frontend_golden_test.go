package devtool

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"vogo/internal/library/i18n"
)

// generatedListGoldenDir 是生成的列表页的 golden 文件：前端测试 views/dev/gen/__tests__/generated-list-page.test.ts
// 挂载它，断言搜索、更多筛选、分页和批量操作发出的请求参数，前端类型检查也覆盖它。放在 __tests__ 里，不进路由表、
// 不进页面约定检查和语言包检查。目录里的 complete-list-filter-fields.ts 是手写的测试垫片，不由这里生成。
func generatedListGoldenDir() string {
	return filepath.Join(generatorServerRoot(), "..", "web", "apps", "web-antd-vogo", "src", "views", "dev", "gen", "__tests__", "generated-list")
}

// golden 保留生成结果，只替换两处测试环境不存在的引用：
//   - 接口文件：生成模块的 src/api/gencheck 不存在，前端解析不到，换成同目录的 ./api（生成的 api.ts）；
//   - 「更多筛选」字段：真实的 completeListFilterFields 只接受 listfilter 目录里已有的资源键，生成资源只在执行
//     生成时才合并进目录，类型检查通不过，换成 generated-list 中的测试垫片 complete-list-filter-fields。
var generatedListGoldenAPI = regexp.MustCompile(`'#/api/gencheck/[a-z0-9_]+'`)

// 查询、全控件、树形表的三个样例都会实际挂载并参与前端类型检查。模板改了 golden 却没跟上
// 就失败。比较时忽略空白和多余的末尾逗号：提交时 lefthook 用 oxfmt 格式化前端文件，只改换行和逗号。模板改了以后运行
// VOGO_UPDATE_GOLDEN=1 go test ./internal/service/devtool -run TestGeneratedListPageGoldenIsCurrent 重写，再提交。
func TestGeneratedListPageGoldenIsCurrent(t *testing.T) {
	t.Run("query", func(t *testing.T) { checkFrontendSample(t, "generated-list", renderQuerySampleSpecs(t, true)) })
	t.Run("controls", func(t *testing.T) { checkFrontendSample(t, "generated-controls", renderControlsSample(t)) })
	t.Run("tree", func(t *testing.T) { checkFrontendSample(t, "generated-tree", renderTreeSample(t)) })
}

func checkFrontendSample(t *testing.T, sample string, artifacts []renderedGenerationArtifact) {
	t.Helper()
	update := os.Getenv("VOGO_UPDATE_GOLDEN") == "1"
	filters := "'./complete-list-filter-fields'"
	if sample != "generated-list" {
		filters = "'../generated-list/complete-list-filter-fields'"
	}
	want := map[string]string{}
	for _, artifact := range artifacts {
		name := map[string]string{"api.ts": "api.ts", "index.vue": "index.vue", "edit.vue": "edit.vue"}[artifact.spec.Name]
		if name != "" {
			want[name] = strings.ReplaceAll(generatedListGoldenAPI.ReplaceAllString(string(artifact.content), "'./api'"), "'#/utils/complete-list-filter-fields'", filters)
		}
	}
	if len(want) != 3 {
		t.Fatalf("the sample must render api.ts, index.vue and edit.vue, got %v", len(want))
	}
	for name, content := range want {
		path := filepath.Join(generatedListGoldenDir(), "..", sample, name)
		if update {
			mustMkdir(t, filepath.Dir(path))
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		committed, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("missing golden %s; run VOGO_UPDATE_GOLDEN=1 go test ./internal/service/devtool -run %s: %v", name, t.Name(), err)
		}
		if normalizeFrontendSource(string(committed)) != normalizeFrontendSource(content) {
			t.Errorf("golden %s is stale; run VOGO_UPDATE_GOLDEN=1 go test ./internal/service/devtool -run %s and commit it", name, t.Name())
		}
	}
}

var (
	frontendImport        = regexp.MustCompile(`(?s)import\s[^;]*?from\s*'[^']*';|import\s*'[^']*';`)
	frontendWhitespace    = regexp.MustCompile(`\s+`)
	frontendTrailingComma = regexp.MustCompile(`,([)\]}>])`)
)

// normalizeFrontendSource 把提交时格式化工具会改的写法抹平再比较：oxfmt 改换行、缩进和末尾逗号，eslint 按分组重排
// import（换成 ./api 的那一行会挪到别名导入后面）。import 语句排序后放在前面，其余去掉空白和紧挨着右括号的逗号。
func normalizeFrontendSource(source string) string {
	compact := func(text string) string {
		return frontendTrailingComma.ReplaceAllString(frontendWhitespace.ReplaceAllString(text, ""), "$1")
	}
	imports := frontendImport.FindAllString(source, -1)
	for index, statement := range imports {
		imports[index] = compact(statement)
	}
	slices.Sort(imports)
	return strings.Join(imports, "") + compact(frontendImport.ReplaceAllString(source, ""))
}

// 以实际生成的语言包复核占位符、表单规则和所有控件引用的通用文案。
func TestControlSampleWebTranslations(t *testing.T) {
	samples := renderControlsSample(t)
	catalogs := map[i18n.Lang]map[string]string{}
	for _, lang := range i18n.Languages {
		texts := existingWebCatalog(t, lang)
		for _, artifact := range samples {
			if artifact.spec.Name == "web/"+string(lang)+"/gencheck.json" {
				flattenWebCatalog(t, "gencheck", artifact.content, texts)
			}
		}
		catalogs[lang] = texts
	}
	for _, artifact := range samples {
		if !strings.HasSuffix(artifact.spec.Name, ".vue") {
			continue
		}
		for _, match := range webStaticKey.FindAllStringSubmatch(string(artifact.content), -1) {
			for lang, texts := range catalogs {
				if strings.TrimSpace(texts[match[1]]) == "" {
					t.Errorf("%s has no %s translation for %s", artifact.spec.Name, lang, match[1])
				}
			}
		}
	}
	const placeholder = "gencheck.generated.gen_control_matrix.placeholders.name"
	if catalogs[i18n.ZhCN][placeholder] != "请输入名称" || webHardCodedText.MatchString(catalogs[i18n.EnUS][placeholder]) {
		t.Errorf("placeholder translations: %q / %q", catalogs[i18n.ZhCN][placeholder], catalogs[i18n.EnUS][placeholder])
	}
}
