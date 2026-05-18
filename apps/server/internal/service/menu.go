package service

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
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
func (s *sMenu) GetAllMenus(ctx context.Context, userId int64) (v1.GetAllMenusRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	// 1. 获取用户角色ID列表
	roleIds, err := roleIdsForUser(ctx, tenantId, userId)
	if err != nil {
		return nil, err
	}

	var rows []menuRow

	if len(roleIds) == 0 {
		return v1.GetAllMenusRes{}, nil
	}

	roleCodes, err := roleCodesForIds(ctx, tenantId, roleIds)
	if err != nil {
		return nil, err
	}
	if hasSuperRoleCode(roleCodes) {
		err = g.DB().Ctx(ctx).Raw(
			"SELECT id, pid, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort FROM admin_menu WHERE tenant_id = $1 AND type != 3 AND status = 1 AND deleted_at IS NULL ORDER BY sort ASC, id ASC",
			tenantId,
		).Scan(&rows)
		if err != nil {
			return nil, err
		}
		return buildFrontendMenuTree(rows), nil
	}

	// 2. 获取角色关联的菜单ID
	menuVals, err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf("SELECT DISTINCT menu_id FROM admin_role_menu WHERE role_id IN (%s) AND tenant_id = $1", buildInPlaceholders(roleIds, 2)),
		buildInArgs(tenantId, roleIds)...,
	).Array()
	if err != nil {
		return nil, err
	}
	menuIds := make([]int64, 0, len(menuVals))
	for _, v := range menuVals {
		menuIds = append(menuIds, v.Int64())
	}

	if len(menuIds) == 0 {
		return v1.GetAllMenusRes{}, nil
	}

	// 3. 查询菜单（排除按钮类型 type=3）
	err = g.DB().Ctx(ctx).Raw(
		fmt.Sprintf("SELECT id, pid, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort FROM admin_menu WHERE id IN (%s) AND tenant_id = $1 AND type != 3 AND status = 1 AND deleted_at IS NULL ORDER BY sort ASC, id ASC", buildInPlaceholders(menuIds, 2)),
		buildInArgs(tenantId, menuIds)...,
	).Scan(&rows)
	if err != nil {
		return nil, err
	}

	return buildFrontendMenuTree(rows), nil
}

func buildFrontendMenuTree(rows []menuRow) v1.GetAllMenusRes {
	items := make([]v1.MenuItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.MenuItem{
			Id:        row.Id,
			Pid:       row.Pid,
			Name:      row.Name,
			Path:      row.Path,
			Component: row.Component,
			Redirect:  row.Redirect,
			Meta: v1.MenuMeta{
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
func (s *sMenu) List(ctx context.Context) (v1.MenuListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	var rows []menuRow
	err := g.DB().Ctx(ctx).Raw(
		"SELECT id, pid, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort, remark, created_at FROM admin_menu WHERE tenant_id = $1 AND deleted_at IS NULL ORDER BY sort ASC, id ASC",
		tenantId,
	).Scan(&rows)
	if err != nil {
		return nil, err
	}

	items := make([]v1.MenuListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.MenuListItem{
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
func (s *sMenu) Edit(ctx context.Context, req *v1.MenuEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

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
		err := g.DB().Ctx(ctx).Raw(
			"SELECT level, tree_path FROM admin_menu WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL",
			req.Pid, tenantId,
		).Scan(&parent)
		if err != nil {
			return err
		}
		level = parent.Level + 1
		treePath = fmt.Sprintf("%s%d/", parent.TreePath, req.Pid)
	}

	if req.Id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE admin_menu SET pid=$1, level=$2, tree_path=$3, name=$4, title=$5, path=$6, component=$7, icon=$8, type=$9, auth_code=$10, redirect=$11, hide_in_menu=$12, affix_tab=$13, status=$14, sort=$15, remark=$16, updated_by=$17, updated_at=$18 WHERE id=$19 AND tenant_id=$20 AND deleted_at IS NULL`,
			req.Pid, level, treePath, req.Name, req.Title, req.Path, req.Component, req.Icon, req.Type, req.AuthCode, req.Redirect, req.HideInMenu, req.AffixTab, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		return err
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort, remark, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)`,
		id, tenantId, req.Pid, level, treePath, req.Name, req.Title, req.Path, req.Component, req.Icon, req.Type, req.AuthCode, req.Redirect, req.HideInMenu, req.AffixTab, req.Status, req.Sort, req.Remark, userId, now,
	)
	return err
}

// Delete 删除菜单
func (s *sMenu) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE admin_menu SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// GetAccessCodes 获取用户权限码（按钮权限）
func (s *sMenu) GetAccessCodes(ctx context.Context, userId int64) ([]string, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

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
	if hasSuperRoleCode(roleCodes) {
		codeVals, err := g.DB().Ctx(ctx).Raw(
			"SELECT DISTINCT auth_code FROM admin_menu WHERE tenant_id = $1 AND type = 3 AND status = 1 AND deleted_at IS NULL AND auth_code != ''",
			tenantId,
		).Array()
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
	codeVals, err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf(
			`SELECT DISTINCT m.auth_code FROM admin_menu m
			INNER JOIN admin_role_menu rm ON rm.menu_id = m.id
			WHERE rm.role_id IN (%s) AND rm.tenant_id = $1 AND m.tenant_id = $1 AND m.type = 3 AND m.status = 1 AND m.deleted_at IS NULL AND m.auth_code != ''`,
			buildInPlaceholders(roleIds, 2),
		),
		buildInArgs(tenantId, roleIds)...,
	).Array()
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

	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()
	roleIds, err := roleIdsForUser(ctx, tenantId, userId)
	if err != nil {
		return false, err
	}
	roleCodes, err := roleCodesForIds(ctx, tenantId, roleIds)
	if err != nil {
		return false, err
	}
	if hasSuperRoleCode(roleCodes) {
		return true, nil
	}

	accessCodes, err := s.GetAccessCodes(ctx, userId)
	if err != nil {
		return false, err
	}

	accessCodeMap := make(map[string]bool, len(accessCodes))
	for _, code := range accessCodes {
		accessCodeMap[code] = true
	}
	for _, code := range requiredCodes {
		if accessCodeMap[code] {
			return true, nil
		}
	}
	return false, nil
}

func roleIdsForUser(ctx context.Context, tenantId string, userId int64) ([]int64, error) {
	roleVals, err := g.DB().Ctx(ctx).Raw(
		"SELECT role_id FROM admin_user_role WHERE user_id = $1 AND tenant_id = $2",
		userId, tenantId,
	).Array()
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
	if len(roleIds) == 0 {
		return []string{}, nil
	}
	vals, err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf("SELECT code FROM admin_role WHERE id IN (%s) AND tenant_id = $1 AND status = 1 AND deleted_at IS NULL", buildInPlaceholders(roleIds, 2)),
		buildInArgs(tenantId, roleIds)...,
	).Array()
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(vals))
	for _, v := range vals {
		codes = append(codes, v.String())
	}
	return codes, nil
}

func hasSuperRoleCode(roleCodes []string) bool {
	for _, code := range roleCodes {
		if code == "super" {
			return true
		}
	}
	return false
}

// buildMenuTree 构建前端路由菜单树
func buildMenuTree(items []v1.MenuItem, pid int64) []v1.MenuItem {
	var tree []v1.MenuItem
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
func buildMenuListTree(items []v1.MenuListItem, pid int64) []v1.MenuListItem {
	var tree []v1.MenuListItem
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
