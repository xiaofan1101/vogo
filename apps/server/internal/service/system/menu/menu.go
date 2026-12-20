package menu

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	"vogo/internal/service/system/platformmenu"
	"vogo/internal/service/system/protection"
	"vogo/utility/batchids"
	"vogo/utility/runmode"
	"vogo/utility/snowflake"
	"vogo/utility/tree"
	"vogo/utility/weburl"
)

type Service struct{}

func New() *Service { return &Service{} }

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

type MenuMutationState struct {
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

func LoadMenuMutationStateTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) (MenuMutationState, error) {
	var state MenuMutationState
	if err := dao.AdminMenu.Ctx(ctx).TX(tx).
		Fields("id, pid, level, tree_path, auth_code, path, type, status, title, remark").
		Where(do.AdminMenu{Id: id, TenantId: tenantId}).
		LockUpdate().
		Scan(&state); err != nil && !pgmodel.IsNoRows(err) {
		return MenuMutationState{}, err
	}
	if state.Id == 0 {
		return MenuMutationState{}, inputerror.New(consts.CodeParamInvalid, "menu.not_found")
	}
	return state, nil
}

func updateMenuDescendantPathsTx(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	current MenuMutationState,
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

	var descendants []MenuMutationState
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
			return inputerror.Invalid("menu.changed")
		}
	}
	return nil
}

// GetAllMenus 获取当前用户的菜单树（前端动态路由用）
func (s *Service) GetAllMenus(ctx context.Context, userId int64) (model.MenuTreeOutput, error) {
	tenantId := bizctx.TenantID(ctx)

	// 1. 获取用户角色ID列表
	roleIds, err := systemaccess.RoleIdsForUser(ctx, tenantId, userId)
	if err != nil {
		return nil, err
	}

	var rows []menuRow

	if len(roleIds) == 0 {
		return model.MenuTreeOutput{}, nil
	}

	roleCodes, err := systemaccess.RoleCodesForIds(ctx, tenantId, roleIds)
	if err != nil {
		return nil, err
	}
	if systemaccess.HasPlatformSuperRoleCode(tenantId, roleCodes) {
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
func (s *Service) List(ctx context.Context) (model.MenuListOutput, error) {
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
			CanReorder: tenantId == consts.DefaultTenantId || !systemaccess.IsProtectedPlatformMenuRow(row.AuthCode, row.Path),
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

			PlatformOnly:   systemaccess.IsProtectedPlatformMenuRow(row.AuthCode, row.Path),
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
	MenuTypeDirectory = 1
	menuTypeMenu      = 2
)

// validateMenuEditInput 校验接口层无法表达的组合规则。
func validateMenuEditInput(req *model.MenuCreateInput) error {
	if req.Type == systemaccess.MenuTypeButton && strings.TrimSpace(req.AuthCode) == "" {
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

// ensureCreateMenuIdentityUniqueTx 路由名称在租户内唯一；按钮权限标识在租户的按钮之间唯一，页面可与其按钮共用。
// 事务锁让同一租户的菜单保存依次检查，避免并发保存同时通过检查。
func ensureCreateMenuIdentityUniqueTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.MenuCreateInput) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantId+":admin-menu-identity"); err != nil {
		return err
	}
	nameQuery := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Name: req.Name})

	count, err := nameQuery.Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("menu.name_exists")
	}
	if req.Type != systemaccess.MenuTypeButton {
		return nil
	}
	codeQuery := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Type: systemaccess.MenuTypeButton, AuthCode: strings.TrimSpace(req.AuthCode)})

	if count, err = codeQuery.Count(); err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("menu.auth_code_exists")
	}
	return nil
}

