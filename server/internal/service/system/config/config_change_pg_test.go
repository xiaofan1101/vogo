package config

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/model"
)

func optionalValue(value *string) string {
	if value == nil {
		return "<nil>"
	}
	return *value
}

// 保存配置时记录实际变化的新旧值：首次自定义没有旧值，恢复默认没有新值，值未变不记录。
func TestConfigChangesRecordOldAndNewValuesPostgres(t *testing.T) {
	ctx, tenantID := tenantConfigContext(t)
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config_change WHERE tenant_id=$1", tenantID)
	})
	const key = "security.login.maxFailedAttempts"
	for _, input := range []model.ConfigUpdateInput{
		{Values: map[string]string{key: "3"}},
		{Values: map[string]string{key: "3"}},
		{Values: map[string]string{key: "4"}},
		{Reset: []string{key}},
	} {
		if err := New().UpdateSettings(ctx, input); err != nil {
			t.Fatal(err)
		}
	}
	output, err := New().changes(ctx, LoginPolicyPage, model.ConfigChangeListInput{Key: key, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if output.Total != 3 || len(output.Items) != 3 {
		t.Fatalf("only real changes are recorded, got %+v", output)
	}
	want := [][2]string{{"4", "<nil>"}, {"3", "4"}, {"<nil>", "3"}}
	for index, item := range output.Items {
		got := [2]string{optionalValue(item.OldValue), optionalValue(item.NewValue)}
		if got != want[index] || item.Name == "" || item.CreatedBy == 0 || item.CreatedAt == nil {
			t.Fatalf("change %d must record old/new values and who changed it, got %+v (%v)", index, item, got)
		}
	}
}
