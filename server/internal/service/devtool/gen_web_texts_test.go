package devtool

import (
	"database/sql/driver"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/service/devtool/generator"
)

// webHardCodedText 与前端 locale-completeness 测试的规则一致：汉字、中文标点（、。「」等）和全角符号（（）：，等），
// 英文界面里会原样显示。
var webHardCodedText = regexp.MustCompile(`[\x{3000}-\x{303f}\x{3400}-\x{4dbf}\x{4e00}-\x{9fff}\x{f900}-\x{faff}\x{ff00}-\x{ffef}]+`)

// webStaticKey 取页面里 $t 的静态编码，与前端 locale-completeness 测试的取法一致。
var webStaticKey = regexp.MustCompile(`\$t\(\s*['"]([^'"]+)['"]`)

// webTemplateKey 取模板里直接写出的通用编码：$t('ui.…') 或 vueText "common.…"，不含按表拼出的编码。
var webTemplateKey = regexp.MustCompile(`\$t\('([a-zA-Z][\w.-]*)'|vueText "([a-zA-Z][\w.-]*)"`)

// webComments 是前端 locale-completeness 测试检查写死中文前去掉的部分：样式、HTML 注释、块注释和整行注释。
var webComments = []*regexp.Regexp{
	regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`),
	regexp.MustCompile(`(?s)<!--.*?-->`),
	regexp.MustCompile(`(?s)/\*.*?\*/`),
	regexp.MustCompile(`(?m)^\s*//.*$`),
}

// 生成的列表页和编辑弹窗按前端规则用 $t 显示界面文字，不写死中文：按钮、提示复用前端已有的通用文案（common.*、ui.*），
// 表名和字段名生成到前端语言包 <模块>.json 的 generated.<表> 下。检查的写法与前端 locale-completeness 测试一致：
// 去掉注释后没有汉字和中文标点，$t 的编码在生成的或已有的中英文语言包里都有，生成的中英文编码相同、英文里没有中文、
// 生成的编码都被页面用到。防的是英文界面里显示生成页面写死的中文，或页面引用了语言包里没有的编码。
func TestGeneratedPagesUseTranslatedTexts(t *testing.T) {
	contents := map[string]string{}
	for _, artifact := range renderSampleSpecs(t, []driver.Value{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""}) {
		contents[artifact.spec.Name] = string(artifact.content)
	}
	generated := map[i18n.Lang]map[string]string{}
	existing := map[i18n.Lang]map[string]string{}
	for _, lang := range i18n.Languages {
		generated[lang] = map[string]string{}
		if raw, ok := contents["web/"+string(lang)+"/gencheck.json"]; ok {
			flattenWebCatalog(t, "gencheck", []byte(raw), generated[lang])
		} else {
			t.Errorf("generation must register the page texts in the frontend catalog %s/gencheck.json", lang)
		}
		existing[lang] = existingWebCatalog(t, lang)
	}

	used := map[string]bool{}
	for _, name := range []string{"index.vue", "edit.vue"} {
		page := contents[name]
		stripped := page
		for _, comment := range webComments {
			stripped = comment.ReplaceAllString(stripped, "")
		}
		if found := webHardCodedText.FindAllString(stripped, -1); len(found) > 0 {
			t.Errorf("%s hard-codes Chinese text %q:\n%s", name, found, page)
		}
		matches := webStaticKey.FindAllStringSubmatch(page, -1)
		if len(matches) == 0 {
			t.Errorf("%s shows no translated text:\n%s", name, page)
		}
		for _, match := range matches {
			key := match[1]
			used[key] = true
			for _, lang := range i18n.Languages {
				if _, ok := generated[lang][key]; ok {
					continue
				}
				if _, ok := existing[lang][key]; !ok {
					t.Errorf("%s uses %s, which neither the generated nor the existing %s catalogs define", name, key, lang)
				}
			}
		}
	}

	// 样例只走到部分表单组件的分支：模板里直接写出的通用编码（各分支的选择、上传提示等）也都要在中英文语言包里。
	for _, name := range []string{"tpl/frontend/index.vue.tpl", "tpl/frontend/edit.vue.tpl"} {
		template := readGeneratorTemplate(t, name)
		for _, match := range webTemplateKey.FindAllStringSubmatch(template, -1) {
			key := match[1] + match[2]
			for _, lang := range i18n.Languages {
				if _, ok := existing[lang][key]; !ok {
					t.Errorf("%s uses %s, which the existing %s catalogs do not define", name, key, lang)
				}
			}
		}
	}

	zh, en := generated[i18n.ZhCN], generated[i18n.EnUS]
	if !reflect.DeepEqual(sortedTextKeys(zh), sortedTextKeys(en)) {
		t.Errorf("zh-CN and en-US must register the same page texts, got %v and %v", sortedTextKeys(zh), sortedTextKeys(en))
	}
	for key, text := range en {
		if webHardCodedText.MatchString(text) {
			t.Errorf("en-US text of %s contains Chinese: %q", key, text)
		}
	}
	for key, text := range zh {
		if strings.TrimSpace(text) == "" || strings.TrimSpace(en[key]) == "" {
			t.Errorf("page text %s must not be empty, got %q / %q", key, text, en[key])
		}
		if !used[key] {
			t.Errorf("generated page text %s is not used by the generated pages", key)
		}
	}
	for key, want := range map[string][2]string{
		"gencheck.generated.admin_post.title":         {"示例管理", "Admin post"},
		"gencheck.generated.admin_post.fields.name":   {"名称", "Name"},
		"gencheck.generated.admin_post.fields.remark": {"备注", "Remark"},
	} {
		if zh[key] != want[0] || en[key] != want[1] {
			t.Errorf("%s must read %q / %q, got %q / %q", key, want[0], want[1], zh[key], en[key])
		}
	}
}