// ensureUpdateMenuIdentityUniqueTx 路由名称在租户内唯一；按钮权限标识在租户的按钮之间唯一，页面可与其按钮共用。
// 事务锁让同一租户的菜单保存依次检查，避免并发保存同时通过检查。
func ensureUpdateMenuIdentityUniqueTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.MenuUpdateInput) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantId+":admin-menu-identity"); err != nil {
		return err
	}
	nameQuery := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Name: req.Name})

	nameQuery = nameQuery.WhereNot("id", req.Id)

	count, err := nameQuery.Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("menu.name_exists")
	}
	if req.Type != systemaccess.MenuTypeButton {
		return nil
	}
	codeQuery := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Type: systemaccess.MenuTypeButton, AuthCode: strings.TrimSpace(req.AuthCode)})

	codeQuery = codeQuery.WhereNot("id", req.Id)

	if count, err = codeQuery.Count(); err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("menu.auth_code_exists")
	}
	return nil
}

// Create 新增菜单
func (s *Service) Create(ctx context.Context, input *model.MenuCreateInput) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	req := normalizeMenuEditInput(input)

	if err := validateMenuEditInput(req); err != nil {
		return err
	}
	if systemaccess.IsProtectedPlatformAuthCode(tenantId, req.AuthCode) {
		return systemaccess.NewProtectedPlatformPermissionError()
	}

	return protection.GrantChange(ctx, tenantId, false, func(ctx context.Context, tx gdb.TX) error {
		if lockErr := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), "admin_menu"); lockErr != nil {
			return lockErr
		}

		if err := ensureCreateMenuIdentityUniqueTx(ctx, tx, tenantId, req); err != nil {
			return err
		}

		level := 1
		treePath := "0/"
		if req.Pid > 0 {
			parent, err := LoadMenuMutationStateTx(ctx, tx, tenantId, req.Pid)
			if err != nil {
				return err
			}
			if tenantId != consts.DefaultTenantId && systemaccess.IsProtectedPlatformMenuRow(parent.AuthCode, parent.Path) {
				return systemaccess.NewProtectedPlatformPermissionError()
			}
			if parent.Type == systemaccess.MenuTypeButton {
				return inputerror.Invalid("menu.button_no_children")
			}

			level = parent.Level + 1
			treePath = fmt.Sprintf("%s%d/", parent.TreePath, req.Pid)
		}

		position, positionErr := pgmodel.ManualOrder(dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Pid: req.Pid}), nil, true, 0)
		if positionErr != nil {
			return positionErr
		}

		id := snowflake.GenID()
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
			Sort:       position,
			Remark:     req.Remark,
			CreatedBy:  userId,
		}).Insert()
		return err
	})
}

