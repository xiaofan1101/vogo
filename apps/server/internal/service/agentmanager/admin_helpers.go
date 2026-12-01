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

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/security/identityaccess"
	systemservice "vogo/internal/service/system"
	"vogo/internal/tenancy"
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
	if tenantID := bizctx.TenantID(ctx); tenantID != "" {
		return tenantID
	}
	return "default"
}

func userIDFromContext(ctx context.Context) int64 {
	return bizctx.UserID(ctx)
}

func traceIDFromContext(ctx context.Context) string {
	return bizctx.TraceID(ctx)
}

func (s *Service) withTenant(ctx context.Context, tenantID string, fn func(context.Context, gdb.TX) error) error {
	return s.withTenantPropagation(ctx, tenantID, gdb.PropagationRequired, false, fn)
}

func (s *Service) withNewTenant(ctx context.Context, tenantID string, fn func(context.Context, gdb.TX) error) error {
	return s.withTenantPropagation(ctx, tenantID, gdb.PropagationRequiresNew, false, fn)
}

// withAnyTenant 与 withTenant 相同，但已删除（可从回收站恢复）的租户也能进入。只用于密钥迁移这类
// 必须覆盖全部存量数据的维护任务。
func (s *Service) withAnyTenant(ctx context.Context, tenantID string, fn func(context.Context, gdb.TX) error) error {
	return s.withTenantPropagation(ctx, tenantID, gdb.PropagationRequired, true, fn)
}

func (s *Service) withTenantPropagation(ctx context.Context, tenantID string, propagation gdb.Propagation, includeDeleted bool, fn func(context.Context, gdb.TX) error) error {
	route, err := loadTenantRoute(ctx, tenantID, includeDeleted)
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
	return g.DB().Ctx(ctx).TransactionWithOptions(ctx, gdb.TxOptions{Propagation: propagation}, func(txCtx context.Context, tx gdb.TX) error {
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
	return loadTenantRoute(ctx, tenantID, false)
}

// loadTenantRoute 读取租户的 schema 路由；includeDeleted 时已删除的租户也返回。
func loadTenantRoute(ctx context.Context, tenantID string, includeDeleted bool) (runtimeTenantRoute, error) {
	var route runtimeTenantRoute
	query := dbmodel.Public(ctx, dao.Tenant).Fields("id,schema_mode,schema_name").Where(do.Tenant{Id: strings.TrimSpace(tenantID)})
	if includeDeleted {
		query = query.Unscoped()
	}
	err := normalizeOptionalScan(query.Scan(&route))
	return route, err
}

func runtimeTenantSchema(route runtimeTenantRoute) (string, error) {
	if strings.TrimSpace(route.SchemaMode) == "isolated" {
		if !runtimeSchemaPattern.MatchString(route.SchemaName) {
			return "", fmt.Errorf("invalid persisted tenant schema")
		}
		return route.SchemaName, nil
	}
	if route.SchemaMode != "" && route.SchemaMode != "shared" {
		return "", fmt.Errorf("invalid persisted tenant schema mode")
	}
	return "shared", nil
}

func applyRuntimeTenantScope(ctx context.Context, tx gdb.TX, tenantID, schemaName string) error {
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id',$1,true)", tenantID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO "+schemaName+", public"); err != nil {
		return err
	}
	// 后台 HTTP 请求里开启的事务与其他租户事务一样设置语句超时；Agent 网关和 worker 的上下文没有标记，不受影响。
	return tenancy.ApplyStatementTimeoutTx(ctx, tx)
}

func requireAllDataScope(ctx context.Context) error {
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	hasAllDataScope := false
	err := AgentManager().withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		count, err := tx.Model(dao.AdminRole.Table()).Ctx(txCtx).As("r").
			Unscoped().InnerJoin(identityaccess.Roles+" ur", "ur.role_id=r.id AND ur.tenant_id=r.tenant_id").
			Where("ur.user_id", userID).
			Where("ur.tenant_id", tenantID).
			Where("r.tenant_id", tenantID).
			Where("r.status", 1).
			Where("r.data_scope", systemservice.DataScopeAll).
			Where("r.deleted_at IS NULL").
			Where("(r.valid_from IS NULL OR r.valid_from <= NOW())").
			Where("(r.valid_until IS NULL OR r.valid_until >= NOW())").
			Count()
		if err != nil {
			return err
		}
		hasAllDataScope = count > 0
		return nil
	})
	if err != nil {
		return err
	}
	if !hasAllDataScope {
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

func adminInputWrap(message string, cause error) error {
	if cause == nil {
		return adminInputError(message)
	}
	return gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "", nil), cause, message)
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
