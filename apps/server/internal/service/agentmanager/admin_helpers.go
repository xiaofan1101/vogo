package agentmanager

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	coreService "vogo/internal/service"
)

var (
	runtimeSchemaPattern       = regexp.MustCompile(`^tenant_[a-z0-9_]+$`)
	safeEnvironmentCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
)

type runtimeTenantRoute struct {
	Id         string `json:"id"`
	SchemaMode string `json:"schema_mode"`
	SchemaName string `json:"schema_name"`
}

func tenantIDFromContext(ctx context.Context) string {
	if request := g.RequestFromCtx(ctx); request != nil {
		if tenantID := strings.TrimSpace(request.GetCtxVar(consts.CtxKeyTenantId).String()); tenantID != "" {
			return tenantID
		}
	}
	return "default"
}

func userIDFromContext(ctx context.Context) int64 {
	if request := g.RequestFromCtx(ctx); request != nil {
		return request.GetCtxVar(consts.CtxKeyUserId).Int64()
	}
	return 0
}

func traceIDFromContext(ctx context.Context) string {
	if request := g.RequestFromCtx(ctx); request != nil {
		if traceID := strings.TrimSpace(request.GetCtxVar(consts.CtxKeyTraceId).String()); traceID != "" {
			return traceID
		}
		return strings.TrimSpace(request.GetHeader("X-Request-Id"))
	}
	return ""
}

func (s *Service) withTenant(ctx context.Context, tenantID string, fn func(context.Context, gdb.TX) error) error {
	route, err := loadRuntimeTenantRoute(ctx, tenantID)
	if err != nil {
		return err
	}
	if route.Id == "" {
		return adminBusinessError("租户不存在")
	}
	schemaName, err := runtimeTenantSchema(route)
	if err != nil {
		return err
	}
	originTenantID := tenantIDFromContext(ctx)
	var originSchemaName string
	if originTenantID != route.Id {
		originRoute, routeErr := loadRuntimeTenantRoute(ctx, originTenantID)
		if routeErr != nil {
			return routeErr
		}
		if originRoute.Id == "" {
			return adminBusinessError("当前租户不存在")
		}
		originSchemaName, routeErr = runtimeTenantSchema(originRoute)
		if routeErr != nil {
			return routeErr
		}
	}
	return g.DB().Ctx(ctx).Transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		if err := applyRuntimeTenantScope(txCtx, tx, route.Id, schemaName); err != nil {
			return err
		}
		if err := fn(txCtx, tx); err != nil {
			return err
		}
		if originSchemaName != "" {
			return applyRuntimeTenantScope(txCtx, tx, originTenantID, originSchemaName)
		}
		return nil
	})
}

func loadRuntimeTenantRoute(ctx context.Context, tenantID string) (runtimeTenantRoute, error) {
	var route runtimeTenantRoute
	err := normalizeOptionalScan(g.DB().Ctx(ctx).Raw(
		"SELECT id,schema_mode,schema_name FROM public.tenant WHERE id=$1 AND deleted_at IS NULL", strings.TrimSpace(tenantID),
	).Scan(&route))
	return route, err
}

func runtimeTenantSchema(route runtimeTenantRoute) (string, error) {
	if strings.TrimSpace(route.SchemaMode) == "isolated" {
		if !runtimeSchemaPattern.MatchString(route.SchemaName) {
			return "", adminBusinessError("无效的租户 schema")
		}
		return route.SchemaName, nil
	}
	if route.SchemaMode != "" && route.SchemaMode != "shared" {
		return "", adminBusinessError("无效的租户 schema 模式")
	}
	return "shared", nil
}

func applyRuntimeTenantScope(ctx context.Context, tx gdb.TX, tenantID, schemaName string) error {
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id',$1,true)", tenantID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "SET LOCAL search_path TO "+schemaName+", public")
	return err
}

func requireAllDataScope(ctx context.Context) error {
	scope, err := coreService.Role().CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope != coreService.DataScopeAll {
		return adminPermissionError("该操作仅允许全数据范围用户执行")
	}
	return nil
}

func resolvePlatformRuntimeTenant(currentTenantID, targetTenantID string) (string, error) {
	if err := requirePlatformRuntimeAccess(currentTenantID); err != nil {
		return "", err
	}
	targetTenantID = strings.TrimSpace(targetTenantID)
	if targetTenantID == "" {
		return "", adminInputError("请选择租户")
	}
	return targetTenantID, nil
}

func requirePlatformRuntimeAccess(currentTenantID string) error {
	if strings.TrimSpace(currentTenantID) != consts.DefaultTenantId {
		return adminPermissionError("仅平台租户可指定目标租户")
	}
	return nil
}

func platformRuntimeTenantFromContext(ctx context.Context, targetTenantID string) (string, error) {
	return resolvePlatformRuntimeTenant(tenantIDFromContext(ctx), targetTenantID)
}

func adminInputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func adminBusinessError(message string) error {
	return gerror.NewCode(gcode.New(30005, "", nil), message)
}

func adminPermissionError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), message)
}

func normalizeOptionalScan(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func normalizePage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

func ensurePositiveID(id int64, name string) error {
	if id <= 0 {
		return adminInputError(fmt.Sprintf("%s 无效", name))
	}
	return nil
}
