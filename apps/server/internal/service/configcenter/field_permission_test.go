package configcenter

import (
	"context"
	"testing"
	"vogo/internal/fieldpolicy"
)

func TestImportAndSyncCompareRestrictedValues(t *testing.T) {
	stored := configCenterSyncItem{Key: "timeout", Value: "3000", ValueType: "string", Status: 1, Remark: "existing"}
	for _, mode := range []string{"readonly", "hidden"} {
		ctx := fieldpolicy.With(context.Background(), fieldpolicy.New([]string{"config-center:item.value:" + mode}), "config-center:item")
		next := stored
		next.Remark = "allowed"
		if err := validateConfigItemFieldChange(ctx, next, stored); err != nil {
			t.Fatal(err)
		}
		next.Value = "4000"
		if validateConfigItemFieldChange(ctx, next, stored) == nil {
			t.Fatal("restricted import/sync changed a value")
		}
		if validateConfigItemFieldChange(ctx, next, configCenterSyncItem{}) == nil {
			t.Fatal("restricted import created a value")
		}
	}
}
