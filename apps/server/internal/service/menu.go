package service

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sMenu struct{}

var menuService = &sMenu{}

func Menu() *sMenu {
	return menuService
}

// menuRow 数据库菜单行
type menuRow struct {
	Id         int64  `json:"id"`
	Pid        int64  `json:"pid"`
	Level      int    `json:"level"`
	TreePath   string `json:"tree_path"`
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
	Status     int    `json:"status"`
	Sort       int    `json:"sort"`
	Remark     string `json:"remark"`
	CreatedAt  string `json:"created_at"`
}

// GetAllMenus 获取当前用户的菜单树（前端动态路由用）
func (s *sMenu) GetAllMenus(ctx context.Context, userId int64) (model.MenuTreeOutput, error) {
	tenantId := bizctx.TenantID(ctx)

	// 1. 获取用户角色ID列表
	roleIds, err := roleIdsForUser(ctx, tenantId, userId)
	if err != nil {
		return nil, err
	}

	var rows []menuRow

	if len(roleIds) == 0 {
		return model.MenuTreeOutput{}, nil
	}

	roleCodes, err := roleCodesForIds(ctx, tenantId, roleIds)
	if err != nil {
		return nil, err
	}
	if hasPlatformSuperRoleCode(tenantId, roleCodes) {
		if err = dao.AdminMenu.Ctx(ctx).
			Fields("id, pid, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort").
			Where(do.AdminMenu{TenantId: tenantId, Status: 1}).
			Where("type != ?", 3).
			Order("sort ASC, id ASC").
			Scan(&rows); err != nil {
			return nil, err
		}
		return buildFrontendMenuTree(rows), nil
	}

	// 2. 获取角色关联的菜单ID
	menuVals, err := dao.AdminRoleMenu.Ctx(ctx).
		Fields("DISTINCT menu_id").
		Where(do.AdminRoleMenu{TenantId: tenantId}).
		WhereIn("role_id", roleIds).
		Array()
	if err != nil {
		return nil, err
	}
	menuIds := make([]int64, 0, len(menuVals))
	for _, v := range menuVals {
		menuIds = append(menuIds, v.Int64())
	}

	if len(menuIds) == 0 {
		return model.MenuTreeOutput{}, nil
	}

	// 3. 查询菜单（排除按钮类型 type=3）
	if err = dao.AdminMenu.Ctx(ctx).
		Fields("id, pid, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort").
		Where(do.AdminMenu{TenantId: tenantId, Status: 1}).
		Where("type != ?", 3).
		WhereIn("id", menuIds).
		Order("sort ASC, id ASC").
		Scan(&rows); err != nil {
		return nil, err
	}

	return buildFrontendMenuTree(rows), nil
}

func buildFrontendMenuTree(rows []menuRow) model.MenuTreeOutput {
	items := make([]model.MenuItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.MenuItem{
			Id:        row.Id,
			Pid:       row.Pid,
			Name:      row.Name,
			Path:      row.Path,
			Component: row.Component,
			Redirect:  row.Redirect,
			Meta: model.MenuMeta{
				Title:      row.Title,
				Icon:       row.Icon,
				HideInMenu: row.HideInMenu,
				AffixTab:   row.AffixTab,
				Order:      row.Sort,
			},
		})
	}

	return buildMenuTree(items, 0)
}

// List 获取菜单管理列表（树结构）
func (s *sMenu) List(ctx context.Context) (model.MenuListOutput, error) {
	tenantId := bizctx.TenantID(ctx)

	var rows []menuRow
	if err := dao.AdminMenu.Ctx(ctx).
		Fields("id, pid, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort, remark, created_at").
		Where(do.AdminMenu{TenantId: tenantId}).
		Order("sort ASC, id ASC").
		Scan(&rows); err != nil {
		return nil, err
	}

	items := make([]model.MenuListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.MenuListItem{
			Id:         row.Id,
			Pid:        row.Pid,
			Name:       row.Name,
			Title:      row.Title,
			Path:       row.Path,
			Component:  row.Component,
			Icon:       row.Icon,
			Type:       row.Type,
			AuthCode:   row.AuthCode,
			Redirect:   row.Redirect,
			HideInMenu: row.HideInMenu,
			AffixTab:   row.AffixTab,
			Status:     row.Status,
			Sort:       row.Sort,
			Remark:     row.Remark,
			CreatedAt:  row.CreatedAt,
		})
	}

	return buildMenuListTree(items, 0), nil
}

