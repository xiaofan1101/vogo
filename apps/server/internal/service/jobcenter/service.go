package jobcenter

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
)

const (
	defaultHeartbeatTimeout       = 45
	defaultLeaseTTL               = 60
	defaultPollSeconds            = 25
	maxPollAssignments            = 100
	maxPollAssignmentsPerResponse = 10
	defaultCatchUpLimit           = 20
	defaultLogChunkMaxBytes       = 65536
	defaultTerminalLogGrace       = 300
)

type runtimeConfig struct {
	SchedulerInterval      time.Duration
	MisfireGrace           time.Duration
	SchedulerBatchSize     int
	LeaseSeconds           int
	HeartbeatTimeoutSecond int
	LongPollTimeoutSecond  int
	MisfireCatchUpLimit    int
	LogChunkMaxBytes       int
	TerminalLogGraceSecond int
}

func defaultRuntimeConfig() runtimeConfig {
	return runtimeConfig{
		SchedulerInterval: time.Second, MisfireGrace: 2 * time.Second, SchedulerBatchSize: 50, LeaseSeconds: defaultLeaseTTL,
		HeartbeatTimeoutSecond: defaultHeartbeatTimeout, LongPollTimeoutSecond: defaultPollSeconds,
		MisfireCatchUpLimit: defaultCatchUpLimit, LogChunkMaxBytes: defaultLogChunkMaxBytes,
		TerminalLogGraceSecond: defaultTerminalLogGrace,
	}
}

type Service struct {
	startOnce  sync.Once
	started    chan struct{}
	configMu   sync.RWMutex
	config     runtimeConfig
	logStreams executionLogHub
}

var jobCenter = &Service{started: make(chan struct{}), config: defaultRuntimeConfig()}

var tenantSchemaPattern = regexp.MustCompile(`^tenant_[a-z0-9_]+$`)

func JobCenter() *Service {
	return jobCenter
}

func (s *Service) runtimeConfig() runtimeConfig {
	s.configMu.RLock()
	defer s.configMu.RUnlock()
	config := s.config
	if config.SchedulerInterval <= 0 {
		config = defaultRuntimeConfig()
	}
	return config
}

func (s *Service) loadRuntimeConfig(ctx context.Context) error {
	defaults := defaultRuntimeConfig()
	read := func(key string, fallback int) int {
		value, _ := g.Cfg().Get(ctx, "jobCenter."+key, fallback)
		return value.Int()
	}
	schedulerInterval := time.Duration(read("schedulerIntervalMs", int(defaults.SchedulerInterval/time.Millisecond))) * time.Millisecond
	config := runtimeConfig{
		SchedulerInterval:      schedulerInterval,
		MisfireGrace:           time.Duration(read("misfireGraceMs", int(2*schedulerInterval/time.Millisecond))) * time.Millisecond,
		SchedulerBatchSize:     read("schedulerBatchSize", defaults.SchedulerBatchSize),
		LeaseSeconds:           read("leaseSeconds", defaults.LeaseSeconds),
		HeartbeatTimeoutSecond: read("heartbeatTimeoutSeconds", defaults.HeartbeatTimeoutSecond),
		LongPollTimeoutSecond:  read("longPollTimeoutSeconds", defaults.LongPollTimeoutSecond),
		MisfireCatchUpLimit:    read("misfireCatchUpLimit", defaults.MisfireCatchUpLimit),
		LogChunkMaxBytes:       read("logChunkMaxBytes", defaults.LogChunkMaxBytes),
		TerminalLogGraceSecond: read("terminalLogGraceSeconds", defaults.TerminalLogGraceSecond),
	}
	if config.SchedulerInterval < 100*time.Millisecond || config.SchedulerInterval > time.Minute {
		return gerror.New("jobCenter.schedulerIntervalMs 必须在 100 到 60000 之间")
	}
	if config.MisfireGrace < config.SchedulerInterval || config.MisfireGrace > 5*time.Minute {
		return gerror.New("jobCenter.misfireGraceMs 必须不小于调度扫描间隔且不超过 300000")
	}
	if config.SchedulerBatchSize < 1 || config.SchedulerBatchSize > 1000 {
		return gerror.New("jobCenter.schedulerBatchSize 必须在 1 到 1000 之间")
	}
	if config.LeaseSeconds < 5 || config.LeaseSeconds > 3600 {
		return gerror.New("jobCenter.leaseSeconds 必须在 5 到 3600 之间")
	}
	if config.HeartbeatTimeoutSecond < 5 || config.HeartbeatTimeoutSecond > 3600 {
		return gerror.New("jobCenter.heartbeatTimeoutSeconds 必须在 5 到 3600 之间")
	}
	if config.LongPollTimeoutSecond < 0 || config.LongPollTimeoutSecond > 60 {
		return gerror.New("jobCenter.longPollTimeoutSeconds 必须在 0 到 60 之间")
	}
	if config.MisfireCatchUpLimit < 1 || config.MisfireCatchUpLimit > 1000 {
		return gerror.New("jobCenter.misfireCatchUpLimit 必须在 1 到 1000 之间")
	}
	if config.LogChunkMaxBytes < 1024 || config.LogChunkMaxBytes > 1048576 {
		return gerror.New("jobCenter.logChunkMaxBytes 必须在 1024 到 1048576 之间")
	}
	if config.TerminalLogGraceSecond < 0 || config.TerminalLogGraceSecond > 3600 {
		return gerror.New("jobCenter.terminalLogGraceSeconds 必须在 0 到 3600 之间")
	}
	s.configMu.Lock()
	s.config = config
	s.configMu.Unlock()
	return nil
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
	var route struct {
		Id         string `json:"id"`
		SchemaMode string `json:"schema_mode"`
		SchemaName string `json:"schema_name"`
	}
	if err := optionalScanError(dbmodel.Public(ctx, dao.Tenant).
		Fields("id,schema_mode,schema_name").Where(do.Tenant{Id: tenantId}).Scan(&route)); err != nil {
		return err
	}
	if route.Id == "" {
		return gerror.New("租户不存在")
	}
	schemaName := "shared"
	if strings.TrimSpace(route.SchemaMode) == "isolated" {
		if !tenantSchemaPattern.MatchString(route.SchemaName) {
			return gerror.New("无效的租户 schema")
		}
		schemaName = route.SchemaName
	} else if route.SchemaMode != "" && route.SchemaMode != "shared" {
		return gerror.New("无效的租户 schema 模式")
	}
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(txCtx, "SELECT set_config('app.tenant_id',$1,true)", route.Id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, "SET LOCAL search_path TO "+schemaName+", public"); err != nil {
			return err
		}
		// HTTP 请求里开启的租户事务与请求事务一样设置语句超时；调度、告警投递等后台上下文没有标记，不受影响。
		if err := tenancy.ApplyStatementTimeoutTx(txCtx, tx); err != nil {
			return err
		}
		return fn(txCtx, tx)
	})
}

