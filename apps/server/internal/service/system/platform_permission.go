package system

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/utility/batchids"
)

// protectedPlatformAuthCodePrefixes 只属于平台租户：菜单结构、平台级定时任务和全平台共享的应用配置不能下发给租户。
var protectedPlatformAuthCodePrefixes = []string{
	"tenant:", "dev:", "platform:member-oauth-app:",
	"system:menu:", "system:cron:", "system:app-config:",
}

// protectedPlatformMenuPaths 是平台专属页面；页面行本身没有权限码，按路由识别。
var protectedPlatformMenuPaths = []string{"/tenant", "/dev", "/system/menu", "/system/cron", "/system/app-config"}

func isProtectedPlatformAuthCode(tenantId, authCode string) bool {
	if tenantId == "default" || authCode == "" {
		return false
	}
	return hasProtectedPlatformAuthCodePrefix(authCode)
}

func hasProtectedPlatformAuthCodePrefix(authCode string) bool {
	for _, prefix := range protectedPlatformAuthCodePrefixes {
		if strings.HasPrefix(authCode, prefix) {
			return true
		}
	}
	return false
}

func IsProtectedPlatformMenuRow(authCode, path string) bool {
	if hasProtectedPlatformAuthCodePrefix(authCode) {
		return true
	}
	path = strings.TrimRight(path, "/")
	for _, protected := range protectedPlatformMenuPaths {
		if path == protected || strings.HasPrefix(path, protected+"/") {
			return true
		}
	}
	return false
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

func EnsurePackageMenuIdsAssignable(ctx context.Context, menuIds []int64) error {
	if len(menuIds) == 0 {
		return nil
	}

	menuIds = batchids.UniqueInt64s(menuIds)
	args := buildInArgs("default", menuIds)
	placeholders := buildInPlaceholders(menuIds, 2)

	var rows []platformMenuRow
	if err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf("SELECT auth_code, path FROM shared.admin_menu WHERE tenant_id = $1 AND id IN (%s) AND deleted_at IS NULL", placeholders),
		args...,
	).Scan(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		if IsProtectedPlatformMenuRow(row.AuthCode, row.Path) {
			return NewProtectedPlatformPermissionError()
		}
	}
	return nil
}

type platformMenuRow struct {
	Id       int64  `json:"id"`
	AuthCode string `json:"auth_code"`
	Path     string `json:"path"`
}
