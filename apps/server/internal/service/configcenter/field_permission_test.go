package configcenter

import (
	"context"
	"testing"
	"vogo/internal/library/fieldpolicy"
)

func TestImportAndSyncCompareReadOnlyValues(t *testing.T) {
	stored := configCenterSyncItem{Key: "timeout", Value: "3000", ValueType: "string", Status: 1, Remark: "existing"}
	ctx := fieldpolicy.With(context.Background(), fieldpolicy.New([]string{"config-center:item.value:readonly"}), "config-center:item")
	next := stored
	next.Remark = "allowed"
	if err := validateConfigItemFieldChange(ctx, configItemSyncFields, next, stored); err != nil {
		t.Fatal(err)
	}
	next.Value = "4000"
	if validateConfigItemFieldChange(ctx, configItemSyncFields, next, stored) == nil {
		t.Fatal("restricted import/sync changed a value")
	}
	if validateConfigItemFieldChange(ctx, configItemSyncFields, next, configCenterSyncItem{}) == nil {
		t.Fatal("restricted import created a value")
	}
}

// 隐藏的值不能按“与原值相同就放行”比较：否则导入或同步的成功与否会告诉操作人猜得对不对。
func TestImportAndSyncDenyHiddenValuesEvenWhenUnchanged(t *testing.T) {
	stored := configCenterSyncItem{Key: "timeout", Value: "3000", ValueType: "string", Status: 1, Remark: "existing"}
	ctx := fieldpolicy.With(context.Background(), fieldpolicy.New([]string{"config-center:item.value:hidden"}), "config-center:item")
	if validateConfigItemFieldChange(ctx, configItemSyncFields, stored, stored) == nil {
		t.Fatal("a hidden value must be denied even when it equals the stored value")
	}
	if ensureConfigItemFieldsVisible(ctx, configItemImportFields) == nil {
		t.Fatal("an import writing a hidden value must be denied before reading any item")
	}
	// 导入不写排序：排序隐藏时导入其余字段不受影响，同步会复制排序而被拒绝。
	sortHidden := fieldpolicy.With(context.Background(), fieldpolicy.New([]string{"config-center:item.sort:hidden"}), "config-center:item")
	if err := ensureConfigItemFieldsVisible(sortHidden, configItemImportFields); err != nil {
		t.Fatalf("an import does not write the sort order: %v", err)
	}
	if err := validateConfigItemFieldChange(sortHidden, configItemImportFields, stored, stored); err != nil {
		t.Fatalf("an import does not write the sort order: %v", err)
	}
	if ensureConfigItemFieldsVisible(sortHidden, configItemSyncFields) == nil {
		t.Fatal("a sync copying a hidden sort order must be denied")
	}
}
