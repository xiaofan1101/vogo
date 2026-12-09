package agentmanager

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
)

var safeEnvironmentCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

type runtimeTenantRoute struct {
	Id string `json:"id"`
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
		return adminBusinessError("agent.tenant_not_found")
	}
	originTenantID := tenantIDFromContext(ctx)
	restoreOrigin := originTenantID != route.Id
	if restoreOrigin {
		originRoute, routeErr := loadRuntimeTenantRoute(ctx, originTenantID)
		if routeErr != nil {
			return routeErr
		}
		if originRoute.Id == "" {
			return adminBusinessError("agent.current_tenant_not_found")
		}
	}
	return g.DB().Ctx(ctx).TransactionWithOptions(ctx, gdb.TxOptions{Propagation: propagation}, func(txCtx context.Context, tx gdb.TX) error {
		// 后台 HTTP 请求里开启的事务与其他租户事务一样设置语句超时；Agent 网关和 worker 的上下文没有标记，不受影响。
		if err := tenancy.SetTenantScopeTx(txCtx, tx, route.Id); err != nil {
			return err
		}
		if err := fn(txCtx, tx); err != nil {
			return err
		}
		if restoreOrigin {
			return tenancy.SetTenantScopeTx(txCtx, tx, originTenantID)
		}
		return nil
	})
}

func loadRuntimeTenantRoute(ctx context.Context, tenantID string) (runtimeTenantRoute, error) {
	return loadTenantRoute(ctx, tenantID, false)
}

// loadTenantRoute 确认租户存在；includeDeleted 时已删除的租户也返回。
func loadTenantRoute(ctx context.Context, tenantID string, includeDeleted bool) (runtimeTenantRoute, error) {
	var route runtimeTenantRoute
	query := pgmodel.Public(ctx, dao.Tenant).Fields(dao.Tenant.Columns().Id).Where(do.Tenant{Id: strings.TrimSpace(tenantID)})
	if includeDeleted {
		query = query.Unscoped()
	}
	err := normalizeOptionalScan(query.Scan(&route))
	return route, err
}

// referenceCheckContext 是删除前引用检查用的上下文：检查按上下文里的租户查子记录，平台跨租户删除时换成被删除记录的租户。
func referenceCheckContext(ctx context.Context, tenantID string) context.Context {
	return bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID})
}

func requireAllDataScope(ctx context.Context) error {
	tenantID := tenantIDFromContext(ctx)
	userID := userIDFromContext(ctx)
	hasAllDataScope := false
	err := AgentManager().withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		count, err := tx.Model(dao.AdminRole.Table()).Ctx(txCtx).As("r").
			Unscoped().InnerJoin(consts.EffectiveUserRolesSQL+" ur", "ur.role_id=r.id AND ur.tenant_id=r.tenant_id").
			Where("ur.user_id", userID).
			Where("ur.tenant_id", tenantID).
			Where("r.tenant_id", tenantID).
			Where("r.status", 1).
			Where("r.data_scope", systemaccess.DataScopeAll).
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
		return adminPermissionError("agent.all_data_scope_required")
	}
	return nil
}

func resolvePlatformRuntimeTenant(currentTenantID, targetTenantID string) (string, error) {
	if err := requirePlatformRuntimeAccess(currentTenantID); err != nil {
		return "", err
	}
	targetTenantID = strings.TrimSpace(targetTenantID)
	if targetTenantID == "" {
		return "", adminInputError("agent.tenant_required")
	}
	return targetTenantID, nil
}

func requirePlatformRuntimeAccess(currentTenantID string) error {
	if strings.TrimSpace(currentTenantID) != consts.DefaultTenantId {
		return adminPermissionError("agent.platform_only_target_tenant")
	}
	return nil
}

func platformRuntimeTenantFromContext(ctx context.Context, targetTenantID string) (string, error) {
	return resolvePlatformRuntimeTenant(tenantIDFromContext(ctx), targetTenantID)
}

// agentBusinessErrorCode 是代理管理业务状态不允许操作时的报错码。
const agentBusinessErrorCode = 30005

// 以下报错辅助函数的 key 是翻译表 agent.json 里的编码，提示按请求语言渲染；不能传入 err.Error() 等原始错误信息。

func adminInputError(key string, params ...i18n.Params) error {
	return inputerror.New(consts.CodeParamInvalid, key, params...)
}

func adminInputWrap(key string, cause error, params ...i18n.Params) error {
	return keyedWrap(consts.CodeParamInvalid, key, cause, params)
}

func adminBusinessError(key string, params ...i18n.Params) error {
	return inputerror.New(agentBusinessErrorCode, key, params...)
}

func adminPermissionError(key string, params ...i18n.Params) error {
	return inputerror.New(consts.CodeNoPermission, key, params...)
}

// keyedWrap 创建按编码翻译的报错并保留诊断原因：调用方只看到编码对应的提示，原因只写服务器日志。
func keyedWrap(code int, key string, cause error, params []i18n.Params) error {
	if cause == nil {
		return inputerror.New(code, key, params...)
	}
	merged := i18n.Merge(params...)
	return gerror.WrapCode(gcode.New(code, key, merged), cause, i18n.Text(i18n.Default, key, merged))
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

// ensurePositiveID 校验 ID 为正数；nameKey 是 ID 名称的编码（如 agent.name_node_id）。
func ensurePositiveID(id int64, nameKey string) error {
	if id <= 0 {
		return adminInputError("agent.id_invalid", i18n.Params{"name": i18n.M(nameKey)})
	}
	return nil
}
