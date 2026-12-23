package cron

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/robfig/cron/v3"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/servernode"
	"vogo/utility/snowflake"
)

const (
	cronRunning      = 0
	cronSucceeded    = 1
	cronFailed       = 2
	cronQueued       = 3
	cronCancelled    = 4
	cronUnknown      = 5
	cronWorkerLimit  = 4
	cronBatchLimit   = 50
	cronQueueLimit   = 100
	cronLeaseSeconds = 30
	cronRunTimeout   = 30 * time.Minute
)

var (
	cronScheduleParser   = cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
	cronRequestIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,80}$`)
	// errCronLeaseLost 表示执行权已失效；写进执行日志时存编码，读出时按查看人的语言渲染。
	errCronLeaseLost = inputerror.Internal("cron.lease_lost")
)

// 系统写进执行日志 error 列的原因编码，text_params 写空对象。
const (
	cronRunInterruptedKey       = "cron.run_interrupted"
	cronRunTaskChangedKey       = "cron.run_cancelled_task_changed"
	cronRunDefinitionChangedKey = "cron.run_cancelled_definition_changed"
	cronRunResultUnconfirmedKey = "cron.result_unconfirmed"
)

type cronDefinition struct {
	Id                int64       `json:"id"`
	Name              string      `json:"name"`
	InvokeTarget      string      `json:"invoke_target"`
	CronExpression    string      `json:"cron_expression"`
	MisfirePolicy     int         `json:"misfire_policy"`
	Concurrent        bool        `json:"concurrent"`
	Status            int         `json:"status"`
	DefinitionVersion int64       `json:"definition_version"`
	NextTriggerAt     *gtime.Time `json:"next_trigger_at"`
}

type cronExecution struct {
	Id                int64       `json:"id"`
	TenantId          string      `json:"tenant_id"`
	TaskId            int64       `json:"task_id"`
	DefinitionVersion int64       `json:"definition_version"`
	TaskName          string      `json:"task_name"`
	InvokeTarget      string      `json:"invoke_target"`
	TriggerKind       string      `json:"trigger_kind"`
	RequestId         string      `json:"request_id"`
	Status            int         `json:"status"`
	LeaseOwner        string      `json:"lease_owner"`
	TimeoutAt         *gtime.Time `json:"timeout_at"`
	RetryOf           int64       `json:"retry_of"`
}

const cronDefinitionFields = "id,name,invoke_target,cron_expression,misfire_policy,concurrent,status,definition_version,next_trigger_at"
const cronExecutionFields = "id,tenant_id,task_id,definition_version,task_name,invoke_target,trigger_kind,request_id,status,lease_owner,timeout_at,retry_of"

// A late occurrence keeps its persisted timestamp as its idempotency key. A
// restart only initializes unscheduled definitions; it never invents a run.
func planCronSchedule(expression string, policy int, first, now time.Time) (time.Time, time.Time, error) {
	if policy != 0 && policy != 1 {
		return time.Time{}, time.Time{}, inputerror.Invalid("cron.misfire_policy_invalid")
	}
	schedule, err := cronScheduleParser.Parse(strings.TrimSpace(expression))
	if err != nil {
		return time.Time{}, time.Time{}, inputerror.Invalid("cron.expression_invalid")
	}
	if first.After(now) {
		return time.Time{}, first, nil
	}
	// 表达式按系统时区解释（time.Local 随 system.timezone 更新），不受数据库会话时区影响，与编辑时的预览一致。
	next := schedule.Next(now.In(time.Local))
	if next.IsZero() {
		return time.Time{}, time.Time{}, inputerror.Invalid("cron.expression_no_next_run")
	}
	if first.IsZero() || (policy == 0 && now.Sub(first) > 2*time.Second) {
		return time.Time{}, next, nil
	}
	return first, next, nil
}

func cronRunMatchesDefinition(run cronExecution, task cronDefinition) bool {
	return task.Id > 0 && run.TaskId == task.Id && run.DefinitionVersion == task.DefinitionVersion &&
		(run.TriggerKind != "scheduled" || task.Status == consts.StatusEnabled)
}

func cronRequireOne(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return errCronLeaseLost
	}
	return nil
}

func cronDefinitionTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (cronDefinition, error) {
	var row cronDefinition
	err := tx.Ctx(ctx).Raw("SELECT "+cronDefinitionFields+" FROM sys_cron WHERE tenant_id=$1 AND id=$2 AND deleted_at IS NULL FOR UPDATE", tenant, id).Scan(&row)
	if pgmodel.IsNoRows(err) {
		err = nil
	}
	return row, err
}

func insertCronExecutionTx(ctx context.Context, tx gdb.TX, tenant string, task cronDefinition, kind, requestID string, scheduledAt any, retryOf int64) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO sys_cron_log
		(id,tenant_id,task_id,definition_version,task_name,invoke_target,status,trigger_kind,request_id,scheduled_at,retry_of)
		VALUES ($1,$2,$3,$4,$5,$6,3,$7,$8,$9,$10)
		ON CONFLICT (tenant_id,request_id) DO NOTHING`, snowflake.GenID(), tenant, task.Id, task.DefinitionVersion, task.Name, task.InvokeTarget, kind, requestID, scheduledAt, retryOf)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil || rows == 1 {
		return err
	}
	var existing cronExecution
	if err := tx.Ctx(ctx).Raw("SELECT "+cronExecutionFields+" FROM sys_cron_log WHERE tenant_id=$1 AND request_id=$2", tenant, requestID).Scan(&existing); err != nil {
		return err
	}
	if existing.TaskId != task.Id || existing.TriggerKind != kind || existing.RetryOf != retryOf {
		return inputerror.Invalid("cron.request_id_used")
	}
	return nil
}