// Edit 创建或更新菜单
func (s *sMenu) Edit(ctx context.Context, req *model.MenuEditInput) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	if isProtectedPlatformAuthCode(tenantId, req.AuthCode) {
		return newProtectedPlatformPermissionError()
	}

	// 计算 level 和 tree_path
	level := 1
	treePath := "0/"
	if req.Pid > 0 {
		var parent struct {
			Level    int    `json:"level"`
			TreePath string `json:"tree_path"`
		}
		if err := dao.AdminMenu.Ctx(ctx).
			Fields("level, tree_path").
			Where(do.AdminMenu{Id: req.Pid, TenantId: tenantId}).
			Scan(&parent); err != nil {
			return err
		}
		level = parent.Level + 1
		treePath = fmt.Sprintf("%s%d/", parent.TreePath, req.Pid)
	}

	if req.Id > 0 {
		_, err := dao.AdminMenu.Ctx(ctx).
			Where(do.AdminMenu{Id: req.Id, TenantId: tenantId}).
			Data(do.AdminMenu{
				Pid:        req.Pid,
				Level:      level,
				TreePath:   treePath,
				Name:       req.Name,
				Title:      req.Title,
				Path:       req.Path,
				Component:  req.Component,
				Icon:       req.Icon,
				Type:       req.Type,
				AuthCode:   req.AuthCode,
				Redirect:   req.Redirect,
				HideInMenu: req.HideInMenu,
				AffixTab:   req.AffixTab,
				Status:     req.Status,
				Sort:       req.Sort,
				Remark:     req.Remark,
				UpdatedBy:  userId,
			}).
			Update()
		return err
	}

	id := utility.GenID()
	_, err := dao.AdminMenu.Ctx(ctx).Data(do.AdminMenu{
		Id:         id,
		TenantId:   tenantId,
		Pid:        req.Pid,
		Level:      level,
		TreePath:   treePath,
		Name:       req.Name,
		Title:      req.Title,
		Path:       req.Path,
		Component:  req.Component,
		Icon:       req.Icon,
		Type:       req.Type,
		AuthCode:   req.AuthCode,
		Redirect:   req.Redirect,
		HideInMenu: req.HideInMenu,
		AffixTab:   req.AffixTab,
		Status:     req.Status,
		Sort:       req.Sort,
		Remark:     req.Remark,
		CreatedBy:  userId,
	}).Insert()
	return err
}

// Delete 删除菜单
func (s *sMenu) Delete(ctx context.Context, ids []int64) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	for _, id := range ids {
		if _, err := dao.AdminMenu.Ctx(ctx).
			Where(do.AdminMenu{Id: id, TenantId: tenantId}).
			Data(do.AdminMenu{DeletedBy: userId}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.AdminMenu.Ctx(ctx).
			Where(do.AdminMenu{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

// GetAccessCodes 获取用户权限码（按钮权限）
func (s *sMenu) GetAccessCodes(ctx context.Context, userId int64) ([]string, error) {
	tenantId := bizctx.TenantID(ctx)

	// 获取用户角色ID
	roleIds, err := roleIdsForUser(ctx, tenantId, userId)
	if err != nil {
		return nil, err
	}
	if len(roleIds) == 0 {
		return []string{}, nil
	}

	roleCodes, err := roleCodesForIds(ctx, tenantId, roleIds)
	if err != nil {
		return nil, err
	}
	if hasPlatformSuperRoleCode(tenantId, roleCodes) {
		codeVals, err := dao.AdminMenu.Ctx(ctx).
			Fields("DISTINCT auth_code").
			Where(do.AdminMenu{TenantId: tenantId, Type: 3, Status: 1}).
			Where("auth_code <> ''").
			Array()
		if err != nil {
			return nil, err
		}
		codes := make([]string, 0, len(codeVals))
		for _, v := range codeVals {
			codes = append(codes, v.String())
		}
		return codes, nil
	}

	// 获取角色关联的菜单中 type=3 的 auth_code
	codeVals, err := dao.AdminMenu.Ctx(ctx).
		As("m").
		InnerJoin("admin_role_menu rm", "rm.menu_id = m.id").
		Fields("DISTINCT m.auth_code").
		Where("rm.tenant_id", tenantId).
		Where("m.tenant_id", tenantId).
		Where(do.AdminMenu{Type: 3, Status: 1}).
		Where("m.auth_code <> ''").
		WhereIn("rm.role_id", roleIds).
		Array()
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(codeVals))
	for _, v := range codeVals {
		codes = append(codes, v.String())
	}
	return codes, nil
}

// HasAnyAccessCode 判断用户是否拥有任一权限码。
func (s *sMenu) HasAnyAccessCode(ctx context.Context, userId int64, requiredCodes []string) (bool, error) {
	if len(requiredCodes) == 0 {
		return true, nil
	}

	tenantId := bizctx.TenantID(ctx)
	allowed := false
	err := Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		roleIds, err := roleIdsForUserTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		roleCodes, err := roleCodesForIdsTx(ctx, tx, tenantId, roleIds)
		if err != nil {
			return err
		}
		if hasPlatformSuperRoleCode(tenantId, roleCodes) {
			allowed = true
			return nil
		}
		if len(roleIds) == 0 {
			return nil
		}
		codeVals, err := dao.AdminMenu.Ctx(ctx).TX(tx).
			As("m").
			InnerJoin("admin_role_menu rm", "rm.menu_id = m.id").
			Fields("DISTINCT m.auth_code").
			Where("rm.tenant_id", tenantId).
			Where("m.tenant_id", tenantId).
			Where(do.AdminMenu{Type: 3, Status: 1}).
			Where("m.auth_code <> ''").
			WhereIn("rm.role_id", roleIds).
			Array()
		if err != nil {
			return err
		}
		accessCodeMap := make(map[string]struct{}, len(codeVals))
		for _, code := range codeVals {
			accessCodeMap[code.String()] = struct{}{}
		}
		for _, code := range requiredCodes {
			if _, ok := accessCodeMap[code]; ok {
				allowed = true
				break
			}
		}
		return nil
	})
	return allowed, err
}

func roleIdsForUser(ctx context.Context, tenantId string, userId int64) ([]int64, error) {
	return roleIdsForUserModel(dao.AdminRole.Ctx(ctx), tenantId, userId)
}

func roleIdsForUserTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) ([]int64, error) {
	return roleIdsForUserModel(dao.AdminRole.Ctx(ctx).TX(tx), tenantId, userId)
}

