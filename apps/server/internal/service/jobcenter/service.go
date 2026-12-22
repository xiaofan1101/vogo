package jobcenter

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	configservice "vogo/internal/service/system/config"
)

const (
	maxPollAssignments            = 100
	maxPollAssignmentsPerResponse = 10
)

type Service struct {
	configSvc *configservice.Service

	startOnce  sync.Once
	started    chan struct{}
	logStreams executionLogHub
	agentWakes agentWakeHub
}

var jobCenter = &Service{
	configSvc: configservice.New(),
	started:   make(chan struct{})}

func Default() *Service { return jobCenter }

func tenantIdFromContext(ctx context.Context) string {
	if tenantId := bizctx.TenantID(ctx); tenantId != "" {
		return tenantId
	}
	return "default"
}

func userIdFromContext(ctx context.Context) int64 {
	return bizctx.UserID(ctx)
}

func traceIdFromContext(ctx context.Context) string {
	return bizctx.TraceID(ctx)
}

func (s *Service) withTenant(ctx context.Context, tenantId string, fn func(context.Context, gdb.TX) error) error {
	return s.withTenantRoute(ctx, tenantId, false, fn)
}

func (s *Service) withTenantRoute(ctx context.Context, tenantId string, includeDeleted bool, fn func(context.Context, gdb.TX) error) error {
	var route struct {
		Id string `json:"id"`
	}
	query := pgmodel.Public(ctx, dao.Tenant).Fields(dao.Tenant.Columns().Id).Where(do.Tenant{Id: tenantId})
	if includeDeleted {
		query = query.Unscoped()
	}
	if err := optionalScanError(query.Scan(&route)); err != nil {
		return err
	}
	if route.Id == "" {
		return inputerror.Invalid("tenant.not_found")
	}
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		// HTTP 请求里开启的租户事务与请求事务一样设置语句超时；调度、告警投递等后台上下文没有标记，不受影响。
		if err := tenancy.SetTenantScopeTx(txCtx, tx, route.Id); err != nil {
			return err
		}
		return fn(txCtx, tx)
	})
}

func validateActiveTenantStatus(status int) error {
	if status != consts.TenantStatusEnabled {
		return credentialError("job.credential_tenant_unavailable")
	}
	return nil
}

func ensureActiveTenant(ctx context.Context, tenantId string) error {
	var row struct {
		Status int `json:"status"`
	}
	if err := optionalScanError(pgmodel.Public(ctx, dao.Tenant).
		Fields("status").Where(do.Tenant{Id: tenantId}).Scan(&row)); err != nil {
		return err
	}
	return validateActiveTenantStatus(row.Status)
}

// transaction 开事务执行 fn。最外层的事务在提交成功后执行里面登记的提交后动作（tenancy.AfterCommit，如唤醒 Agent），回滚时丢弃；
// 已经在事务里时并入外层，由外层提交后执行。
func (s *Service) transaction(ctx context.Context, fn func(context.Context, gdb.TX) error) error {
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return g.DB().Ctx(ctx).Transaction(ctx, fn)
	}
	txCtx, runAfterCommit := tenancy.WithAfterCommitHooks(ctx)
	if err := g.DB().Ctx(txCtx).Transaction(txCtx, fn); err != nil {
		return err
	}
	runAfterCommit(ctx)
	return nil
}

func optionalScanError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// parsePositiveInt64 解析正整数；不是正整数时返回 key 对应的报错。
func parsePositiveInt64(value, key string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, inputError(key)
	}
	return parsed, nil
}

func activeTenantIds(ctx context.Context) ([]string, error) {
	var rows []struct {
		Id string `json:"id"`
	}
	if err := pgmodel.Public(ctx, dao.Tenant).Fields("id").
		Where(do.Tenant{Status: consts.TenantStatusEnabled}).Where(tenancy.NotInMaintenanceCondition("tenant.id")).Order("id ASC").Scan(&rows); err != nil {
		return nil, err
	}
	result := make([]string, 0, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(row.Id) != "" {
			result = append(result, row.Id)
		}
	}
	return result, nil
}

func (s *Service) forEachTenant(ctx context.Context, fn func(context.Context, gdb.TX, string) error) error {
	tenantIds, err := activeTenantIds(ctx)
	if err != nil {
		return err
	}
	return runTenantBatch(ctx, "scheduler", tenantIds, func(tenantId string) error {
		return s.withTenant(ctx, tenantId, func(tenantCtx context.Context, tx gdb.TX) error {
			return fn(tenantCtx, tx, tenantId)
		})
	})
}

func runTenantBatch(ctx context.Context, operation string, tenantIds []string, fn func(string) error) error {
	failures := make([]error, 0)
	for _, tenantId := range tenantIds {
		if err := fn(tenantId); err != nil {
			g.Log().Errorf(ctx, "任务中心租户批处理失败 operation=%s tenant=%s error=%s", operation, tenantId, safelog.DiagnosticError(err))
			failures = append(failures, gerror.Newf("%s tenant %s failed", operation, tenantId))
		}
	}
	return errors.Join(failures...)
}
