package system

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/env/runmode"
	"vogo/internal/fieldpolicy"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/relations"
	"vogo/internal/security/identityaccess"
	"vogo/internal/service/audituser"
	"vogo/internal/service/system/platformmenu"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
	"vogo/internal/utility/tree"
	"vogo/internal/utility/weburl"
	"vogo/utility"
)

type sMenu struct{}

var menuService = &sMenu{}

func Menu() *sMenu {
	return menuService
}

// menuRow 数据库菜单行
type menuRow struct {
	model.AuditInfo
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
	KeepAlive  bool   `json:"keep_alive"`
	Link       string `json:"link"`
	IframeSrc  string `json:"iframe_src"`
	Status     int    `json:"status"`
	Sort       int    `json:"sort"`
	Remark     string `json:"remark"`
}

type menuMutationState struct {
	Id       int64  `json:"id"`
	Pid      int64  `json:"pid"`
	Level    int    `json:"level"`
	TreePath string `json:"tree_path"`
	AuthCode string `json:"auth_code"`
	Path     string `json:"path"`
	Type     int    `json:"type"`
	Status   int    `json:"status"`
	Title    string `json:"title"`
	Remark   string `json:"remark"`
}

func loadMenuMutationStateTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) (menuMutationState, error) {
	var state menuMutationState
	if err := dao.AdminMenu.Ctx(ctx).TX(tx).
		Fields("id, pid, level, tree_path, auth_code, path, type, status, title, remark").
		Where(do.AdminMenu{Id: id, TenantId: tenantId}).
		LockUpdate().
		Scan(&state); err != nil && !dbmodel.IsNoRows(err) {
		return menuMutationState{}, err
	}
	if state.Id == 0 {
		return menuMutationState{}, inputerror.New(consts.CodeParamInvalid, "menu.not_found")
	}
	return state, nil
}

func updateMenuDescendantPathsTx(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	current menuMutationState,
	newLevel int,
	newTreePath string,
	userId int64,
) error {
	oldPrefix := fmt.Sprintf("%s%d/", current.TreePath, current.Id)
	newPrefix := fmt.Sprintf("%s%d/", newTreePath, current.Id)
	levelDelta := newLevel - current.Level
	if oldPrefix == newPrefix && levelDelta == 0 {
		return nil
	}

	var descendants []menuMutationState
	if err := dao.AdminMenu.Ctx(ctx).TX(tx).
		Fields("id, level, tree_path").
		Where(do.AdminMenu{TenantId: tenantId}).
		Where("tree_path LIKE ?", oldPrefix+"%").
		Order("id ASC").
		LockUpdate().
		Scan(&descendants); err != nil {
		return err
	}
	for _, descendant := range descendants {
		if !strings.HasPrefix(descendant.TreePath, oldPrefix) {
			continue
		}
		result, err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Where(do.AdminMenu{Id: descendant.Id, TenantId: tenantId}).
			Data(do.AdminMenu{
				Level:     descendant.Level + levelDelta,
				TreePath:  newPrefix + strings.TrimPrefix(descendant.TreePath, oldPrefix),
				UpdatedBy: userId,
			}).
			Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return gerror.New("菜单层级已被并发修改")
		}
	}
	return nil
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
			Fields("id, pid, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, keep_alive, link, iframe_src, status, sort").
			Where(do.AdminMenu{TenantId: tenantId, Status: 1}).
			Where("type != ?", 3).
			Order("sort ASC, id ASC").
			Scan(&rows); err != nil {
			return nil, err
		}
		return buildFrontendMenuTree(menusVisibleForTenant(menusVisibleInMode(rows, gmode.Mode()), tenantId)), nil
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
		Fields("id, pid, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, keep_alive, link, iframe_src, status, sort").
		Where(do.AdminMenu{TenantId: tenantId, Status: 1}).
		Where("type != ?", 3).
		WhereIn("id", menuIds).
		Order("sort ASC, id ASC").
		Scan(&rows); err != nil {
		return nil, err
	}

	return buildFrontendMenuTree(menusVisibleForTenant(menusVisibleInMode(rows, gmode.Mode()), tenantId)), nil
}

