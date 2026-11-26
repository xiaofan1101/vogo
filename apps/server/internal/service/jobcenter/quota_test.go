package jobcenter

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	jobmodel "vogo/internal/model/jobcenter"
)

func scheduledJobInput(scheduleType, cron string, interval, shards int) jobmodel.JobSaveInput {
	return jobmodel.JobSaveInput{
		EnvironmentId: 1, Code: "quota", Name: "quota", ScheduleType: scheduleType, CronExpression: cron,
		IntervalSeconds: interval, Timezone: "Asia/Shanghai", MisfirePolicy: "ignore",
		HandlerType: "http", HandlerParams: map[string]any{"url": "https://example.com/job"},
		ShardCount: shards, MaxConcurrency: 1,
	}
}

// 修复前 validateJobSave 只要求 shardCount >= 1，接口允许 10000 片，秒级 Cron 与 1 秒间隔都能保存。
func TestValidateJobSaveCapsShardsAndScheduleFrequency(t *testing.T) {
	if err := validateJobSave(scheduledJobInput("none", "", 0, maxJobShardCount)); err != nil {
		t.Fatalf("%d shards must be accepted: %v", maxJobShardCount, err)
	}
	if err := validateJobSave(scheduledJobInput("none", "", 0, maxJobShardCount+1)); err == nil {
		t.Fatalf("%d shards must be rejected", maxJobShardCount+1)
	}
	rejected := []jobmodel.JobSaveInput{
		scheduledJobInput("cron", "* * * * * *", 0, 1),
		scheduledJobInput("cron", "*/5 * * * * *", 0, 1),
		scheduledJobInput("cron", "0,5 * * * * *", 0, 1),
		scheduledJobInput("cron", "2,58 * * * * *", 0, 1), // 跨分钟只隔 4 秒
		scheduledJobInput("cron", "@every 5s", 0, 1),
		scheduledJobInput("fixed_interval", "", 9, 1),
		scheduledJobInput("fixed_delay", "", 1, 1),
	}
	for _, input := range rejected {
		if err := validateJobSave(input); err == nil {
			t.Fatalf("schedule %s %q/%d below the minimum interval was accepted", input.ScheduleType, input.CronExpression, input.IntervalSeconds)
		}
	}
	accepted := []jobmodel.JobSaveInput{
		scheduledJobInput("cron", "*/10 * * * * *", 0, 1),
		scheduledJobInput("cron", "0 */5 * * * *", 0, 1),
		scheduledJobInput("cron", "0 * * * * *", 0, 1),
		scheduledJobInput("cron", "@every 10s", 0, 1),
		scheduledJobInput("cron", "@hourly", 0, 1),
		scheduledJobInput("fixed_interval", "", minScheduleIntervalSeconds, 1),
		scheduledJobInput("fixed_delay", "", 60, 1),
	}
	for _, input := range accepted {
		if err := validateJobSave(input); err != nil {
			t.Fatalf("schedule %s %q/%d must be accepted: %v", input.ScheduleType, input.CronExpression, input.IntervalSeconds, err)
		}
	}
}

// 配额锁必须是触发入口事务里的第一把锁，否则与只锁任务行的事务（Agent 完成、依赖触发）可能形成锁环；
// 分片和尝试必须批量写入，不能在持锁事务里逐片 INSERT。
func TestTriggerEntryPointsLockQuotaFirstAndInsertShardsInBatches(t *testing.T) {
	for _, check := range []struct{ file, function, rowLock string }{
		{"execution.go", "func (s *Service) triggerJob(", "LockUpdate()"},
		{"agent.go", "func (s *Service) TriggerAPI(", "LockUpdate()"},
		{"scheduler.go", "func (s *Service) scheduleDueJobsTx(", "buildLockDueJobsSQL()"},
	} {
		source := readJobCenterServiceSource(t, check.file)
		start := strings.Index(source, check.function)
		if start < 0 {
			t.Fatalf("%s is missing", check.function)
		}
		body := source[start:]
		lockAt, rowAt := strings.Index(body, "lockTenantJobQuotaTx("), strings.Index(body, check.rowLock)
		if lockAt < 0 || rowAt < 0 || lockAt > rowAt {
			t.Fatalf("%s must take the tenant quota lock before locking job rows", check.function)
		}
	}
	execution := readJobCenterServiceSource(t, "execution.go")
	start := strings.Index(execution, "func insertQueuedShardsTx(")
	end := strings.Index(execution, "func (s *Service) routeAgents(")
	if start < 0 || end <= start || strings.Count(execution[start:end], ".Batch(executionInsertBatchSize).Insert()") != 2 {
		t.Fatal("shards and attempts must be written with batched inserts")
	}
	if strings.Contains(execution[start:end], "for shardIndex") && strings.Count(execution[start:end], ".Insert()") != 2 {
		t.Fatal("shard creation must not insert row by row")
	}
}

func TestSchedulerTenantBudgetStopsByCountOrTime(t *testing.T) {
	started := time.Now()
	if (schedulerTenantBudget{startedAt: started}).exhausted(started) {
		t.Fatal("a fresh budget must not be exhausted")
	}
	if !(schedulerTenantBudget{startedAt: started, created: schedulerTenantExecutionBudget}).exhausted(started) {
		t.Fatal("the execution budget must stop further scheduling in this tick")
	}
	if !(schedulerTenantBudget{startedAt: started}).exhausted(started.Add(schedulerTenantTimeBudget)) {
		t.Fatal("the time budget must stop further scheduling in this tick")
	}
}

// 一个租户的投递卡住时，其他租户仍要在同一轮内完成。修复前告警投递按租户串行。
func TestTenantBatchConcurrentlyDoesNotWaitForSlowTenant(t *testing.T) {
	release := make(chan struct{})
	var once sync.Once
	done := make(chan error, 1)
	go func() {
		done <- runTenantBatchConcurrently(context.Background(), "test", []string{"slow", "fast", "failing"}, 2, func(tenant string) error {
			switch tenant {
			case "slow":
				<-release
			case "fast":
				once.Do(func() { close(release) })
			case "failing":
				return errors.New("must-not-leak")
			}
			return nil
		})
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "failing") || strings.Contains(err.Error(), "must-not-leak") {
			t.Fatalf("failure summary = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a slow tenant blocked the other tenants in the batch")
	}
}
