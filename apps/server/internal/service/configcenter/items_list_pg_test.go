package configcenter

import (
	"testing"

	"vogo/internal/model"
)

// 配置项列表分页返回；变更标记只取当前页配置项在当前发布快照里的同名项比较。
func TestItemListPagesAndMarksChangesPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		ctx := fx.keeper
		if _, _, err := New().Publish(ctx, model.ConfigCenterPublishInput{NamespaceId: fx.sourceNamespace, Title: "v1"}); err != nil {
			return err
		}
		if _, err := New().ItemUpdate(ctx, model.ConfigCenterItemUpdateInput{Id: fx.sourcePlainItem, ConfigCenterItemCreateInput: model.ConfigCenterItemCreateInput{NamespaceId: fx.sourceNamespace, Key: "timeout", Value: "5000", ValueType: "string"}}); err != nil {
			return err
		}
		if _, err := New().ItemCreate(ctx, model.ConfigCenterItemCreateInput{NamespaceId: fx.sourceNamespace, Key: "added.key", Value: "1", ValueType: "string"}); err != nil {
			return err
		}

		type row struct{ key, change, value string }
		pages := [][]row{
			{{"added.key", "added", "1"}, {"db.password", "none", maskedSecretValue}},
			{{"timeout", "modified", "5000"}},
		}
		for index, want := range pages {
			items, total, err := New().ItemList(ctx, fx.sourceNamespace, model.ConfigCenterPageInput{Page: index + 1, PageSize: 2})
			if err != nil {
				return err
			}
			if total != 3 {
				t.Errorf("page %d: total = %d, want 3", index+1, total)
			}
			got := make([]row, 0, len(items))
			for _, item := range items {
				got = append(got, row{item.Key, item.ChangeType, item.Value})
			}
			if len(got) != len(want) {
				t.Errorf("page %d: got %v, want %v", index+1, got, want)
				continue
			}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("page %d: got %v, want %v", index+1, got, want)
					break
				}
			}
		}
		return nil
	})
}
