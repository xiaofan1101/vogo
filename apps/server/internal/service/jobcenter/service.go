package jobcenter

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
)

const (
	maxPollAssignments            = 100
	maxPollAssignmentsPerResponse = 10
)

type Service struct {
	startOnce  sync.Once
	started    chan struct{}
	logStreams executionLogHub
}

var jobCenter = &Service{started: make(chan struct{})}

func JobCenter() *Service {
	return jobCenter
}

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

// withAnyTenant 与 withTenant 相同，但已删除（可从回收站恢复）的租户也能进入。只用于加密迁移这类
// 必须覆盖全部存量数据的维护任务。
func (s *Service) withAnyTenant(ctx context.Context, tenantId string, fn func(context.Context, gdb.TX) error) error {
	return s.withTenantRoute(ctx, tenantId, true, fn)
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

func (s *Service) transaction(ctx context.Context, fn func(context.Context, gdb.TX) error) error {
	return g.DB().Ctx(ctx).Transaction(ctx, fn)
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

func timestamp(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func opaqueLeaseToken(value int64) string {
	if value <= 0 {
		return ""
	}
	return strconv.FormatInt(value, 10)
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
			failures = append(failures, fmt.Errorf("%s tenant %s failed", operation, tenantId))
		}
	}
	return errors.Join(failures...)
}
