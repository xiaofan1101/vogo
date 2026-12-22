package devtool

import (
	"testing"

	"vogo/internal/library/i18n"
)

// 生成的菜单在页面下登记回收站的查看、恢复、永久删除三个按钮，权限码与回收站接口、页面的回收站入口认的一致，
// 标题按生成人的请求语言写，写法与初始化 SQL 里手写模块的回收站按钮相同。
func TestGeneratedMenuRegistersRecycleBinButtons(t *testing.T) {
	data := genMenuTitleData("示例", "")
	buttons := map[string]generatedMenuButton{}
	for _, button := range generatedMenuButtons(genMenuTitleContext(i18n.ZhCN), data, "示例") {
		buttons[button.Code] = button
	}
	for code, title := range map[string]string{
		"demo:item:deleted:list":    "查询已删除示例",
		"demo:item:deleted:restore": "恢复示例",
		"demo:item:deleted:purge":   "永久删除示例",
	} {
		if buttons[code].Title != title {
			t.Errorf("button %s = %+v, want title %s", code, buttons[code], title)
		}
	}
	english := generatedMenuButtons(genMenuTitleContext(i18n.EnUS), data, "Sample")
	if got := english[len(english)-1]; got.Code != "demo:item:deleted:purge" || got.Title != "Permanently delete Sample" {
		t.Errorf("English purge button = %+v", got)
	}
}
