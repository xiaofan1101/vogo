package devtool

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// generatedListGoldenDir 是生成的列表页的 golden 文件：前端测试 views/dev/gen/__tests__/generated-list-page.test.ts
// 挂载它，断言搜索、更多筛选、分页和批量操作发出的请求参数，前端类型检查也覆盖它。放在 __tests__ 里，不进路由表、
// 不进页面约定检查和语言包检查。目录里的 complete-list-filter-fields.ts 是手写的测试垫片，不由这里生成。
func generatedListGoldenDir() string {
	return filepath.Join(generatorServerRoot(), "..", "web-antd-vogo", "src", "views", "dev", "gen", "__tests__", "generated-list")
}

// generatedListGoldenImports 是 golden 与生成结果仅有的差别，两处引用换成 golden 目录里的文件：
//   - 接口文件：生成模块的 src/api/gencheck 不存在，前端解析不到，换成同目录的 ./api（生成的 api.ts）；
//   - 「更多筛选」字段：真实的 completeListFilterFields 只接受 listfilter 目录里已有的资源键，gencheck:admin-role 只在执行
//     生成时才合并进目录，类型检查通不过，换成同目录的测试垫片 ./complete-list-filter-fields。
var generatedListGoldenImports = strings.NewReplacer(
	"'#/api/gencheck/admin_role'", "'./api'",
	"'#/utils/complete-list-filter-fields'", "'./complete-list-filter-fields'",
)

// 生成的列表页（查询示例：每一类查询，见 renderQuerySampleSpecs）写成 golden 文件，前端测试挂载它，模板改了 golden 却没跟上
// 就失败。比较时忽略空白和多余的末尾逗号：提交时 lefthook 用 oxfmt 格式化前端文件，只改换行和逗号。模板改了以后运行
// VOGO_UPDATE_GOLDEN=1 go test ./internal/service/devtool -run TestGeneratedListPageGoldenIsCurrent 重写，再提交。
func TestGeneratedListPageGoldenIsCurrent(t *testing.T) {
	update := os.Getenv("VOGO_UPDATE_GOLDEN") == "1"
	want := map[string]string{}
	for _, artifact := range renderQuerySampleSpecs(t, true) {
		name := map[string]string{"api.ts": "api.ts", "index.vue": "index.vue", "edit.vue": "edit.vue"}[artifact.spec.Name]
		if name != "" {
			want[name] = generatedListGoldenImports.Replace(string(artifact.content))
		}
	}
	if len(want) != 3 {
		t.Fatalf("the sample must render api.ts, index.vue and edit.vue, got %v", len(want))
	}
	for name, content := range want {
		path := filepath.Join(generatedListGoldenDir(), name)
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
