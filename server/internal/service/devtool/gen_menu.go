package devtool

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/service/devtool/generator"
	"vogo/utility/snowflake"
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
	buttons := []generatedMenuButton{
		button("List", "devtool.menu_button_list", "list", 0),
		button("Add", "devtool.menu_button_add", "add", 1),
		button("Edit", "devtool.menu_button_edit", "edit", 2),
		button("Delete", "devtool.menu_button_delete", "delete", 3),
	}
	if data.HasExport() {
		buttons = append(buttons, button("Export", "devtool.menu_button_export", "export", 4))
	}
	return append(buttons,
		button("DeletedList", "devtool.menu_button_deleted_list", "deleted:list", 91),
		button("DeletedRestore", "devtool.menu_button_deleted_restore", "deleted:restore", 92),
		button("DeletedPurge", "devtool.menu_button_deleted_purge", "deleted:purge", 93),
	)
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

// generatedMenuTypeButton 是 admin_menu 的按钮类型；生成的页面挂在目录或页面下，不能挂在按钮下。
const generatedMenuTypeButton = 3

// ensureGeneratedMenuTx 登记生成的页面菜单和按钮，返回页面菜单 ID。只更新这份配置以前登记的菜单（menuId）和它下面的按钮：
// 名称、路由或权限码已被其他菜单占用时拒绝，不能借生成改写、移动或重新启用别的菜单和权限码；上级菜单不能是按钮，
// 也不能是本菜单或它的下级。
func ensureGeneratedMenuTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, data generator.TplData, menuId int64) (int64, error) {
	menuOptions, _ := data.Options["menu"].(map[string]interface{})
	pid := gconv.Int64(menuOptions["pid"])
	title := generatedMenuTitle(data)
	icon := strings.TrimSpace(gconv.String(menuOptions["icon"]))
	if err := pgmodel.LockTreeChange(ctx, tx, tenantId, "admin_menu"); err != nil {
		return 0, err
	}
	name := generatedMenuName(data)
	path := "/" + data.ModulePath + "/" + data.ShortTable
	component := "#/views/" + data.ModulePath + "/" + data.ShortTable + "/index.vue"

	// 新菜单或调整上级时追加到目标组末尾。重新生成不能覆盖在菜单管理里调整过的顺序。
	appendMenu := menuId == 0
	if menuId > 0 {
		row, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{Id: menuId, TenantId: tenantId}).Fields("pid").One()
		if err != nil && !pgmodel.IsNoRows(err) {
			return 0, err
		}
		if len(row) == 0 {
			menuId = 0
		}
		appendMenu = menuId == 0 || row["pid"].Int64() != pid
	}

	level := 1
	treePath := "0/"
	if pid > 0 {
		var parent struct {
			Id       int64  `json:"id"`
			Type     int    `json:"type"`
			Level    int    `json:"level"`
			TreePath string `json:"tree_path"`
		}
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Fields("id, type, level, tree_path").
			Where(do.AdminMenu{Id: pid, TenantId: tenantId}).
			Scan(&parent); err != nil && !pgmodel.IsNoRows(err) {
			return 0, err
		}
		if parent.Id == 0 {
			return 0, newGenParamError("devtool.parent_menu_not_found")
		}
		if parent.Type == generatedMenuTypeButton {
			return 0, newGenParamError("devtool.parent_menu_is_button")
		}
		if menuId > 0 && (pid == menuId || strings.Contains("/"+parent.TreePath, fmt.Sprintf("/%d/", menuId))) {
			return 0, newGenParamError("devtool.parent_menu_cycle")
		}
		level = parent.Level + 1
		treePath = fmt.Sprintf("%s%d/", parent.TreePath, pid)
	}

	conflict, err := dao.AdminMenu.Ctx(ctx).TX(tx).
		Fields("id").
		Where(do.AdminMenu{TenantId: tenantId}).
		Where("name = ? OR path = ?", name, path).
		WhereNot("id", menuId).
		Value()
	if err != nil {
		return 0, err
	}
	if conflict.Int64() > 0 {
		return 0, newGenParamError("devtool.menu_conflict", i18n.Params{"name": name, "path": path})
	}
	// 取消最后一列导出时，停用本页面原先生成的按钮。保留角色关系和已手动调整的按钮。
	if menuId > 0 && !data.HasExport() {
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Where(do.AdminMenu{TenantId: tenantId, Pid: menuId, Type: generatedMenuTypeButton,
				Name: data.EntityName + "Export", AuthCode: data.Resource + ":export", Status: consts.StatusEnabled}).
			Data(do.AdminMenu{Status: consts.StatusDisabled, UpdatedBy: userId}).Update(); err != nil {
			return 0, err
		}
	}
	permissions := generatedMenuButtons(ctx, data, title)
	// 先检查全部按钮的权限码，再写入任何菜单：已被其他菜单使用的权限码一律拒绝。
	existingButtons := make(map[string]int64, len(permissions))
	for _, permission := range permissions {
		var existing struct {
			Id  int64 `json:"id"`
			Pid int64 `json:"pid"`
		}
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Fields("id, pid").
			Where(do.AdminMenu{TenantId: tenantId}).
			Where("auth_code", permission.Code).
			Scan(&existing); err != nil && !pgmodel.IsNoRows(err) {
			return 0, err
		}
		if existing.Id > 0 && (menuId == 0 || existing.Pid != menuId) {
			return 0, newGenParamError("devtool.permission_conflict", i18n.Params{"code": permission.Code})
		}
		existingButtons[permission.Code] = existing.Id
	}
	position, err := pgmodel.ManualOrder(dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Pid: pid}), nil, appendMenu, 0)
	if err != nil {
		return 0, err
	}
	menuData := do.AdminMenu{
		Pid: pid, Level: level, TreePath: treePath, Name: name, Title: title,
		Path: path, Component: component, Icon: icon, Type: 2, Status: 1, Sort: position,
	}
	if menuId == 0 {
		menuId = snowflake.GenID()
		menuData.Id = menuId
		menuData.TenantId = tenantId
		menuData.CreatedBy = userId
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(menuData).Insert(); err != nil {
			return 0, err
		}
	} else {
		menuData.UpdatedBy = userId
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Where(do.AdminMenu{Id: menuId, TenantId: tenantId}).
			Data(menuData).
			Update(); err != nil {
			return 0, err
		}
	}

	buttonTreePath := fmt.Sprintf("%s%d/", treePath, menuId)
	menuIds := []int64{menuId}
	for _, permission := range permissions {
		buttonId := existingButtons[permission.Code]
		buttonData := do.AdminMenu{
			Pid: menuId, Level: level + 1, TreePath: buttonTreePath, Name: permission.Name,
			Title: permission.Title, Type: generatedMenuTypeButton, AuthCode: permission.Code, Status: 1,
		}
		if buttonId == 0 {
			buttonId = snowflake.GenID()
			buttonData.Id = buttonId
			buttonData.Sort = permission.Sort
			buttonData.TenantId = tenantId
			buttonData.CreatedBy = userId
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(buttonData).Insert(); err != nil {
				return 0, err
			}
		} else {
			// 重新生成不能替管理员启用已停用的导出权限。
			if permission.Code == data.Resource+":export" {
				buttonData.Status = nil
			}
			buttonData.UpdatedBy = userId
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).
				Where(do.AdminMenu{Id: buttonId, TenantId: tenantId}).
				Data(buttonData).
				Update(); err != nil {
				return 0, err
			}
		}
		menuIds = append(menuIds, buttonId)
	}

	roleValues, err := dao.AdminRole.Ctx(ctx).TX(tx).
		Fields("id").
		Where(do.AdminRole{TenantId: tenantId, Code: consts.RoleCodePlatformSuperAdmin}).
		Array()
	if err != nil {
		return 0, err
	}
	for _, roleValue := range roleValues {
		for _, id := range menuIds {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
				Id: snowflake.GenID(), TenantId: tenantId, RoleId: roleValue.Int64(), MenuId: id,
			}).InsertIgnore(); err != nil {
				return 0, err
			}
		}
	}
	return menuId, nil
}