// devToolMenuPath 是开发工具目录的路由路径，代码生成相关页面都在它下面。
const devToolMenuPath = "/dev"

// menusVisibleInMode 在生产模式去掉开发工具菜单：代码生成接口在生产模式一律拒绝，留着菜单只会让人点进去报错。
func menusVisibleInMode(rows []menuRow, mode string) []menuRow {
	if !runmode.IsProduct(mode) {
		return rows
	}
	visible := make([]menuRow, 0, len(rows))
	for _, row := range rows {
		if row.Path == devToolMenuPath || strings.HasPrefix(row.Path, devToolMenuPath+"/") {
			continue
		}
		visible = append(visible, row)
	}
	return visible
}

// menusVisibleForTenant 对平台租户去掉租户基础菜单（「我的套餐」「数据导出」）：平台没有套餐和到期，平台数据用数据库级备份保护，这些页面只给普通租户用。
func menusVisibleForTenant(rows []menuRow, tenantId string) []menuRow {
	if tenantId != consts.DefaultTenantId {
		return rows
	}
	visible := make([]menuRow, 0, len(rows))
	for _, row := range rows {
		if platformmenu.IsTenantBaselineRow(row.AuthCode, row.Path) {
			continue
		}
		visible = append(visible, row)
	}
	return visible
}

// iframeViewComponent 是前端承载外链和内嵌页面的布局组件名。
const iframeViewComponent = "IFrameView"

func buildFrontendMenuTree(rows []menuRow) model.MenuTreeOutput {
	items := make([]model.MenuItem, 0, len(rows))
	for _, row := range rows {
		component := row.Component
		if row.Link != "" || row.IframeSrc != "" {
			component = iframeViewComponent
		}
		items = append(items, model.MenuItem{
			Id:        row.Id,
			Pid:       row.Pid,
			Name:      row.Name,
			Path:      row.Path,
			Component: component,
			Redirect:  row.Redirect,
			Meta: model.MenuMeta{
				Title:      row.Title,
				Icon:       row.Icon,
				HideInMenu: row.HideInMenu,
				AffixTab:   row.AffixTab,
				KeepAlive:  row.KeepAlive,
				Link:       row.Link,
				IframeSrc:  row.IframeSrc,
				Order:      row.Sort,
			},
		})
	}

	return buildMenuTree(items)
}