// Update 修改菜单
func (s *Service) Update(ctx context.Context, input *model.MenuUpdateInput) error {
	if input.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	req := &model.MenuUpdateInput{Id: input.Id, MenuCreateInput: *normalizeMenuEditInput(&input.MenuCreateInput)}

	if err := validateMenuEditInput(&req.MenuCreateInput); err != nil {
		return err
	}
	if systemaccess.IsProtectedPlatformAuthCode(tenantId, req.AuthCode) {
		return systemaccess.NewProtectedPlatformPermissionError()
	}
	if req.Pid == req.Id {
		return inputerror.New(consts.CodeParamInvalid, "menu.parent_self")
	}

	return protection.GrantChange(ctx, tenantId, true, func(ctx context.Context, tx gdb.TX) error {
		if lockErr := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), "admin_menu"); lockErr != nil {
			return lockErr
		}

		if err := ensureUpdateMenuIdentityUniqueTx(ctx, tx, tenantId, req); err != nil {
			return err
		}
		var current MenuMutationState
		var effects *menuEffectSnapshot

		var err error
		current, err = LoadMenuMutationStateTx(ctx, tx, tenantId, req.Id)
		if err != nil {
			return err
		}
		if systemaccess.IsProtectedPlatformMenuRow(current.AuthCode, current.Path) && tenantId != consts.DefaultTenantId {
			return systemaccess.NewProtectedPlatformPermissionError()
		}
		// 改标识、改成按钮都会把标识授给持有这个菜单的角色；改类型、改标识、启停、移动要求菜单在操作人的授予上限内，
		// 启停和移动写入后还要检查生效状态变化的菜单（见 menu_ownership.go）。
		if menuEditGrantsAuthCode(current, req.Type, req.AuthCode) {
			if err := systemguard.EnsureAuthCodeGrantableTx(ctx, tx, tenantId, req.AuthCode); err != nil {
				return err
			}
		}
		if effects, err = ensureMenuMutationOwnedTx(ctx, tx, tenantId, current, req.Pid, req.Type, req.AuthCode, req.Status); err != nil {
			return err
		}
		// 按钮不进菜单树，下级会从侧边栏消失。
		if req.Type == systemaccess.MenuTypeButton {
			children, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Pid: req.Id}).Count()
			if err != nil {
				return err
			}
			if children > 0 {
				return inputerror.Invalid("menu.has_children_to_button")
			}
		}

		level := 1
		treePath := "0/"
		if req.Pid > 0 {
			parent, err := LoadMenuMutationStateTx(ctx, tx, tenantId, req.Pid)
			if err != nil {
				return err
			}
			if tenantId != consts.DefaultTenantId && systemaccess.IsProtectedPlatformMenuRow(parent.AuthCode, parent.Path) {
				return systemaccess.NewProtectedPlatformPermissionError()
			}
			if parent.Type == systemaccess.MenuTypeButton {
				return inputerror.Invalid("menu.button_no_children")
			}

			currentPrefix := fmt.Sprintf("%s%d/", current.TreePath, current.Id)
			if strings.HasPrefix(parent.TreePath, currentPrefix) {
				return inputerror.New(consts.CodeParamInvalid, "menu.move_into_child")
			}

			level = parent.Level + 1
			treePath = fmt.Sprintf("%s%d/", parent.TreePath, req.Pid)
		}

		position, positionErr := pgmodel.ManualOrder(dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Pid: req.Pid}), nil, current.Pid != req.Pid, 0)
		if positionErr != nil {
			return positionErr
		}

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
				Sort:       position,
				Remark:     i18n.KeepSeedKey(current.Remark, req.Remark),
				UpdatedBy:  userId,
			}).
			Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return inputerror.Invalid("menu.changed")
		}
		if err := effects.ensureChangesOwnedTx(ctx, tx); err != nil {
			return err
		}
		if current.Pid != req.Pid {
			return grantMovedMenuParentsTx(ctx, tx, tenantId, req.Id, treePath)
		}
		return nil
	})
}

// Delete 删除菜单
func (s *Service) Delete(ctx context.Context, ids []int64) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	menuIds, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}

	return protection.GrantChange(ctx, tenantId, true, func(ctx context.Context, tx gdb.TX) error {
		if lockErr := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), "admin_menu"); lockErr != nil {
			return lockErr
		}

		var menus []MenuMutationState
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Fields("id, pid, auth_code, path").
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
			if tenantId != consts.DefaultTenantId && systemaccess.IsProtectedPlatformMenuRow(menu.AuthCode, menu.Path) {
				return systemaccess.NewProtectedPlatformPermissionError()
			}
		}
		// 删除会收回所有角色的这些菜单，菜单要在操作人的授予上限内（自己新建、没有角色持有的除外）。
		if err := systemguard.EnsureMenusManageableTx(ctx, tx, tenantId, menuIds); err != nil {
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
			Scan(&child); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if child.Id > 0 {
			return inputerror.New(consts.CodeParamInvalid, "menu.delete_children_first")
		}

		batchID := snowflake.GenID()
		// 逐个删除，下级先删：删除前的引用检查不把同一批里还没删的下级算作引用（上面已确认有效的下级都在这一批里）。
		for _, id := range menuIdsChildrenFirst(menus) {
			if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "admin_menu", id); err != nil {
				return err
			}
			if err := relations.SoftDeletePermissionRelationsTx(ctx, tx, tenantId, "admin_menu", id, userId, batchID); err != nil {
				return err
			}
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).
				Where(do.AdminMenu{Id: id, TenantId: tenantId}).
				Data(do.AdminMenu{DeletedBy: userId, DeleteBatchId: batchID}).
				Update(); err != nil {
				return err
			}
			result, err := dao.AdminMenu.Ctx(ctx).TX(tx).
				Where(do.AdminMenu{Id: id, TenantId: tenantId}).
				Delete()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return inputerror.Invalid("menu.changed")
			}
		}
		return nil
	})
}

