package system

import (
	"context"
	"regexp"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/i18n"
	"vogo/internal/service/system/platformmenu"
	"vogo/internal/testutil/bizfixture"
)

// 初始化 SQL 写入的每个内置菜单（含批量生成的回收站按钮）都按菜单名登记了中英文标题，
// 翻译表里也没有初始化数据之外的菜单名；菜单接口按请求语言返回这些标题。
func TestBuiltInMenuTitlesCoverTheSeededMenusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		// 夹具在缺少回收站按钮权限时会补 DeletedPermission<ID> 菜单，不属于初始化数据。
		rows, err := tx.GetAll(`SELECT name FROM shared.admin_menu WHERE tenant_id = $1 AND name <> '' AND name NOT LIKE 'DeletedPermission%'`, consts.DefaultTenantId)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			t.Fatal("no seeded menus found")
		}
		seeded := map[string]bool{}
		han := regexp.MustCompile(`\p{Han}`)
		for _, row := range rows {
			name := row["name"].String()
			seeded[name] = true
			key := platformmenu.TitleKeyPrefix + name
			if !i18n.Has(key) {
				t.Errorf("内置菜单 %s 没有登记标题 %s", name, key)
				continue
			}
			if han.MatchString(i18n.Text(i18n.EnUS, key, nil)) {
				t.Errorf("内置菜单 %s 的英文标题里有中文", name)
			}
		}
		for _, key := range i18n.KeysWithPrefix(platformmenu.TitleKeyPrefix) {
			if name := key[len(platformmenu.TitleKeyPrefix):]; !seeded[name] {
				t.Errorf("翻译表里的 %s 不是初始化数据里的菜单", key)
			}
		}
		return nil
	})
}