// 页面文字合并进模块已有的前端语言包，不整个覆盖：手写的键、同模块其他表生成的键原样保留（顺序不变），这张表以前生成的
// generated.<表> 整组换掉，新键按字典序插入；写法与现有语言包一致：两格缩进、对象逐键换行、不转义 <、>、&，末尾换行。
// 文件不存在时新建，没有要登记的文字时不建空文件；generated 已被手写成文字时报错，不覆盖。
func TestGeneratedWebTextsMergeIntoTheModuleCatalog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "member.json")
	existing := "{\n" +
		"  \"texts\": {\n" +
		"    \"z\": \"手写在前\",\n" +
		"    \"a\": \"<b>&\"\n" +
		"  },\n" +
		"  \"generated\": {\n" +
		"    \"sample_item\": {\n" +
		"      \"title\": \"别的表\"\n" +
		"    },\n" +
		"    \"sample\": {\n" +
		"      \"fields\": {\n" +
		"        \"old\": \"旧字段\"\n" +
		"      },\n" +
		"      \"title\": \"旧标题\"\n" +
		"    }\n" +
		"  },\n" +
		"  \"after\": \"末尾\"\n" +
		"}\n"
	if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	merged, err := mergeGeneratedWebTexts(path, "generated.sample", map[string]string{
		"generated.sample.title":       "示例",
		"generated.sample.fields.name": "名称",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n" +
		"  \"texts\": {\n" +
		"    \"z\": \"手写在前\",\n" +
		"    \"a\": \"<b>&\"\n" +
		"  },\n" +
		"  \"generated\": {\n" +
		"    \"sample\": {\n" +
		"      \"fields\": {\n" +
		"        \"name\": \"名称\"\n" +
		"      },\n" +
		"      \"title\": \"示例\"\n" +
		"    },\n" +
		"    \"sample_item\": {\n" +
		"      \"title\": \"别的表\"\n" +
		"    }\n" +
		"  },\n" +
		"  \"after\": \"末尾\"\n" +
		"}\n"
	if string(merged) != want {
		t.Errorf("merged catalog:\n%s\nwant:\n%s", merged, want)
	}

	created, err := mergeGeneratedWebTexts(filepath.Join(dir, "absent.json"), "generated.sample", map[string]string{
		"generated.sample.title":    "示例",
		"generated.sample.fields.b": "乙",
		"generated.sample.fields.a": "甲",
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCreated := "{\n  \"generated\": {\n    \"sample\": {\n      \"fields\": {\n        \"a\": \"甲\",\n        \"b\": \"乙\"\n      },\n" +
		"      \"title\": \"示例\"\n    }\n  }\n}\n"
	if string(created) != wantCreated {
		t.Errorf("new catalog:\n%s\nwant:\n%s", created, wantCreated)
	}
	if empty, err := mergeGeneratedWebTexts(filepath.Join(dir, "absent.json"), "generated.sample", nil); err != nil || empty != nil {
		t.Errorf("nothing to register must not create a catalog, got %q, %v", empty, err)
	}

	conflicting := filepath.Join(dir, "conflict.json")
	if err := os.WriteFile(conflicting, []byte("{\n  \"generated\": \"手写\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mergeGeneratedWebTexts(conflicting, "generated.sample", map[string]string{"generated.sample.title": "示例"}); err == nil {
		t.Error("a handwritten text at generated must not be overwritten")
	}
}

// 合并时原样写回没有改动的部分：读出再写出现有的每个前端语言包，内容不变。防的是生成一张表时把整份语言包的写法改掉
// （缩进、键序、转义、末尾换行），让 oxfmt 检查失败或产生无关的改动。
func TestWebCatalogEncodingKeepsExistingFilesUnchanged(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(generatorWebLocaleRoot(generatorServerRoot()), "*", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no frontend catalogs found: %v", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		members, err := readJSONMembers(raw)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if encoded := encodeJSONMembers(members); string(encoded) != string(raw) {
			t.Errorf("%s changes when written back:\n%s", file, encoded)
		}
	}
}

// 字段说明、表注释是用户填写的，可能带 vue-i18n 的特殊字符（@ 开始链接、| 分隔复数，{ } $ 已在保存时拒绝）：
// 写进前端语言包时按字面插值 {'@'} 写，否则构建时预编译报错，页面上也显示不对。
func TestGeneratedWebTextsEscapeMessageSyntax(t *testing.T) {
	data, err := generator.BuildTplData("admin_sample", "system", "示例@管理", "shared", consts.GenTypeCrud, `{"autoOps":[]}`,
		`[{"name":"id","goName":"Id","goType":"int64","tsName":"id","tsType":"string","isPrimary":true,"dc":"ID"},
		  {"name":"email","goName":"Email","goType":"string","tsName":"email","tsType":"string","isEdit":true,"formMode":"Input","dc":"Mail@home|work"}]`)
	if err != nil {
		t.Fatal(err)
	}
	texts := generator.WebTexts(data)
	for key, want := range map[string][2]string{
		"generated.admin_sample.title":        {"示例{'@'}管理", "Admin sample"},
		"generated.admin_sample.fields.email": {"Mail{'@'}home{'|'}work", "Mail{'@'}home{'|'}work"},
	} {
		if zh, en := texts[i18n.ZhCN][key], texts[i18n.EnUS][key]; zh != want[0] || en != want[1] {
			t.Errorf("%s must read %q / %q, got %q / %q", key, want[0], want[1], zh, en)
		}
	}
}

// 生成时只有中文（表注释、字段说明）和英文（由表名、列名推出）两个来源：繁中界面用中文，其他语言先用英文，由人工补译。
func TestGeneratedTextsFillOtherLanguagesFromChineseOrEnglish(t *testing.T) {
	data, err := generator.BuildTplData("admin_sample", "system", "示例管理", "shared", consts.GenTypeCrud, `{"autoOps":[]}`,
		`[{"name":"id","goName":"Id","goType":"int64","tsName":"id","tsType":"string","isPrimary":true,"dc":"ID"},
		  {"name":"title","goName":"Title","goType":"string","tsName":"title","tsType":"string","isEdit":true,"isRequired":true,"formMode":"Input","dc":"标题"}]`)
	if err != nil {
		t.Fatal(err)
	}
	for name, texts := range map[string]map[i18n.Lang]map[string]string{
		"web": generator.WebTexts(data), "server": generator.FieldTexts(data),
	} {
		if len(texts[i18n.ZhCN]) == 0 {
			t.Fatalf("%s texts must not be empty", name)
		}
		for _, lang := range i18n.Languages {
			want := texts[i18n.EnUS]
			if i18n.IsChinese(lang) {
				want = texts[i18n.ZhCN]
			}
			if !maps.Equal(texts[lang], want) {
				t.Errorf("%s texts in %s = %v, want %v", name, lang, texts[lang], want)
			}
		}
	}
}

// flattenWebCatalog 把前端语言包展开成「<命名空间>.<路径> → 文字」，与前端按文件名加命名空间的加载方式一致。
func flattenWebCatalog(t *testing.T, namespace string, raw []byte, into map[string]string) {
	t.Helper()
	members, err := readJSONMembers(raw)
	if err != nil {
		t.Fatalf("%s.json is not a JSON object: %v", namespace, err)
	}
	var walk func(prefix string, members []jsonMember)
	walk = func(prefix string, members []jsonMember) {
		for _, member := range members {
			if member.isObject {
				walk(prefix+member.key+".", member.members)
				continue
			}
			var text string
			if err := json.Unmarshal(member.raw, &text); err != nil {
				t.Fatalf("%s%s is not a string: %v", prefix, member.key, err)
			}
			into[prefix+member.key] = text
		}
	}
	walk(namespace+".", members)
}

// existingWebCatalog 读出前端应用和共享包里某种语言的全部文字。
func existingWebCatalog(t *testing.T, lang i18n.Lang) map[string]string {
	t.Helper()
	result := map[string]string{}
	roots := []string{
		filepath.Join(generatorWebLocaleRoot(generatorServerRoot()), string(lang)),
		filepath.Join(generatorServerRoot(), "..", "web", "packages", "locales", "src", "langs", string(lang)),
	}
	for _, root := range roots {
		files, err := filepath.Glob(filepath.Join(root, "*.json"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no catalogs under %s: %v", root, err)
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			flattenWebCatalog(t, strings.TrimSuffix(filepath.Base(file), ".json"), raw, result)
		}
	}
	return result
}