// menuIdsChildrenFirst 按在这一批里的层级从深到浅排出要删除的菜单，同一层按 ID 排。
func menuIdsChildrenFirst(menus []MenuMutationState) []int64 {
	parents := make(map[int64]int64, len(menus))
	for _, menu := range menus {
		parents[menu.Id] = menu.Pid
	}
	// 上级链里在这一批的个数；数到批量大小为止，数据异常成环时也会停。
	depth := func(id int64) int {
		level := 0
		for pid := parents[id]; level < len(parents); pid = parents[pid] {
			if _, inBatch := parents[pid]; !inBatch {
				break
			}
			level++
		}
		return level
	}
	ordered := make([]int64, 0, len(menus))
	levels := make(map[int64]int, len(menus))
	for _, menu := range menus {
		ordered = append(ordered, menu.Id)
		levels[menu.Id] = depth(menu.Id)
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		if levels[ordered[i]] != levels[ordered[j]] {
			return levels[ordered[i]] > levels[ordered[j]]
		}
		return ordered[i] < ordered[j]
	})
	return ordered
}

// SetStatus 修改菜单状态
func (s *Service) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "menu.status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	return protection.GrantChange(ctx, tenantId, true, func(ctx context.Context, tx gdb.TX) error {
		// 先检查全部菜单、记下生效状态再修改：停用前一个菜单可能改变操作人自己拥有的菜单。写完全部菜单后再比较生效状态，
		// 同时启用上级和下级时，下级按两者都启用后的结果判断。
		effects := make([]*menuEffectSnapshot, 0, len(ids))
		for _, id := range ids {
			current, err := LoadMenuMutationStateTx(ctx, tx, tenantId, id)
			if err != nil {
				return err
			}
			if tenantId != consts.DefaultTenantId && systemaccess.IsProtectedPlatformMenuRow(current.AuthCode, current.Path) {
				return systemaccess.NewProtectedPlatformPermissionError()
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
				return inputerror.Invalid("menu.changed")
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

// normalizeMenuEditInput 去掉标识类字段两端的空格；路由名称、地址和权限标识带空格会对不上。
func normalizeMenuEditInput(input *model.MenuCreateInput) *model.MenuCreateInput {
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

// Sort 只允许完整、可编辑的同级记录重排。
func (s *Service) Sort(ctx context.Context, pid int64, original, ids []int64) error {
	if !fieldpolicy.CanEdit(ctx, "system:menu", "sort") {
		return fieldpolicy.Denied()
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {

		check := func(row gdb.Record) error {
			if tenant != consts.DefaultTenantId && systemaccess.IsProtectedPlatformMenuRow(row["auth_code"].String(), row["path"].String()) {
				return systemaccess.NewProtectedPlatformPermissionError()
			}
			return nil
		}
		siblings := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Pid: pid}).Fields("id,sort,auth_code,path")
		return pgmodel.Reorder(ctx, tx, tenant, "admin_menu", pid, original, ids, siblings, check, func(id int64, position int) error {
			result, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{Id: id, TenantId: tenant, Pid: pid}).Data(do.AdminMenu{Sort: position, UpdatedBy: bizctx.UserID(ctx)}).Update()
			return pgmodel.RequireAffected(result, err, 1, "data.changed")
		})
	})
}