// List 获取菜单管理列表（树结构）
func (s *sMenu) List(ctx context.Context) (model.MenuListOutput, error) {
	tenantId := bizctx.TenantID(ctx)

	var rows []menuRow
	if err := dao.AdminMenu.Ctx(ctx).
		Fields("id, pid, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, keep_alive, link, iframe_src, status, sort, remark, created_by, updated_by, created_at, updated_at").
		Where(do.AdminMenu{TenantId: tenantId}).
		Order("sort ASC, id ASC").
		Scan(&rows); err != nil {
		return nil, err
	}

	items := make([]model.MenuListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.MenuListItem{
			AuditInfo:  row.AuditInfo,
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
			KeepAlive:  row.KeepAlive,
			Link:       row.Link,
			IframeSrc:  row.IframeSrc,
			Status:     row.Status,
			Sort:       row.Sort,
			Remark:     row.Remark,

			PlatformOnly:   IsProtectedPlatformMenuRow(row.AuthCode, row.Path),
			TenantBaseline: platformmenu.IsTenantBaselineRow(row.AuthCode, row.Path),
		})
	}
	if err := audituser.Fill(ctx, tenantId, items, func(item *model.MenuListItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return buildMenuListTree(items), nil
}

// 菜单类型：目录、菜单页面、权限按钮；只有按钮的权限标识参与鉴权。
const (
	menuTypeDirectory = 1
	menuTypeMenu      = 2
	menuTypeButton    = 3
)

// validateMenuEditInput 校验接口层无法表达的组合规则。
func validateMenuEditInput(req *model.MenuEditInput) error {
	if req.Type == menuTypeButton && strings.TrimSpace(req.AuthCode) == "" {
		return inputerror.New(consts.CodeParamInvalid, "menu.button_auth_code_required")
	}
	link, iframeSrc := strings.TrimSpace(req.Link), strings.TrimSpace(req.IframeSrc)
	if link == "" && iframeSrc == "" {
		return nil
	}
	if req.Type != menuTypeMenu {
		return inputerror.Invalid("menu.link_page_only")
	}
	if link != "" && iframeSrc != "" {
		return inputerror.Invalid("menu.link_or_iframe")
	}
	if err := weburl.Validate(link, "menu.link_url_invalid"); err != nil {
		return err
	}
	return weburl.Validate(iframeSrc, "menu.iframe_src_url_invalid")
}

// ensureMenuIdentityUniqueTx 路由名称在租户内唯一；按钮权限标识在租户的按钮之间唯一，页面可与其按钮共用。
// 事务锁让同一租户的菜单保存依次检查，避免并发保存同时通过检查。
func ensureMenuIdentityUniqueTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.MenuEditInput) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantId+":admin-menu-identity"); err != nil {
		return err
	}
	nameQuery := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Name: req.Name})
	if req.Id > 0 {
		nameQuery = nameQuery.WhereNot("id", req.Id)
	}
	count, err := nameQuery.Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("menu.name_exists")
	}
	if req.Type != menuTypeButton {
		return nil
	}
	codeQuery := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Type: menuTypeButton, AuthCode: strings.TrimSpace(req.AuthCode)})
	if req.Id > 0 {
		codeQuery = codeQuery.WhereNot("id", req.Id)
	}
	if count, err = codeQuery.Count(); err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("menu.auth_code_exists")
	}
	return nil
}

