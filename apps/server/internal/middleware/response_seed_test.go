package middleware

import (
	"context"
	"encoding/json"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
)

// 接口返回的内置数据编码（如内置角色名）按请求语言换成译文，用户填写的名称原样返回。
func TestResponseLocalizesSeedKeys(t *testing.T) {
	type role struct {
		Name string `json:"name"`
	}
	data := []role{{Name: "role.seed.superadmin"}, {Name: "财务"}}
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	raw, err := json.Marshal(localizeSeedData(english, data))
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"name":"` + i18n.Text(i18n.EnUS, "role.seed.superadmin", nil) + `"},{"name":"财务"}]`
	if string(raw) != want {
		t.Fatalf("english = %s, want %s", raw, want)
	}
	if raw, _ := json.Marshal(localizeSeedData(context.Background(), data)); string(raw) != `[{"name":"超级管理员"},{"name":"财务"}]` {
		t.Fatalf("chinese = %s", raw)
	}
	if localizeSeedData(english, nil) != nil {
		t.Fatal("nil data must stay nil")
	}
}