func validateActiveTenantStatus(status int) error {
	if status != consts.TenantStatusEnabled {
		return credentialError("凭证所属租户不可用")
	}
	return nil
}

func ensureActiveTenant(ctx context.Context, tenantId string) error {
	var row struct {
		Status int `json:"status"`
	}
	if err := optionalScanError(dbmodel.Public(ctx, dao.Tenant).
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

func parsePositiveInt64(value, name string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, inputErrorf("%s 无效", name)
	}
	return parsed, nil
}

func parseNonNegativeInt64(value, name string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed < 0 {
		return 0, inputErrorf("%s 无效", name)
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
	if err := dbmodel.Public(ctx, dao.Tenant).Fields("id").
		Where(do.Tenant{Status: consts.TenantStatusEnabled}).Order("id ASC").Scan(&rows); err != nil {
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
			g.Log().Errorf(ctx, "任务中心租户批处理失败 operation=%s tenant=%s", operation, tenantId)
			failures = append(failures, fmt.Errorf("%s tenant %s failed", operation, tenantId))
		}
	}
	return errors.Join(failures...)
}

// runTenantBatchConcurrently 与 runTenantBatch 语义相同，但最多同时处理 concurrency 个租户，
// 一个租户的慢操作不会推迟其他租户。失败汇总按租户顺序排列，只含操作名和租户 ID。
func runTenantBatchConcurrently(ctx context.Context, operation string, tenantIds []string, concurrency int, fn func(string) error) error {
	concurrency = max(1, min(concurrency, len(tenantIds)))
	failures := make([]error, len(tenantIds))
	slots := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for index, tenantId := range tenantIds {
		slots <- struct{}{}
		wg.Add(1)
		go func(index int, tenantId string) {
			defer func() {
				<-slots
				wg.Done()
			}()
			if err := fn(tenantId); err != nil {
				g.Log().Errorf(ctx, "任务中心租户批处理失败 operation=%s tenant=%s", operation, tenantId)
				failures[index] = fmt.Errorf("%s tenant %s failed", operation, tenantId)
			}
		}(index, tenantId)
	}
	wg.Wait()
	return errors.Join(failures...)
}