func (s *CronEngineService) scheduleDueCronTx(ctx context.Context, tx gdb.TX, tenant string, now time.Time) error {
	var tasks []cronDefinition
	if err := tx.Ctx(ctx).Raw("SELECT "+cronDefinitionFields+` FROM sys_cron
		WHERE tenant_id=$1 AND status=1 AND deleted_at IS NULL AND (next_trigger_at IS NULL OR next_trigger_at<=NOW())
		ORDER BY next_trigger_at NULLS FIRST,id FOR UPDATE SKIP LOCKED LIMIT $2`, tenant, cronBatchLimit).Scan(&tasks); err != nil {
		return err
	}
	for _, task := range tasks {
		if err := s.validateDueCronTask(ctx, tenant, task); err != nil {
			// 一个配置无效的任务（例如处理器已下线）不能让同一批的其他任务停摆：记录原因并推迟一小时再检查，
			// 管理员修正或停用后恢复正常。
			g.Log().Errorf(ctx, "定时任务配置无效，推迟调度 tenant=%s task=%d error=%s", tenant, task.Id, safelog.DiagnosticError(err))
			if err := cronRequireOne(tx.ExecContext(ctx, `UPDATE sys_cron SET next_trigger_at=$3 WHERE tenant_id=$1 AND id=$2 AND definition_version=$4`,
				tenant, task.Id, now.Add(invalidCronTaskRetryDelay), task.DefinitionVersion)); err != nil {
				return err
			}
			continue
		}
		var first time.Time
		if task.NextTriggerAt != nil {
			first = task.NextTriggerAt.Time
		}
		due, next, err := planCronSchedule(task.CronExpression, task.MisfirePolicy, first, now)
		if err != nil {
			return err
		}
		if !due.IsZero() {
			count, err := tx.Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_cron_log WHERE tenant_id=$1 AND task_id=$2 AND status IN(0,3)`, tenant, task.Id).Value()
			if err != nil {
				return err
			}
			if count.Int() < cronQueueLimit && (task.Concurrent || count.Int() == 0) {
				key := fmt.Sprintf("scheduled:%d:%d:%d", task.Id, task.DefinitionVersion, due.UnixNano())
				if err := insertCronExecutionTx(ctx, tx, tenant, task, "scheduled", key, due, 0); err != nil {
					return err
				}
			}
		}
		if err := cronRequireOne(tx.ExecContext(ctx, `UPDATE sys_cron SET next_trigger_at=$3 WHERE tenant_id=$1 AND id=$2 AND definition_version=$4`, tenant, task.Id, next, task.DefinitionVersion)); err != nil {
			return err
		}
	}
	return nil
}

func recoverCronExecutionsTx(ctx context.Context, tx gdb.TX, tenant string) error {
	// An expired running lease is not evidence that an external side effect did
	// not happen. Preserve it for review; never replay that occurrence blindly.
	_, err := tx.ExecContext(ctx, `WITH expired AS (
		SELECT id FROM sys_cron_log WHERE tenant_id=$1 AND status=0 AND lease_until<=NOW()
		ORDER BY lease_until,id FOR UPDATE SKIP LOCKED LIMIT $2)
		UPDATE sys_cron_log l SET status=5,error=$3,text_params='{}'::jsonb,finished_at=NOW(),lease_until=NULL
		FROM expired e WHERE l.tenant_id=$1 AND l.id=e.id AND l.status=0`, tenant, cronBatchLimit, cronRunInterruptedKey)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `WITH stale AS (
		SELECT l.id FROM sys_cron_log l WHERE l.tenant_id=$1 AND l.status=3 AND
		(l.cancel_requested OR NOT EXISTS (SELECT 1 FROM sys_cron c WHERE c.tenant_id=l.tenant_id AND c.id=l.task_id
		AND c.deleted_at IS NULL AND c.definition_version=l.definition_version AND (l.trigger_kind<>'scheduled' OR c.status=1)))
		ORDER BY l.created_at,l.id FOR UPDATE SKIP LOCKED LIMIT $2)
		UPDATE sys_cron_log l SET status=4,error=$3,text_params='{}'::jsonb,finished_at=NOW()
		FROM stale s WHERE l.tenant_id=$1 AND l.id=s.id AND l.status=3`, tenant, cronBatchLimit, cronRunTaskChangedKey)
	return err
}

func claimCronExecutionTx(ctx context.Context, tx gdb.TX, tenant string) (cronExecution, error) {
	var task cronDefinition
	// Lock definition before execution, matching edits/cancellation lock order.
	err := tx.Ctx(ctx).GetScan(&task, "SELECT "+cronDefinitionFields+` FROM sys_cron c
		WHERE c.tenant_id=$1 AND c.deleted_at IS NULL
		AND EXISTS (SELECT 1 FROM sys_cron_log l WHERE l.tenant_id=c.tenant_id AND l.task_id=c.id AND l.status=3)
		AND (c.concurrent OR NOT EXISTS (SELECT 1 FROM sys_cron_log a WHERE a.tenant_id=c.tenant_id AND a.task_id=c.id AND a.status=0))
		ORDER BY (SELECT MIN(q.created_at) FROM sys_cron_log q WHERE q.tenant_id=c.tenant_id AND q.task_id=c.id AND q.status=3),c.id
		FOR UPDATE OF c SKIP LOCKED LIMIT 1`, tenant)
	if err != nil && !pgmodel.IsNoRows(err) {
		return cronExecution{}, err
	}
	if task.Id == 0 {
		return cronExecution{}, nil
	}
	var run cronExecution
	err = tx.Ctx(ctx).GetScan(&run, "SELECT "+cronExecutionFields+` FROM sys_cron_log
		WHERE tenant_id=$1 AND task_id=$2 AND status=3 ORDER BY created_at,id FOR UPDATE SKIP LOCKED LIMIT 1`, tenant, task.Id)
	if err != nil && !pgmodel.IsNoRows(err) {
		return run, err
	}
	if run.Id == 0 {
		return run, nil
	}
	if !cronRunMatchesDefinition(run, task) {
		err = cronRequireOne(tx.ExecContext(ctx, `UPDATE sys_cron_log SET status=4,error=$3,text_params='{}'::jsonb,finished_at=NOW()
			WHERE tenant_id=$1 AND id=$2 AND status=3`, tenant, run.Id, cronRunDefinitionChangedKey))
		return cronExecution{}, err
	}
	run.LeaseOwner = fmt.Sprint(snowflake.GenID())
	run.TimeoutAt = gtime.New(time.Now().Add(cronRunTimeout))
	// 记下是哪个 Server 节点在跑，节点详情按它列运行中的任务；没领节点号的进程（测试）不记。
	var serverNodeID any
	if identity, ok := servernode.Current(); ok {
		serverNodeID = identity.NodeID
	}
	err = cronRequireOne(tx.ExecContext(ctx, `UPDATE sys_cron_log SET status=0,started_at=NOW(),lease_owner=$3,
		lease_until=NOW()+($4*INTERVAL '1 second'),timeout_at=$5,server_node_id=$6
		WHERE tenant_id=$1 AND id=$2 AND status=3 AND NOT cancel_requested`, tenant, run.Id, run.LeaseOwner, cronLeaseSeconds, run.TimeoutAt, serverNodeID))
	return run, err
}

func cancelCronExecutionsTx(ctx context.Context, tx gdb.TX, tenant string, taskID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE sys_cron_log SET cancel_requested=true,
		status=CASE WHEN status=3 THEN 4 ELSE status END,
		error=CASE WHEN status=3 THEN $3 ELSE error END,
		text_params=CASE WHEN status=3 THEN '{}'::jsonb ELSE text_params END,
		finished_at=CASE WHEN status=3 THEN NOW() ELSE finished_at END
		WHERE tenant_id=$1 AND task_id=$2 AND status IN(0,3)`, tenant, taskID, cronRunTaskChangedKey)
	return err
}

// invalidCronTaskRetryDelay 是配置无效的任务再次检查前的等待时间。
const invalidCronTaskRetryDelay = time.Hour

func (s *CronEngineService) validateDueCronTask(ctx context.Context, tenant string, task cronDefinition) error {
	if err := validateCronInvocationScope(tenant, task.InvokeTarget); err != nil {
		return err
	}
	return s.ValidateTask(ctx, task.InvokeTarget, task.CronExpression)
}
