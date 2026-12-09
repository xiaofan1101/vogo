package relations

import (
	"testing"

	"vogo/internal/library/i18n"
)

// 删除被拦的提示列出引用方的名称，不显示表名：引用关系里的每张子表都要有中英文名称，漏了会显示成「其他数据」。
func TestReferencingTablesHaveDisplayNames(t *testing.T) {
	for _, relation := range TenantOrphanRelations() {
		key, ok := referenceTableNames[relation.ChildTable]
		if !ok {
			t.Errorf("%s 引用了 %s，但没在 referenceTableNames 登记名称", relation.ChildTable, relation.ParentTable)
			continue
		}
		for _, lang := range i18n.Languages {
			if i18n.Text(lang, key, nil) == key {
				t.Errorf("%s 的名称编码 %s 没有 %s 文案", relation.ChildTable, key, lang)
			}
		}
	}
	if got := i18n.Text(i18n.EnUS, unnamedReferenceTable, nil); got == unnamedReferenceTable {
		t.Errorf("%s has no English text", unnamedReferenceTable)
	}
}

// 生成的模块登记自己的表名称；只接受已登记的租户表，不改手写模块已有的名称。这里借用没有名称的租户表 sys_log 演示，结束后还原。
func TestGeneratedTableNamesDoNotReplaceHandwrittenNames(t *testing.T) {
	if _, registered := referenceTableNames["sys_log"]; registered {
		t.Fatal("sys_log must not have a registered name for this test")
	}
	t.Cleanup(func() { delete(referenceTableNames, "sys_log") })
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("a table outside the tenant whitelist was named")
			}
		}()
		RegisterGeneratedTableName("demo_unregistered_table", "demo.generated.table.table_name")
	}()
	if got := referenceTableName("sys_log").Key; got != unnamedReferenceTable {
		t.Fatalf("an unnamed table must render as %s, got %s", unnamedReferenceTable, got)
	}
	RegisterGeneratedTableName("sys_log", "demo.generated.log.table_name")
	RegisterGeneratedTableName("cms_article", "demo.generated.article.table_name")
	if got := referenceTableName("sys_log").Key; got != "demo.generated.log.table_name" {
		t.Fatalf("generated name = %s", got)
	}
	if got := referenceTableName("cms_article").Key; got != "relations.tables.cms_article" {
		t.Fatalf("a generated module replaced the hand-written name: %s", got)
	}
}