func roleIdsForUserModel(roleModel *gdb.Model, tenantId string, userId int64) ([]int64, error) {
	roleVals, err := roleModel.
		As("r").
		InnerJoin("admin_user_role ur", "ur.role_id = r.id AND ur.tenant_id = r.tenant_id").
		Fields("r.id").
		Where("ur.user_id", userId).
		Where("ur.tenant_id", tenantId).
		Where("r.tenant_id", tenantId).
		Where("r.status", 1).
		Where("(r.valid_from IS NULL OR r.valid_from <= NOW())").
		Where("(r.valid_until IS NULL OR r.valid_until >= NOW())").
		Array()
	if err != nil {
		return nil, err
	}
	roleIds := make([]int64, 0, len(roleVals))
	for _, v := range roleVals {
		roleIds = append(roleIds, v.Int64())
	}
	return roleIds, nil
}

func roleCodesForIds(ctx context.Context, tenantId string, roleIds []int64) ([]string, error) {
	return roleCodesForIdsModel(dao.AdminRole.Ctx(ctx), tenantId, roleIds)
}

func roleCodesForIdsTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) ([]string, error) {
	return roleCodesForIdsModel(dao.AdminRole.Ctx(ctx).TX(tx), tenantId, roleIds)
}

func roleCodesForIdsModel(roleModel *gdb.Model, tenantId string, roleIds []int64) ([]string, error) {
	if len(roleIds) == 0 {
		return []string{}, nil
	}
	vals, err := roleModel.
		Fields("code").
		Where(do.AdminRole{TenantId: tenantId, Status: 1}).
		WhereIn("id", roleIds).
		Array()
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(vals))
	for _, v := range vals {
		codes = append(codes, v.String())
	}
	return codes, nil
}

func hasPlatformSuperRoleCode(tenantId string, roleCodes []string) bool {
	if tenantId != consts.DefaultTenantId {
		return false
	}
	for _, code := range roleCodes {
		if code == consts.RoleCodePlatformSuperAdmin {
			return true
		}
	}
	return false
}

// buildMenuTree 构建前端路由菜单树
func buildMenuTree(items []model.MenuItem, pid int64) []model.MenuItem {
	var tree []model.MenuItem
	for _, item := range items {
		if item.Pid == pid {
			children := buildMenuTree(items, item.Id)
			if len(children) > 0 {
				item.Children = children
			}
			tree = append(tree, item)
		}
	}
	return tree
}

// buildMenuListTree 构建菜单管理树
func buildMenuListTree(items []model.MenuListItem, pid int64) []model.MenuListItem {
	var tree []model.MenuListItem
	for _, item := range items {
		if item.Pid == pid {
			children := buildMenuListTree(items, item.Id)
			if len(children) > 0 {
				item.Children = children
			}
			tree = append(tree, item)
		}
	}
	return tree
}

// buildInPlaceholders 构建 PostgreSQL IN 子句的占位符，startIdx 为起始参数序号
func buildInPlaceholders[T any](ids []T, startIdx int) string {
	result := ""
	for i := range ids {
		if i > 0 {
			result += ", "
		}
		result += fmt.Sprintf("$%d", startIdx+i)
	}
	return result
}

// buildInArgs 构建 IN 查询的参数列表，第一个参数放在最前面
func buildInArgs[T any](firstArg interface{}, ids []T) []interface{} {
	args := make([]interface{}, 0, len(ids)+1)
	args = append(args, firstArg)
	for _, id := range ids {
		args = append(args, id)
	}
	return args
}
