package devtool

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/library/i18n"
	"vogo/internal/service/devtool/generator"
)

// admin_menu.name 和 admin_menu.title 都是 varchar(64)，PostgreSQL 按字符计。
const (
	adminMenuNameMaxChars  = 64
	adminMenuTitleMaxChars = 64
)

// generatedMenuButton 是生成页面下登记的一个按钮权限。
type generatedMenuButton struct {
	Name  string
	Title string
	Code  string
	Sort  int
}

// generatedMenuName 返回页面菜单的 admin_menu.name：实体名加 Management。
func generatedMenuName(data generator.TplData) string {
	return data.EntityName + "Management"
}

// generatedMenuTitle 返回页面菜单的 admin_menu.title：生成选项里填的菜单名称，没填时用表注释，再没有用实体名。
func generatedMenuTitle(data generator.TplData) string {
	menuOptions, _ := data.Options["menu"].(map[string]interface{})
	if title := strings.TrimSpace(gconv.String(menuOptions["name"])); title != "" {
		return title
	}
	if data.Comment != "" {
		return data.Comment
	}
	return data.EntityName
}

// generatedMenuButtons 返回页面下的按钮权限。按钮名是写进菜单的数据：按生成人的请求语言生成，之后可以在菜单管理里修改，
// 读出不再翻译。
func generatedMenuButtons(ctx context.Context, data generator.TplData, title string) []generatedMenuButton {
	button := func(suffix, titleKey, action string, sort int) generatedMenuButton {
		return generatedMenuButton{
			Name:  data.EntityName + suffix,
			Title: i18n.T(ctx, titleKey, i18n.Params{"title": title}),
			Code:  data.Resource + ":" + action,
			Sort:  sort,
		}
	}
	// 改状态是编辑的一种，用编辑按钮的权限码，不单独登记按钮。回收站的查看、恢复、永久删除三个按钮与初始化 SQL 给手写模块
	// 登记的回收站按钮一样：同在页面下、排在业务按钮之后，权限码 <资源>:deleted:<动作>。
	return []generatedMenuButton{
		button("List", "devtool.menu_button_list", "list", 0),
		button("Add", "devtool.menu_button_add", "add", 1),
		button("Edit", "devtool.menu_button_edit", "edit", 2),
		button("Delete", "devtool.menu_button_delete", "delete", 3),
		button("DeletedList", "devtool.menu_button_deleted_list", "deleted:list", 91),
		button("DeletedRestore", "devtool.menu_button_deleted_restore", "deleted:restore", 92),
		button("DeletedPurge", "devtool.menu_button_deleted_purge", "deleted:purge", 93),
	}
}

// validateGeneratedMenu 确认生成的页面菜单和按钮放得进 admin_menu；保存配置和生成代码（写文件、登记菜单之前）都要检查。
func validateGeneratedMenu(ctx context.Context, data generator.TplData) error {
	if err := validateGeneratedMenuNames(ctx, data); err != nil {
		return err
	}
	return validateGeneratedMenuTitles(ctx, data)
}

// validateGeneratedMenuNames 确认页面菜单和每个按钮的 admin_menu.name 都放得进 64 个字符。名字由实体名加固定后缀拼成，
// 实体名来自表名，超长时报出实体名（表名去掉下划线）最多能有几个字符。
func validateGeneratedMenuNames(ctx context.Context, data generator.TplData) error {
	longestName := generatedMenuName(data)
	for _, button := range generatedMenuButtons(ctx, data, generatedMenuTitle(data)) {
		if utf8.RuneCountInString(button.Name) > utf8.RuneCountInString(longestName) {
			longestName = button.Name
		}
	}
	longest := utf8.RuneCountInString(longestName)
	if longest <= adminMenuNameMaxChars {
		return nil
	}
	return newGenParamError("devtool.menu_name_too_long", i18n.Params{
		"name":  longestName,
		"max":   adminMenuNameMaxChars - (longest - utf8.RuneCountInString(data.EntityName)),
		"limit": adminMenuNameMaxChars,
	})
}

// validateGeneratedMenuTitles 确认页面菜单标题和按请求语言生成的每个按钮标题都放得进 admin_menu.title，
// 超长时报出生成配置里的菜单名称最多能写几个字符。
func validateGeneratedMenuTitles(ctx context.Context, data generator.TplData) error {
	title := generatedMenuTitle(data)
	titleChars := utf8.RuneCountInString(title)
	longest := titleChars
	for _, button := range generatedMenuButtons(ctx, data, title) {
		longest = max(longest, utf8.RuneCountInString(button.Title))
	}
	if longest <= adminMenuTitleMaxChars {
		return nil
	}
	// 按钮文字在菜单名称之外多出的字符数是固定的，最长的按钮决定菜单名称还能写几个字符。
	return newGenParamError("devtool.menu_title_too_long", i18n.Params{
		"max":   adminMenuTitleMaxChars - (longest - titleChars),
		"limit": adminMenuTitleMaxChars,
	})
}
