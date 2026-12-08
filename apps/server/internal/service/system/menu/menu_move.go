package menu

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// grantMovedMenuParentsTx 移动菜单后，持有它或它下级的角色要同时持有新的上级：否则侧边栏里整棵子树消失，
// 角色保存时自动补上的上级还会被当成新增授权拒绝。新上级是普通目录时自动补给这些角色；
// 是页面或带权限标识时不能借移动授出，要先给角色授权。
func grantMovedMenuParentsTx(ctx context.Context, tx gdb.TX, tenantId string, menuId int64, treePath string) error {
	parentIds := menuTreePathIds(treePath)
	if len(parentIds) == 0 {
		return nil
	}
	subtree, err := dao.AdminMenu.Ctx(ctx).TX(tx).
		Where(do.AdminMenu{TenantId: tenantId}).
		Where("id = ? OR tree_path LIKE ?", menuId, fmt.Sprintf("%s%d/%%", treePath, menuId)).
		Fields("id").Array()
	if err != nil {
		return err
	}
	roleValues, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).
		Where(do.AdminRoleMenu{TenantId: tenantId}).
		WhereIn("menu_id", gconv.Int64s(subtree)).
		Fields("DISTINCT role_id").Array()
	if err != nil || len(roleValues) == 0 {
		return err
	}
	roleIds := gconv.Int64s(roleValues)
	var parents []struct {
		Id       int64  `json:"id"`
		Type     int    `json:"type"`
		AuthCode string `json:"auth_code"`
		Title    string `json:"title"`
	}
	if err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId}).WhereIn("id", parentIds).
		Fields("id, type, auth_code, title").Scan(&parents); err != nil {
		return err
	}
	var held []struct {
		RoleId int64 `json:"role_id"`
		MenuId int64 `json:"menu_id"`
	}
	if err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: tenantId}).
		WhereIn("role_id", roleIds).WhereIn("menu_id", parentIds).
		Fields("role_id, menu_id").Scan(&held); err != nil {
		return err
	}
	holds := make(map[[2]int64]bool, len(held))
	for _, row := range held {
		holds[[2]int64{row.RoleId, row.MenuId}] = true
	}
	for _, roleId := range roleIds {
		for _, parent := range parents {
			if holds[[2]int64{roleId, parent.Id}] {
				continue
			}
			if parent.Type != MenuTypeDirectory || parent.AuthCode != "" {
				return inputerror.Invalid("menu.move_parent_not_held", i18n.Params{"parent": parent.Title})
			}
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
				Id: snowflake.GenID(), TenantId: tenantId, RoleId: roleId, MenuId: parent.Id,
			}).Insert(); err != nil {
				return err
			}
		}
	}
	return nil
}

// menuTreePathIds 取出 tree_path（如 "0/12/34/"）里的各级上级编号。
func menuTreePathIds(treePath string) []int64 {
	ids := []int64{}
	for _, part := range strings.Split(strings.Trim(treePath, "/"), "/") {
		if id, err := strconv.ParseInt(part, 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}