// Edit 创建或更新菜单
func (s *sMenu) Edit(ctx context.Context, input *model.MenuEditInput) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	req := normalizeMenuEditInput(input)

	if err := validateMenuEditInput(req); err != nil {
		return err
	}
	if isProtectedPlatformAuthCode(tenantId, req.AuthCode) {
		return NewProtectedPlatformPermissionError()
	}
	if req.Id > 0 && req.Pid == req.Id {
		return inputerror.New(consts.CodeParamInvalid, "menu.parent_self")
	}

	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := ensureMenuIdentityUniqueTx(ctx, tx, tenantId, req); err != nil {
			return err
		}
		var current menuMutationState
		var effects *menuEffectSnapshot
		if req.Id > 0 {
			var err error
			current, err = loadMenuMutationStateTx(ctx, tx, tenantId, req.Id)
			if err != nil {
				return err
			}
			if IsProtectedPlatformMenuRow(current.AuthCode, current.Path) && tenantId != consts.DefaultTenantId {
				return NewProtectedPlatformPermissionError()
			}
			// 改标识、改成按钮都会把标识授给持有这个菜单的角色；改类型、改标识、启停、移动要求菜单在操作人的授予上限内，
			// 启停和移动写入后还要检查生效状态变化的菜单（见 menu_ownership.go）。
			if menuEditGrantsAuthCode(current, req.Type, req.AuthCode) {
				if err := ensureAuthCodeGrantableTx(ctx, tx, tenantId, req.AuthCode); err != nil {
					return err
				}
			}
			if effects, err = ensureMenuMutationOwnedTx(ctx, tx, tenantId, current, req.Pid, req.Type, req.AuthCode, req.Status); err != nil {
				return err
			}
			// 按钮不进菜单树，下级会从侧边栏消失。
			if req.Type == menuTypeButton {
				children, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Pid: req.Id}).Count()
				if err != nil {
					return err
				}
				if children > 0 {
					return inputerror.Invalid("menu.has_children_to_button")
				}
			}
		}

		level := 1
		treePath := "0/"
		if req.Pid > 0 {
			parent, err := loadMenuMutationStateTx(ctx, tx, tenantId, req.Pid)
			if err != nil {
				return err
			}
			if tenantId != consts.DefaultTenantId && IsProtectedPlatformMenuRow(parent.AuthCode, parent.Path) {
				return NewProtectedPlatformPermissionError()
			}
			if parent.Type == menuTypeButton {
				return inputerror.Invalid("menu.button_no_children")
			}
			if req.Id > 0 {
				currentPrefix := fmt.Sprintf("%s%d/", current.TreePath, current.Id)
				if strings.HasPrefix(parent.TreePath, currentPrefix) {
					return inputerror.New(consts.CodeParamInvalid, "menu.move_into_child")
				}
			}
			level = parent.Level + 1
			treePath = fmt.Sprintf("%s%d/", parent.TreePath, req.Pid)
		}

		if req.Id > 0 {
			if err := updateMenuDescendantPathsTx(ctx, tx, tenantId, current, level, treePath, userId); err != nil {
				return err
			}
			result, err := dao.AdminMenu.Ctx(ctx).TX(tx).
				Where(do.AdminMenu{Id: req.Id, TenantId: tenantId}).
				Data(do.AdminMenu{
					Pid:        req.Pid,
					Level:      level,
					TreePath:   treePath,
					Name:       req.Name,
					Title:      i18n.KeepSeedKey(current.Title, req.Title),
					Path:       req.Path,
					Component:  req.Component,
					Icon:       req.Icon,
					Type:       req.Type,
					AuthCode:   req.AuthCode,
					Redirect:   req.Redirect,
					HideInMenu: req.HideInMenu,
					AffixTab:   req.AffixTab,
					KeepAlive:  req.KeepAlive,
					Link:       strings.TrimSpace(req.Link),
					IframeSrc:  strings.TrimSpace(req.IframeSrc),
					Status:     req.Status,
					Sort:       req.Sort,
					Remark:     i18n.KeepSeedKey(current.Remark, req.Remark),
					UpdatedBy:  userId,
				}).
				Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return gerror.New("菜单已被删除或修改")
			}
			if err := effects.ensureChangesOwnedTx(ctx, tx); err != nil {
				return err
			}
			if current.Pid != req.Pid {
				return grantMovedMenuParentsTx(ctx, tx, tenantId, req.Id, treePath)
			}
			return nil
		}

		id := utility.GenID()
		_, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{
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
			KeepAlive:  req.KeepAlive,
			Link:       strings.TrimSpace(req.Link),
			IframeSrc:  strings.TrimSpace(req.IframeSrc),
			Status:     req.Status,
			Sort:       req.Sort,
			Remark:     req.Remark,
			CreatedBy:  userId,
		}).Insert()
		return err
	})
}

// Delete 删除菜单
func (s *sMenu) Delete(ctx context.Context, ids []int64) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	menuIds, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}

	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var menus []menuMutationState
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Fields("id, auth_code, path").
			Where(do.AdminMenu{TenantId: tenantId}).
			WhereIn("id", menuIds).
			Order("id ASC").
			LockUpdate().
			Scan(&menus); err != nil {
			return err
		}
		if len(menus) != len(menuIds) {
			return inputerror.New(consts.CodeParamInvalid, "menu.not_found")
		}
		for _, menu := range menus {
			if tenantId != consts.DefaultTenantId && IsProtectedPlatformMenuRow(menu.AuthCode, menu.Path) {
				return NewProtectedPlatformPermissionError()
			}
		}
		// 删除会收回所有角色的这些菜单，菜单要在操作人的授予上限内（自己新建、没有角色持有的除外）。
		if err := ensureMenusManageableTx(ctx, tx, tenantId, menuIds); err != nil {
			return err
		}

		var child struct {
			Id int64 `json:"id"`
		}
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Fields("id").
			Where(do.AdminMenu{TenantId: tenantId}).
			WhereIn("pid", menuIds).
			WhereNotIn("id", menuIds).
			Order("id ASC").
			Limit(1).
			LockUpdate().
			Scan(&child); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if child.Id > 0 {
			return inputerror.New(consts.CodeParamInvalid, "menu.delete_children_first")
		}

		batchID := utility.GenID()
		for _, id := range menuIds {
			if err := relations.SoftDeletePermissionRelationsTx(ctx, tx, tenantId, "admin_menu", id, userId, batchID); err != nil {
				return err
			}
		}
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Where(do.AdminMenu{TenantId: tenantId}).
			WhereIn("id", menuIds).
			Data(do.AdminMenu{DeletedBy: userId, DeleteBatchId: batchID}).
			Update(); err != nil {
			return err
		}
		result, err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Where(do.AdminMenu{TenantId: tenantId}).
			WhereIn("id", menuIds).
			Delete()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != int64(len(menuIds)) {
			return gerror.New("菜单已被并发删除")
		}
		return nil
	})
}

