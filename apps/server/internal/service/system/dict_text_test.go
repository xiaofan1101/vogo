package system

import (
	"context"
	"testing"

	"vogo/internal/bizctx"
	"vogo/internal/i18n"
	"vogo/internal/model"
)

// 内置字典标签按查看人语言返回，管理员填写的标签原样返回；缓存里的选项不被改写。
func TestDictOptionsRenderBuiltInLabelsWithoutTouchingTheCache(t *testing.T) {
	cached := map[string][]model.DictOption{"sys_user_gender": {
		{Label: "dict.seed.user_gender.male", Value: "1"},
		{Label: "保密", Value: "9"},
	}}
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	got := localizeDictOptions(english, cached)["sys_user_gender"]
	if got[0].Label != "Male" || got[1].Label != "保密" {
		t.Fatalf("english labels = %+v", got)
	}
	if cached["sys_user_gender"][0].Label != "dict.seed.user_gender.male" {
		t.Fatal("cached options must keep the stored key")
	}
	if zh := localizeDictOptions(context.Background(), cached)["sys_user_gender"][0].Label; zh != "男" {
		t.Fatalf("chinese label = %q", zh)
	}
}
