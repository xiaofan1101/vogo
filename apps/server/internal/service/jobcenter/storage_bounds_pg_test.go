package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// insertRecentFinishedExecutionsTx 写入 count 个刚刚创建并已成功结束的执行，每个记 shardsEach 个分片。
// 它们不占未结束配额，只占新建执行的速率配额。
func insertRecentFinishedExecutionsTx(ctx context.Context, tx gdb.TX, jobID, environmentID int64, count, shardsEach int) error {
	base := utility.GenID() + 1<<41
	_, err := tx.ExecContext(ctx, `INSERT INTO job_execution
		(id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,total_shards,finished_at)
		SELECT $1::bigint+g,'default',$2::bigint,$3::bigint,'r9a-rate','r9a-rate','manual','r9a-rate:'||($1::bigint+g),'succeeded',$5::int,NOW()
		FROM generate_series(1,$4::int) g`, base, jobID, environmentID, count, shardsEach)
	return err
}

func triggerJobForTest(ctx context.Context, jobID, operatorID int64) (int64, error) {
	output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: jobID, OperatorId: operatorID})
	if err != nil {
		return 0, err
	}
	return output.ExecutionId, nil
}

func setJobBlockStrategyTx(ctx context.Context, tx gdb.TX, jobID int64, strategy string) error {
	_, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: jobID}).
		Data(do.JobDefinition{BlockStrategy: strategy}).Update()
	return err
}

// 修复前取消、重试的原因没有长度上限，会原样写进执行、全部未结束的分片和尝试以及重试的触发参数。
func TestExecutionActionsRejectOversizedReasonPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: 3})
		if err != nil {
			return err
		}
		executionID, err := triggerJobForTest(ctx, job, f.Actor)
		if err != nil {
			return err
		}
		oversized := strings.Repeat("因", 501)
		if err = JobCenter().ExecutionCancel(ctx, jobmodel.ExecutionActionInput{Id: executionID, Reason: oversized, OperatorId: f.Actor}); err == nil {
			return errors.New("cancel accepted an oversized reason")
		}
		var execution entity.JobExecution
		if err = dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, Id: executionID}).Scan(&execution); err != nil {
			return err
		}
		if execution.Status != jobmodel.ExecutionStatusQueued || execution.ErrorMessage != "" {
			return fmt.Errorf("rejected cancel changed the execution: status %s error %d runes", execution.Status, utf8.RuneCountInString(execution.ErrorMessage))
		}
		if err = JobCenter().ExecutionCancel(ctx, jobmodel.ExecutionActionInput{Id: executionID, Reason: "stop", OperatorId: f.Actor}); err != nil {
			return fmt.Errorf("cancel with a short reason failed: %w", err)
		}
		if _, err = JobCenter().ExecutionRetry(ctx, jobmodel.ExecutionActionInput{Id: executionID, Reason: oversized, OperatorId: f.Actor}); err == nil {
			return errors.New("retry accepted an oversized reason")
		}
		count, err := countJobExecutionsTx(ctx, tx, job)
		if err != nil {
			return err
		}
		if count != 1 {
			return fmt.Errorf("rejected retry created executions, job now has %d", count)
		}
		return nil
	})
}

// 修复前执行列表和详情原样返回执行、分片和尝试的错误文本，长错误按页、按分片被成倍放大。
func TestExecutionListAndDetailTruncateErrorTextPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		executionID, err := triggerJobForTest(ctx, job, f.Actor)
		if err != nil {
			return err
		}
		longError := strings.Repeat("错", 20000)
		for _, table := range []string{"job_execution", "job_execution_shard", "job_execution_attempt"} {
			column := "execution_id"
			if table == "job_execution" {
				column = "id"
			}
			if _, err = tx.ExecContext(ctx, "UPDATE "+table+" SET error_message=$1 WHERE tenant_id='default' AND "+column+"=$2", longError, executionID); err != nil {
				return err
			}
		}
		const limit = 512
		check := func(where, text string) error {
			if runes := utf8.RuneCountInString(text); runes == 0 || runes > limit {
				return fmt.Errorf("%s returned %d error runes, want 1..%d", where, runes, limit)
			}
			return nil
		}
		list, err := JobCenter().ExecutionList(ctx, jobmodel.ExecutionListInput{PageInput: jobmodel.PageInput{Page: 1, PageSize: 20}, JobId: job})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 {
			return fmt.Errorf("list returned %d executions, want 1", len(list.Items))
		}
		if err = check("list", list.Items[0].Error); err != nil {
			return err
		}
		detail, err := JobCenter().ExecutionDetail(ctx, executionID)
		if err != nil {
			return err
		}
		if len(detail.Shards) != 1 || len(detail.Attempts) != 1 {
			return fmt.Errorf("detail returned %d shards and %d attempts", len(detail.Shards), len(detail.Attempts))
		}
		if err = check("detail", detail.Error); err != nil {
			return err
		}
		if err = check("detail shard", detail.Shards[0].Error); err != nil {
			return err
		}
		return check("detail attempt", detail.Attempts[0].Error)
	})
}