// SetStatus 修改菜单状态
func (s *sMenu) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "menu.status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		// 先检查全部菜单、记下生效状态再修改：停用前一个菜单可能改变操作人自己拥有的菜单。写完全部菜单后再比较生效状态，
		// 同时启用上级和下级时，下级按两者都启用后的结果判断。
		effects := make([]*menuEffectSnapshot, 0, len(ids))
		for _, id := range ids {
			current, err := loadMenuMutationStateTx(ctx, tx, tenantId, id)
			if err != nil {
				return err
			}
			if tenantId != consts.DefaultTenantId && IsProtectedPlatformMenuRow(current.AuthCode, current.Path) {
				return NewProtectedPlatformPermissionError()
			}
			snapshot, err := ensureMenuMutationOwnedTx(ctx, tx, tenantId, current, current.Pid, current.Type, current.AuthCode, status)
			if err != nil {
				return err
			}
			effects = append(effects, snapshot)
		}
		for _, id := range ids {
			result, err := dao.AdminMenu.Ctx(ctx).TX(tx).
				Where(do.AdminMenu{Id: id, TenantId: tenantId}).
				Data(do.AdminMenu{Status: status, UpdatedBy: requestContext.UserID}).
				Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return gerror.New("菜单已被删除或修改")
			}
		}
		for _, snapshot := range effects {
			if err := snapshot.ensureChangesOwnedTx(ctx, tx); err != nil {
				return err
			}
		}
		return nil
	})
}

// Sort 按拖拽结果重排同一父级下的菜单；必须提交该父级的全部子菜单，避免与并发修改交错出半新半旧的顺序。
func (s *sMenu) Sort(ctx context.Context, pid int64, ids []int64) error {
	// 拖拽排序直接改写 sort 字段，字段只读或隐藏时与编辑菜单一样不允许修改。
	if !fieldpolicy.CanEdit(ctx, "system:menu", "sort") {
		return fieldpolicy.Denied()
	}
	// 保留提交的先后顺序；数量与归属在事务里逐个核对同级菜单。
	ids = batchids.UniqueInt64s(ids)
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		siblings, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Pid: pid}).
			Fields("id, auth_code, path").LockUpdate().All()
		if err != nil {
			return err
		}
		if len(siblings) != len(ids) {
			return inputerror.Invalid("menu.changed")
		}
		sortById := make(map[int64]int, len(ids))
		for index, id := range ids {
			sortById[id] = index + 1
		}
		for _, sibling := range siblings {
			if _, ok := sortById[sibling["id"].Int64()]; !ok {
				return inputerror.Invalid("menu.changed")
			}
			if tenantId != consts.DefaultTenantId && IsProtectedPlatformMenuRow(sibling["auth_code"].String(), sibling["path"].String()) {
				return NewProtectedPlatformPermissionError()
			}
		}
		for _, id := range ids {
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{Id: id, TenantId: tenantId}).
				Data(do.AdminMenu{Sort: sortById[id], UpdatedBy: requestContext.UserID}).Update(); err != nil {
				return err
			}
		}
		return nil
	})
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
	menus := effectiveRoleMenuModel(dao.AdminMenu.Ctx(ctx), tenantId, roleIds)
	if hasPlatformSuperRoleCode(tenantId, roleCodes) {
		menus = effectiveMenuModel(dao.AdminMenu.Ctx(ctx), tenantId)
	}
	codeVals, err := effectiveButtonCodesModel(menus).Array()
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(codeVals))
	for _, v := range codeVals {
		codes = append(codes, v.String())
	}
	return codes, nil
}

