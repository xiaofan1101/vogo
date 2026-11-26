package jobcenter

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/security/jobpayload"
	"vogo/utility"
)

// useJobPayloadTestKey 设置任务载荷加密测试密钥；需要加解密任务参数的 PG 用例先调用它。
func useJobPayloadTestKey(t *testing.T) {
	t.Helper()
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("a", 32))
}

// insertTaskEnvironmentTx 创建一个启用的运行环境及其 Task Agent 配置，返回环境 ID。
func insertTaskEnvironmentTx(ctx context.Context, tx gdb.TX, trusted bool) (int64, error) {
	environmentID := utility.GenID()
	code := fmt.Sprintf("r7e-env-%d", environmentID)
	if _, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{
		Id: environmentID, TenantId: consts.DefaultTenantId, Code: code, Name: code, Status: "enabled",
	}).Insert(); err != nil {
		return 0, err
	}
	_, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(do.AgentConfiguration{
		Id: utility.GenID(), TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: environmentID, AgentType: "task",
		RouteStrategy: "round_robin", BlockStrategy: "serial", MaxConcurrency: 100, TrustedExecution: trusted, Status: "enabled",
	}).Insert()
	return environmentID, err
}

type testJob struct {
	EnvironmentID int64
	DeptID        int64
	HandlerType   string
	ShardCount    int
	ScheduleType  string
	Cron          string
	Misfire       string
	APITrigger    bool
	Params        map[string]any
}

// insertTestJobTx 创建一个启用的任务，处理器参数按真实格式加密，返回任务 ID。
func insertTestJobTx(ctx context.Context, tx gdb.TX, job testJob) (int64, error) {
	jobID := utility.GenID()
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return 0, err
	}
	params := job.Params
	if params == nil {
		params = map[string]any{"url": "https://example.invalid", "headers": map[string]any{"Authorization": "Bearer secret"}}
		if requiresTrustedExecution(job.HandlerType) {
			params = map[string]any{"script": "echo ok"}
		}
	}
	encrypted, err := jobpayload.EncryptJSONObject(key, consts.DefaultTenantId, jobID, jobpayload.PurposeJobHandlerParams, params)
	if err != nil {
		return 0, err
	}
	scheduleType, misfire := job.ScheduleType, job.Misfire
	if scheduleType == "" {
		scheduleType = "none"
	}
	if misfire == "" {
		misfire = "ignore"
	}
	code := fmt.Sprintf("r7e-job-%d", jobID)
	_, err = dao.JobDefinition.Ctx(ctx).TX(tx).Data(do.JobDefinition{
		Id: jobID, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: job.EnvironmentID, DeptId: job.DeptID,
		Code: code, Name: code, HandlerType: job.HandlerType, HandlerParams: gjson.New(encrypted),
		ScheduleType: scheduleType, CronExpression: job.Cron, MisfirePolicy: misfire,
		RouteStrategy: "inherit", BlockStrategy: "inherit", ShardCount: max(job.ShardCount, 1), MaxConcurrency: 1,
		Status: "enabled", ApiTriggerEnabled: job.APITrigger,
	}).Insert()
	return jobID, err
}

// insertActiveExecutionsTx 直接写入 count 个排队中的执行（每个 shardsEach 个排队分片），用于把租户配额占满。
func insertActiveExecutionsTx(ctx context.Context, tx gdb.TX, jobID, environmentID int64, count, shardsEach int) error {
	// 批量 ID 远离后续 GenID 的取值区间，避免与用例中真实触发生成的 ID 冲突。
	base := utility.GenID() + 1<<40
	if _, err := tx.ExecContext(ctx, `INSERT INTO job_execution
		(id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status)
		SELECT $1::bigint+g,'default',$2::bigint,$3::bigint,'r7e-quota','r7e-quota','manual','r7e-quota:'||($1::bigint+g),'queued'
		FROM generate_series(1,$4::int) g`, base, jobID, environmentID, count); err != nil {
		return err
	}
	if shardsEach <= 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO job_execution_shard
		(id,tenant_id,execution_id,shard_index,shard_total,status)
		SELECT $1::bigint+$3::int+1+(e-1)*$2::int+s,'default',$1::bigint+e,s,$2::int,'queued'
		FROM generate_series(1,$3::int) e CROSS JOIN generate_series(0,$2::int-1) s`, base, shardsEach, count)
	return err
}
