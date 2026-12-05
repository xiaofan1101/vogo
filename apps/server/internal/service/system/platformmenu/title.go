package platformmenu

import (
	"context"

	"vogo/internal/i18n"
)

// TitleKeyPrefix 是内置菜单标题的翻译编码前缀：menu.titles.<菜单名>，登记在翻译表 menu.json。
const TitleKeyPrefix = "menu.titles."

// Title 按请求语言返回菜单标题：内置菜单（翻译表里登记了菜单名）用译文，管理员自己建的菜单用表里存的标题。
func Title(ctx context.Context, name, stored string) string {
	if name == "" {
		return stored
	}
	if key := TitleKeyPrefix + name; i18n.Has(key) {
		return i18n.T(ctx, key, nil)
	}
	return stored
}