// 修复前 discard_later 跳过和 cover_early 覆盖产生的执行不计配额：活动执行数始终很低，每次触发都照样写入一条执行。
func TestTriggerRateQuotaCountsSkippedAndCoveredExecutionsPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		discard, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		cover, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		if err = setJobBlockStrategyTx(ctx, tx, discard, "discard_later"); err != nil {
			return err
		}
		if err = setJobBlockStrategyTx(ctx, tx, cover, "cover_early"); err != nil {
			return err
		}
		if _, err = triggerJobForTest(ctx, discard, f.Actor); err != nil {
			return err
		}
		covered, err := triggerJobForTest(ctx, cover, f.Actor)
		if err != nil {
			return err
		}
		// 两个活动执行加上 598 个刚结束的执行，正好用满一分钟 600 次的速率配额。
		if err = insertRecentFinishedExecutionsTx(ctx, tx, utility.GenID(), environment, 598, 1); err != nil {
			return err
		}
		for name, jobID := range map[string]int64{"discard_later": discard, "cover_early": cover} {
			if _, err = triggerJobForTest(ctx, jobID, f.Actor); err == nil {
				return fmt.Errorf("%s trigger wrote an execution beyond the tenant execution rate quota", name)
			} else if !isJobQuotaExceeded(err) {
				return fmt.Errorf("%s rate rejection must be a quota error, got %v", name, err)
			}
			count, countErr := countJobExecutionsTx(ctx, tx, jobID)
			if countErr != nil {
				return countErr
			}
			if count != 1 {
				return fmt.Errorf("%s job has %d executions after a rejected trigger, want 1", name, count)
			}
		}
		status, err := executionStatusTx(ctx, tx, covered)
		if err != nil {
			return err
		}
		if status != jobmodel.ExecutionStatusQueued {
			return fmt.Errorf("a rejected cover_early trigger must not cancel the running execution, got %s", status)
		}
		return nil
	})
}

// 修复前分片总量只按未结束分片计：大分片执行结束得快时，每分钟可以无限新建分片。
func TestTriggerRateQuotaBoundsShardsPerWindowPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		const headroom = 500
		// 19 个刚结束的执行各 500 片：窗口内已有 9500 片，再新建 500 片恰好用满。
		if err = insertRecentFinishedExecutionsTx(ctx, tx, utility.GenID(), environment, 19, headroom); err != nil {
			return err
		}
		tooLarge, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: headroom + 1})
		if err != nil {
			return err
		}
		fits, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: headroom})
		if err != nil {
			return err
		}
		if _, err = triggerJobForTest(ctx, tooLarge, f.Actor); err == nil {
			return errors.New("trigger exceeded the tenant shard rate quota")
		} else if !isJobQuotaExceeded(err) {
			return fmt.Errorf("shard rate rejection must be a quota error, got %v", err)
		}
		if _, err = triggerJobForTest(ctx, fits, f.Actor); err != nil {
			return fmt.Errorf("a trigger that exactly fills the shard rate quota must succeed: %w", err)
		}
		return nil
	})
}