// normalizeMenuEditInput 去掉标识类字段两端的空格；路由名称、地址和权限标识带空格会对不上。
func normalizeMenuEditInput(input *model.MenuEditInput) *model.MenuEditInput {
	normalized := *input
	normalized.Name = strings.TrimSpace(input.Name)
	normalized.Title = strings.TrimSpace(input.Title)
	normalized.Path = strings.TrimSpace(input.Path)
	normalized.Component = strings.TrimSpace(input.Component)
	normalized.Icon = strings.TrimSpace(input.Icon)
	normalized.AuthCode = strings.TrimSpace(input.AuthCode)
	normalized.Redirect = strings.TrimSpace(input.Redirect)
	return &normalized
}

// HasAnyAccessCode 判断用户是否真正拥有任一权限码（见 menu_effective.go）。
func (s *sMenu) HasAnyAccessCode(ctx context.Context, userId int64, requiredCodes []string) (bool, error) {
	if len(requiredCodes) == 0 {
		return true, nil
	}

	tenantId := bizctx.TenantID(ctx)
	allowed := false
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		allowed, err = userHasAnyAccessCodeTx(ctx, tx, tenantId, userId, requiredCodes)
		return err
	})
	return allowed, err
}

// RequireAccessCode 要求当前操作人持有 code，否则返回提示编码为 key 的无权限错误。保存接口能顺带改变发布、启停状态时，
// 用它补上状态接口单独要求的权限码，不能让只有新增或编辑权限的账号借保存绕过。
func RequireAccessCode(ctx context.Context, code, key string) error {
	allowed, err := Menu().HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{code})
	if err != nil {
		return err
	}
	if !allowed {
		return inputerror.New(consts.CodeNoPermission, key)
	}
	return nil
}

func roleIdsForUser(ctx context.Context, tenantId string, userId int64) ([]int64, error) {
	return roleIdsForUserModel(dao.AdminRole.Ctx(ctx), tenantId, userId)
}

func RoleIdsForUserTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) ([]int64, error) {
	return roleIdsForUserModel(dao.AdminRole.Ctx(ctx).TX(tx), tenantId, userId)
}

func roleIdsForUserModel(roleModel *gdb.Model, tenantId string, userId int64) ([]int64, error) {
	roleVals, err := roleModel.
		As("r").
		Unscoped().InnerJoin(identityaccess.Roles+" ur", "ur.role_id = r.id AND ur.tenant_id = r.tenant_id").Where("r.deleted_at IS NULL").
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

// buildMenuTree 构建前端路由菜单树，顶级菜单作为根。
func buildMenuTree(items []model.MenuItem) []model.MenuItem {
	return tree.BuildByParent(items,
		func(item model.MenuItem) (int64, int64) { return item.Id, item.Pid },
		func(item model.MenuItem) bool { return item.Pid == 0 },
		func(item model.MenuItem, children []model.MenuItem) model.MenuItem {
			item.Children = children
			return item
		})
}

// buildMenuListTree 构建菜单管理树，顶级菜单作为根。
func buildMenuListTree(items []model.MenuListItem) []model.MenuListItem {
	return tree.BuildByParent(items,
		func(item model.MenuListItem) (int64, int64) { return item.Id, item.Pid },
		func(item model.MenuListItem) bool { return item.Pid == 0 },
		func(item model.MenuListItem, children []model.MenuListItem) model.MenuListItem {
			item.Children = children
			return item
		})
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
