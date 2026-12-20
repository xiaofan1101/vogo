package menu

import (
	"context"
	"regexp"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/test/bizfixture"
)

// 初始化 SQL 写入的每个内置菜单（含批量生成的回收站按钮）的标题都存 menu.seed.<菜单名>、备注也存编码，并登记了中英文；
// 翻译表里也没有初始化数据之外的菜单编码。
func TestBuiltInMenuTitlesCoverTheSeededMenusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		// 夹具在缺少回收站按钮权限时会补 DeletedPermission<ID> 菜单，不属于初始化数据。
		rows, err := tx.GetAll(`SELECT name, title, COALESCE(remark, '') AS remark FROM shared.admin_menu WHERE tenant_id = $1 AND name <> '' AND name NOT LIKE 'DeletedPermission%'`, consts.DefaultTenantId)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			t.Fatal("no seeded menus found")
		}
		used := map[string]bool{}
		han := regexp.MustCompile(`\p{Han}`)
		for _, row := range rows {
			name, title := row["name"].String(), row["title"].String()
			if remark := row["remark"].String(); remark != "" {
				if !i18n.IsSeedKey(remark) {
					t.Errorf("内置菜单 %s 的备注 %q 不是登记过的内置数据编码", name, remark)
				}
				used[remark] = true
			}
			if want := "menu.seed." + name; title != want {
				t.Errorf("内置菜单 %s 的标题存的是 %q，应为 %q", name, title, want)
				continue
			}
			used[title] = true
			if !i18n.IsSeedKey(title) {
				t.Errorf("内置菜单 %s 的标题 %s 没有登记", name, title)
				continue
			}
			if han.MatchString(i18n.Text(i18n.EnUS, title, nil)) {
				t.Errorf("内置菜单 %s 的英文标题里有中文", name)
			}
		}
		for _, key := range i18n.SeedKeys("menu") {
			if !used[key] {
				t.Errorf("翻译表里的 %s 不是初始化数据里的菜单标题或备注", key)
			}
		}
		return nil
	})
}

// 编辑内置菜单、岗位时表单提交的是显示的译文：没改就保留编码，继续按查看人语言显示；改过的按提交的文字存。
func TestEditingBuiltInDataKeepsTheSeedKeyUnlessTheTextChangedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		var menu struct {
			Id         int64  `json:"id"`
			Pid        int64  `json:"pid"`
			Name       string `json:"name"`
			Title      string `json:"title"`
			Path       string `json:"path"`
			Component  string `json:"component"`
			Icon       string `json:"icon"`
			Type       int    `json:"type"`
			AuthCode   string `json:"auth_code"`
			Redirect   string `json:"redirect"`
			HideInMenu bool   `json:"hide_in_menu"`
			AffixTab   bool   `json:"affix_tab"`
			KeepAlive  bool   `json:"keep_alive"`
			Link       string `json:"link"`
			IframeSrc  string `json:"iframe_src"`
			Status     int    `json:"status"`
			Sort       int    `json:"sort"`
			Remark     string `json:"remark"`
		}
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Name: "OnlineKick"}).Scan(&menu); err != nil {
			return err
		}
		editMenu := func(title string) string {
			t.Helper()
			input := &model.MenuUpdateInput{Id: menu.Id, MenuCreateInput: model.MenuCreateInput{Pid: menu.Pid, Name: menu.Name, Title: title, Path: menu.Path, Component: menu.Component, Icon: menu.Icon, Type: menu.Type, AuthCode: menu.AuthCode, Redirect: menu.Redirect, HideInMenu: menu.HideInMenu, AffixTab: menu.AffixTab, KeepAlive: menu.KeepAlive, Link: menu.Link, IframeSrc: menu.IframeSrc, Status: menu.Status, Remark: menu.Remark}}
			if err := New().Update(ctx, input); err != nil {
				t.Fatalf("edit built-in menu: %v", err)
			}
			stored, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Id: menu.Id}).Value("title")
			if err != nil {
				t.Fatal(err)
			}
			return stored.String()
		}
		if got := editMenu(i18n.Text(i18n.EnUS, menu.Title, nil)); got != menu.Title {
			t.Fatalf("unchanged English menu title stored as %q", got)
		}
		if got := editMenu(i18n.Text(i18n.ZhCN, menu.Title, nil)); got != menu.Title {
			t.Fatalf("unchanged Chinese menu title stored as %q", got)
		}
		if got := editMenu("强制下线用户"); got != "强制下线用户" {
			t.Fatalf("changed menu title stored as %q", got)
		}

		post, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{TenantId: tenant, Name: "post.seed.dev"}).One()
		if err != nil {
			return err
		}
		if post.IsEmpty() {
			t.Fatal("built-in post post.seed.dev not found")
		}
		editPost := func(name string) string {
			t.Helper()
			input := &model.PostUpdateInput{Id: post["id"].Int64(), PostCreateInput: model.PostCreateInput{Name: name, Code: post["code"].String(), Status: post["status"].Int(), Sort: new(post["sort"].Int()), Remark: post["remark"].String()}}
			if err := systemorg.NewPostService().Update(ctx, input); err != nil {
				t.Fatalf("edit built-in post: %v", err)
			}
			stored, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{TenantId: tenant, Id: post["id"].Int64()}).Value("name")
			if err != nil {
				t.Fatal(err)
			}
			return stored.String()
		}
		if got := editPost("Developer"); got != "post.seed.dev" {
			t.Fatalf("unchanged post name stored as %q", got)
		}
		if got := editPost("研发工程师"); got != "研发工程师" {
			t.Fatalf("changed post name stored as %q", got)
		}
		return nil
	})
}
