package relations

import "testing"

// 代码生成的模块按生成配置登记引用列：登记后与手写的引用一样进入删除前引用检查、回收站恢复和孤儿巡检用的同一份元数据，
// 是强关系（父表支持软删除时要求父记录有效）。不能改掉已有的登记（手写的或别的生成模块的），同一父表重复登记不变；
// 子表必须是已登记的租户表，列名、表名必须是合法标识符。这里借用没有引用登记的租户表 sys_log 演示，结束后还原。
func TestGeneratedReferencesJoinTheSharedMetadata(t *testing.T) {
	if _, registered := TenantRestoreReferenceColumns["sys_log"]; registered {
		t.Fatal("sys_log must not have registered references for this test")
	}
	t.Cleanup(func() {
		delete(TenantRestoreReferenceColumns, "sys_log")
		delete(generatedArrayReferences, "sys_log.target_ids")
		delete(generatedArrayReferences, "sys_log.parent_id")
	})
	mustPanic := func(name string, register func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s was registered", name)
			}
		}()
		register()
	}
	mustPanic("a reference from a table outside the tenant whitelist", func() {
		RegisterGeneratedReference("demo_unregistered_table", "post_id", "admin_post")
	})
	mustPanic("an invalid column name", func() { RegisterGeneratedReference("sys_log", "post_id;", "admin_post") })
	mustPanic("an invalid parent table", func() { RegisterGeneratedReference("sys_log", "post_id", "admin post") })

	RegisterGeneratedReference("sys_log", "post_id", "admin_post")
	RegisterGeneratedReference("sys_log", "post_id", "admin_post")
	if got := TenantRestoreReferenceColumns["sys_log"]; len(got) != 1 || got["post_id"] != "admin_post" {
		t.Fatalf("registered references = %v", got)
	}
	found := false
	for _, relation := range TenantOrphanRelations() {
		if relation.ChildTable == "sys_log" && relation.ChildColumn == "post_id" {
			found = relation.ParentTable == "admin_post" && relation.ParentMustBeActive && !relation.ChildSoftDelete
		}
	}
	if !found {
		t.Fatal("a generated reference must be a strong orphan relation to its parent")
	}

	RegisterGeneratedArrayReference("sys_log", "target_ids", "admin_post")
	RegisterGeneratedArrayReference("sys_log", "target_ids", "admin_post")
	if !IsArrayReference("sys_log", "target_ids") {
		t.Fatal("expected registered jsonb array")
	}
	RegisterGeneratedArrayReference("sys_log", "parent_id", "sys_log")
	if ReferenceParentColumn("sys_log") != "" {
		t.Fatal("self-referencing arrays are not tree parent IDs")
	}
	mustPanic("switch array to scalar", func() { RegisterGeneratedReference("sys_log", "target_ids", "admin_post") })
	mustPanic("switch scalar to array", func() { RegisterGeneratedArrayReference("sys_log", "post_id", "admin_post") })
	mustPanic("a different parent for a generated reference", func() { RegisterGeneratedReference("sys_log", "post_id", "admin_role") })
	mustPanic("a different parent for a hand-written reference", func() { RegisterGeneratedReference("cms_article", "category_id", "admin_post") })
	if TenantRestoreReferenceColumns["sys_log"]["post_id"] != "admin_post" || TenantRestoreReferenceColumns["cms_article"]["category_id"] != "cms_category" {
		t.Fatal("a rejected registration changed the registered parent")
	}
}

func TestConfiguredTreeParentOverridesOtherSelfReferences(t *testing.T) {
	const table = "sys_log"
	t.Cleanup(func() { delete(TenantRestoreReferenceColumns, table); delete(generatedTreeParents, table) })
	RegisterGeneratedReference(table, "pid", table)
	RegisterGeneratedReference(table, "parent_id", table)
	RegisterGeneratedTreeParent(table, "parent_id")
	if got := ReferenceParentColumn(table); got != "parent_id" {
		t.Fatalf("selected parent_id, got %s", got)
	}
}
