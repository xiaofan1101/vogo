package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/service/system/platformmenu"
	"vogo/internal/utility/batchids"
)

func isProtectedPlatformAuthCode(tenantId, authCode string) bool {
	if tenantId == "default" || authCode == "" {
		return false
	}
	return platformmenu.HasProtectedAuthCode(authCode)
}

// IsProtectedPlatformMenuRow 判断单个菜单行本身是否平台专属；判断整棵子树用 platformmenu.ProtectedSet。
func IsProtectedPlatformMenuRow(authCode, path string) bool {
	return platformmenu.IsProtectedRow(authCode, path)
}

func NewProtectedPlatformPermissionError() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "租户无权管理平台权限")
}

func ensureTenantMenuIdsAssignable(ctx context.Context, tenantId string, menuIds []int64) error {
	return ensureTenantMenuIdsAssignableModel(dao.AdminMenu.Ctx(ctx), tenantId, menuIds, false)
}

func EnsureTenantMenuIdsAssignableTx(ctx context.Context, tx gdb.TX, tenantId string, menuIds []int64) error {
	return ensureTenantMenuIdsAssignableModel(dao.AdminMenu.Ctx(ctx).TX(tx), tenantId, menuIds, true)
}

func ensureTenantMenuIdsAssignableModel(menuModel *gdb.Model, tenantId string, menuIds []int64, lock bool) error {
	if len(menuIds) == 0 {
		return nil
	}

	menuIds = batchids.UniqueInt64s(menuIds)
	query := menuModel.
		Fields("id,auth_code,path").
		Where(do.AdminMenu{TenantId: tenantId}).
		WhereIn("id", menuIds)
	if lock {
		query = query.LockUpdate()
	}
	var rows []platformMenuRow
	if err := query.Scan(&rows); err != nil {
		return err
	}
	if len(rows) != len(menuIds) {
		if tenantId == consts.DefaultTenantId {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "菜单不存在或已删除")
		}
		return NewProtectedPlatformPermissionError()
	}
	if tenantId == consts.DefaultTenantId {
		return nil
	}
	for _, row := range rows {
		if IsProtectedPlatformMenuRow(row.AuthCode, row.Path) {
			return NewProtectedPlatformPermissionError()
		}
	}
	return nil
}

// EnsurePackageMenuIdsAssignable 校验套餐里的菜单：每个 ID 都必须是平台租户模板里未删除的菜单，
// 且菜单本身和它的任一上级都不是平台专属。只看菜单本身时，平台页面下权限码不带平台前缀的按钮会连同上级一起下发。
func EnsurePackageMenuIdsAssignable(ctx context.Context, menuIds []int64) error {
	if len(menuIds) == 0 {
		return nil
	}
	var rows []platformMenuRow
	if err := g.DB().Ctx(ctx).Raw(platformMenuTemplateSQL, consts.DefaultTenantId).Scan(&rows); err != nil {
		return err
	}
	return ensurePackageMenusAssignable(rows, menuIds)
}

// EnsurePackageMenuIdsAssignableTx 与 EnsurePackageMenuIdsAssignable 相同，在调用方的事务内读取菜单模板（回收站恢复套餐）。
func EnsurePackageMenuIdsAssignableTx(ctx context.Context, tx gdb.TX, menuIds []int64) error {
	if len(menuIds) == 0 {
		return nil
	}
	var rows []platformMenuRow
	if err := tx.Ctx(ctx).Raw(platformMenuTemplateSQL, consts.DefaultTenantId).Scan(&rows); err != nil {
		return err
	}
	return ensurePackageMenusAssignable(rows, menuIds)
}

const platformMenuTemplateSQL = "SELECT id, pid, auth_code, path FROM shared.admin_menu WHERE tenant_id = $1 AND deleted_at IS NULL"

func ensurePackageMenusAssignable(rows []platformMenuRow, menuIds []int64) error {
	nodes := make([]platformmenu.Node, 0, len(rows))
	exists := make(map[int64]bool, len(rows))
	for _, row := range rows {
		nodes = append(nodes, platformmenu.Node{Id: row.Id, Pid: row.Pid, AuthCode: row.AuthCode, Path: row.Path})
		exists[row.Id] = true
	}
	protected := platformmenu.ProtectedSet(nodes)
	for _, id := range batchids.UniqueInt64s(menuIds) {
		if !exists[id] {
			return inputerror.Invalid("套餐包含不存在或已删除的菜单")
		}
		if protected[id] {
			return NewProtectedPlatformPermissionError()
		}
	}
	return nil
}

type platformMenuRow struct {
	Id       int64  `json:"id"`
	Pid      int64  `json:"pid"`
	AuthCode string `json:"auth_code"`
	Path     string `json:"path"`
}
