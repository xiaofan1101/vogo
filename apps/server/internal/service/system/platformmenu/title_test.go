package platformmenu

import (
	"context"
	"testing"

	"vogo/internal/bizctx"
	"vogo/internal/i18n"
)

// 内置菜单按查看人语言显示标题，管理员自己建的菜单显示表里存的标题。
func TestTitleFollowsTheViewerLanguageForBuiltInMenus(t *testing.T) {
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	if got := Title(english, "OperLogManagement", "操作日志"); got != i18n.Text(i18n.EnUS, TitleKeyPrefix+"OperLogManagement", nil) || got == "操作日志" {
		t.Fatalf("built-in menu in English = %q", got)
	}
	if got := Title(context.Background(), "OperLogManagement", "改过的标题"); got != i18n.Text(i18n.ZhCN, TitleKeyPrefix+"OperLogManagement", nil) {
		t.Fatalf("built-in menu in Chinese = %q", got)
	}
	if got := Title(english, "OrderList", "订单列表"); got != "订单列表" {
		t.Fatalf("custom menu = %q", got)
	}
	if got := Title(english, "", "无名菜单"); got != "无名菜单" {
		t.Fatalf("menu without name = %q", got)
	}
}