// 修复前日志接口按条数分页，一页最多 1000 块、每块 64 KiB，单次响应可达 64 MiB。
func TestExecutionLogsPageIsBoundedByBytesPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		executionID, err := triggerJobForTest(ctx, job, f.Actor)
		if err != nil {
			return err
		}
		var attempt entity.JobExecutionAttempt
		if err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: executionID}).Scan(&attempt); err != nil {
			return err
		}
		const chunks, chunkBytes = 40, 64 * 1024
		if _, err = tx.ExecContext(ctx, `INSERT INTO job_log_chunk (id,tenant_id,execution_id,shard_id,attempt_id,seq,content)
			SELECT $1::bigint+g,'default',$2::bigint,$3::bigint,$4::bigint,g,repeat('a',$5::int) FROM generate_series(1,$6::int) g`,
			utility.GenID()+1<<41, executionID, attempt.ShardId, attempt.Id, chunkBytes, chunks); err != nil {
			return err
		}
		const pageBytes = 1 << 20
		seen := make(map[int64]struct{}, chunks)
		cursor := ""
		for page := 0; page < chunks; page++ {
			output, logsErr := JobCenter().ExecutionLogs(ctx, jobmodel.ExecutionLogsInput{ExecutionId: executionID, Cursor: cursor, Limit: 1000})
			if logsErr != nil {
				return logsErr
			}
			total := 0
			for _, item := range output.Items {
				total += len(item.Content)
				if _, duplicate := seen[item.Seq]; duplicate {
					return fmt.Errorf("log seq %d returned twice", item.Seq)
				}
				seen[item.Seq] = struct{}{}
			}
			if total > pageBytes {
				return fmt.Errorf("page %d returned %d content bytes, want at most %d", page, total, pageBytes)
			}
			if page == 0 && !output.HasMore {
				return errors.New("a byte-limited first page must report hasMore")
			}
			cursor = output.NextCursor
			if !output.HasMore {
				break
			}
		}
		if len(seen) != chunks {
			return fmt.Errorf("paging returned %d chunks, want %d", len(seen), chunks)
		}
		return nil
	})
}

// 修复前同一租户的过期执行每 10 分钟只删 1000 条，最大产生速度远高于清理速度。
func TestMaintenanceDrainsExpiredExecutionsBeyondOneBatchPostgres(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	jobID := utility.GenID()
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_execution WHERE tenant_id='default' AND job_id=$1", jobID)
	}
	cleanup()
	t.Cleanup(cleanup)
	const expired = 2500
	old := time.Now().UTC().AddDate(0, 0, -400)
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.job_execution
		(id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,finished_at,created_at,updated_at)
		SELECT $1::bigint+g,'default',$1::bigint,1,'r9a-drain','r9a-drain','manual','r9a-drain:'||($1::bigint+g),'succeeded',$2,$2,$2
		FROM generate_series(1,$3::int) g`, jobID, old, expired); err != nil {
		t.Fatal(err)
	}
	config := defaultMaintenanceRuntimeConfig()
	if err := (&Service{}).cleanupJobData(ctx, config, 5, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	remaining, err := g.DB().GetCount(ctx, "SELECT COUNT(*) FROM shared.job_execution WHERE tenant_id='default' AND job_id=$1", jobID)
	if err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("one maintenance run left %d of %d expired executions (batch size %d)", remaining, expired, config.BatchSize)
	}
}

// 修复前 Agent 写日志没有累计上限：一个尝试可以无限追加日志块。修复后超出上限的日志块被丢弃，
// 只记一条截断提示，Agent 收到成功响应、不会把丢弃的日志块转入死信重试。
func TestAgentLogsStopAtAttemptByteLimitPostgres(t *testing.T) {
	fixture := newLeasedLogFixture(t, 1)
	ctx := context.Background()
	attempt := fixture.Attempts[0]
	content := strings.Repeat("x", 64*1024)
	upload := func(firstSeq, count int) error {
		chunks := make([]jobmodel.AgentLogChunk, 0, count)
		for index := 0; index < count; index++ {
			chunks = append(chunks, fixture.chunk(attempt, uint64(firstSeq+index), content))
		}
		return fixture.upload(ctx, chunks...)
	}
	// 200 块 × 64 KiB = 12.5 MiB，超过单个尝试 10 MiB 的上限。
	if err := upload(1, 200); err != nil {
		t.Fatalf("over-limit logs must be accepted and dropped, got %v", err)
	}
	if err := upload(201, 10); err != nil {
		t.Fatalf("logs after truncation must still be accepted, got %v", err)
	}
	var stored struct {
		Bytes   int64 `json:"bytes"`
		Notices int   `json:"notices"`
	}
	if err := g.DB().Raw(`SELECT COALESCE(SUM(octet_length(content)) FILTER (WHERE stream<>'system'),0) AS bytes,
		COUNT(*) FILTER (WHERE stream='system') AS notices FROM shared.job_log_chunk WHERE tenant_id='default' AND attempt_id=$1`, attempt.Id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	const limit = 10 << 20
	if stored.Bytes > limit || stored.Bytes < limit-2*64*1024 {
		t.Fatalf("attempt stored %d log bytes, want just under %d", stored.Bytes, limit)
	}
	if stored.Notices != 1 {
		t.Fatalf("attempt has %d truncation notices, want exactly 1", stored.Notices)
	}
}
