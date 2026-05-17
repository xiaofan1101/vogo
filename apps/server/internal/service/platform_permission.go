package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
)

var protectedPlatformAuthCodePrefixes = []string{"tenant:", "dev:"}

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

func isProtectedPlatformMenuRow(authCode, path string) bool {
	path = strings.TrimRight(path, "/")
	return hasProtectedPlatformAuthCodePrefix(authCode) ||
		path == "/tenant" ||
		strings.HasPrefix(path, "/tenant/") ||
		path == "/dev" ||
		strings.HasPrefix(path, "/dev/")
}

func newProtectedPlatformPermissionError() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "租户无权管理平台权限")
}

func ensureTenantMenuIdsAssignable(ctx context.Context, tenantId string, menuIds []int64) error {
	if tenantId == "default" || len(menuIds) == 0 {
		return nil
	}

	menuIds = uniqueInt64s(menuIds)
	args := buildInArgs(tenantId, menuIds)
	placeholders := buildInPlaceholders(menuIds, 2)

	totalVal, err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf("SELECT COUNT(*) FROM admin_menu WHERE tenant_id = $1 AND id IN (%s) AND deleted_at IS NULL", placeholders),
		args...,
	).Value()
	if err != nil {
		return err
	}
	if totalVal.Int() != len(menuIds) {
		return newProtectedPlatformPermissionError()
	}

	var rows []platformMenuRow
	if err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf("SELECT auth_code, path FROM admin_menu WHERE tenant_id = $1 AND id IN (%s) AND deleted_at IS NULL", placeholders),
		args...,
	).Scan(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		if isProtectedPlatformMenuRow(row.AuthCode, row.Path) {
			return newProtectedPlatformPermissionError()
		}
	}
	return nil
}

func ensurePackageMenuIdsAssignable(ctx context.Context, menuIds []int64) error {
	if len(menuIds) == 0 {
		return nil
	}

	menuIds = uniqueInt64s(menuIds)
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
		if isProtectedPlatformMenuRow(row.AuthCode, row.Path) {
			return newProtectedPlatformPermissionError()
		}
	}
	return nil
}

type platformMenuRow struct {
	AuthCode string `json:"auth_code"`
	Path     string `json:"path"`
}

func uniqueInt64s(values []int64) []int64 {
	seen := make(map[int64]struct{}, len(values))
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
