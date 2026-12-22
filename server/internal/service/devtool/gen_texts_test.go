package devtool

import (
	"os"
	"path/filepath"
	"testing"
)

// 生成的字段提示合并进模块已有的翻译表，不整个覆盖：手写的编码、同模块其他表生成的编码原样保留（顺序不变），这张表以前生成、
// 现在不再用到的编码删掉（否则 i18n 覆盖测试报「没有被代码用到」），新编码按字典序插入；写法与现有翻译表一致：两格缩进、
// 不转义 <、>、&，末尾换行。文件不存在时新建，没有要登记的文案时不建空文件。
func TestGeneratedTextsMergeIntoTheModuleCatalog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "member.json")
	existing := "{\n" +
		"  \"member.z_handwritten\": \"手写在前\",\n" +
		"  \"member.a_handwritten\": \"<b>&\",\n" +
		"  \"member.generated.sample.old_required\": \"旧字段不能为空\",\n" +
		"  \"member.generated.sample_item.name_required\": \"别的表\",\n" +
		"  \"member.generated.sample.name_required\": \"旧文案\"\n" +
		"}\n"
	if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	merged, err := mergeGeneratedTexts(path, "member.generated.sample.", map[string]string{
		"member.generated.sample.name_too_long": "名称不能超过64个字符",
		"member.generated.sample.name_required": "名称不能为空",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n" +
		"  \"member.generated.sample.name_required\": \"名称不能为空\",\n" +
		"  \"member.generated.sample.name_too_long\": \"名称不能超过64个字符\",\n" +
		"  \"member.z_handwritten\": \"手写在前\",\n" +
		"  \"member.a_handwritten\": \"<b>&\",\n" +
		"  \"member.generated.sample_item.name_required\": \"别的表\"\n" +
		"}\n"
	if string(merged) != want {
		t.Errorf("merged catalog:\n%s\nwant:\n%s", merged, want)
	}

	created, err := mergeGeneratedTexts(filepath.Join(dir, "absent.json"), "absent.generated.sample.", map[string]string{
		"absent.generated.sample.b_required": "乙",
		"absent.generated.sample.a_required": "甲",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"absent.generated.sample.a_required\": \"甲\",\n  \"absent.generated.sample.b_required\": \"乙\"\n}\n"; string(created) != want {
		t.Errorf("new catalog:\n%s\nwant:\n%s", created, want)
	}
	if empty, err := mergeGeneratedTexts(filepath.Join(dir, "absent.json"), "absent.generated.sample.", nil); err != nil || empty != nil {
		t.Errorf("nothing to register must not create a catalog, got %q, %v", empty, err)
	}
}
