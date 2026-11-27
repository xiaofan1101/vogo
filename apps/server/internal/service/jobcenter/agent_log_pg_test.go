package jobcenter

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
)

type leasedLogAttempt struct {
	Id         int64
	ShardId    int64
	LeaseToken int64
}

// leasedLogFixture 是一个已提交的执行：每个分片的尝试都由同一个 Agent 持有有效租约并处于运行中。
// 日志上报、心跳各自开事务，验证并发行为时必须使用已提交的数据，测试结束后清理。
type leasedLogFixture struct {
	Service     *Service
	Identity    jobmodel.AgentIdentity
	ExecutionId int64
	JobId       int64
	Attempts    []leasedLogAttempt
}

func newLeasedLogFixture(t *testing.T, shardCount int) leasedLogFixture {
	t.Helper()
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	useJobPayloadTestKey(t)
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	environmentID, configurationID, agentID, jobID := base+1, base+2, base+3, base+4
	fixture := leasedLogFixture{Service: &Service{}, JobId: jobID}
	t.Cleanup(func() {
		for _, statement := range []string{
			"DELETE FROM shared.job_log_chunk WHERE tenant_id='default' AND execution_id=$1",
			"DELETE FROM shared.job_execution_attempt WHERE tenant_id='default' AND execution_id=$1",
			"DELETE FROM shared.job_execution_shard WHERE tenant_id='default' AND execution_id=$1",
			"DELETE FROM shared.job_execution WHERE tenant_id='default' AND id=$1",
		} {
			_, _ = g.DB().Exec(ctx, statement, fixture.ExecutionId)
		}
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_definition WHERE tenant_id='default' AND id=$1", jobID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_node WHERE tenant_id='default' AND id=$1", agentID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_configuration WHERE tenant_id='default' AND id=$1", configurationID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_runtime_environment WHERE tenant_id='default' AND id=$1", environmentID)
	})
	environmentCode := fmt.Sprintf("r9a-log-%d", environmentID)
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := g.DB().Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO shared.agent_runtime_environment (id,tenant_id,code,name,status) VALUES($1,'default',$2,'r9a log cap','enabled')`, environmentID, environmentCode)
	mustExec(`INSERT INTO shared.agent_configuration (id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,status)
		VALUES($1,'default',$2,'task','round_robin','serial',$3,'enabled')`, configurationID, environmentID, shardCount)
	mustExec(`INSERT INTO shared.agent_node
		(id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,name,token_id,secret_hash,capabilities,total_slots,available_slots,status)
		VALUES($1,'default',$2,$3,'task',$4,'r9a log cap',$5,$6,'["http"]',$7,$7,'online')`,
		agentID, environmentID, fmt.Sprintf("r9a-machine-%d", agentID), fmt.Sprintf("r9a-agent-%d", agentID),
		fmt.Sprintf("r9a-token-%d", agentID), fmt.Sprintf("%064d", agentID), shardCount)
	key, err := jobpayload.Key(ctx)
	if err != nil {
		t.Fatal(err)
	}
	handlerParams, err := jobpayload.EncryptJSONObject(key, "default", jobID, jobpayload.PurposeJobHandlerParams, map[string]any{"url": "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	mustExec(`INSERT INTO shared.job_definition
		(id,tenant_id,runtime_environment_id,code,name,schedule_type,handler_type,handler_params,agent_selector,route_strategy,block_strategy,shard_count,max_concurrency,status)
		VALUES($1,'default',$2,$3,'r9a log cap','none','http',$4::jsonb,'{}','inherit','inherit',$5,$5,'enabled')`,
		jobID, environmentID, fmt.Sprintf("r9a-log-job-%d", jobID), gjson.New(handlerParams).MustToJsonString(), shardCount)
	err = fixture.Service.withTenant(ctx, "default", func(txCtx context.Context, tx gdb.TX) error {
		output, triggerErr := fixture.Service.triggerJobTx(txCtx, tx, "default", jobID, "manual", fmt.Sprintf("r9a-log-%d", jobID), nil, 0, 0, nil, true)
		if output != nil {
			fixture.ExecutionId = output.ExecutionId
		}
		return triggerErr
	})
	if err != nil {
		t.Fatal(err)
	}
	var attempts []struct {
		Id      int64 `json:"id"`
		ShardId int64 `json:"shard_id"`
	}
	if err = g.DB().Raw("SELECT id,shard_id FROM shared.job_execution_attempt WHERE tenant_id='default' AND execution_id=$1 ORDER BY id", fixture.ExecutionId).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if len(attempts) != shardCount {
		t.Fatalf("trigger created %d attempts, want %d", len(attempts), shardCount)
	}
	for index, attempt := range attempts {
		leaseToken := base + 5 + int64(index)
		mustExec(`UPDATE shared.job_execution_attempt SET agent_id=$1,lease_token=$2,status='running',started_at=NOW(),lease_expires_at=NOW()+INTERVAL '1 minute'
			WHERE tenant_id='default' AND id=$3`, agentID, leaseToken, attempt.Id)
		fixture.Attempts = append(fixture.Attempts, leasedLogAttempt{Id: attempt.Id, ShardId: attempt.ShardId, LeaseToken: leaseToken})
	}
	fixture.Identity = jobmodel.AgentIdentity{
		TenantId: "default", AgentRecordId: agentID, AgentId: fmt.Sprintf("r9a-agent-%d", agentID),
		RuntimeEnvironmentId: environmentID, EnvironmentCode: environmentCode, Status: "online",
	}
	return fixture
}

func (f leasedLogFixture) chunk(attempt leasedLogAttempt, seq uint64, content string) jobmodel.AgentLogChunk {
	return jobmodel.AgentLogChunk{
		ExecutionId: f.ExecutionId, JobId: f.JobId, ShardId: attempt.ShardId, AttemptId: attempt.Id, LeaseToken: attempt.LeaseToken,
		Seq: seq, Stream: "stdout", Content: content, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
}

func (f leasedLogFixture) upload(ctx context.Context, chunks ...jobmodel.AgentLogChunk) error {
	return f.Service.AgentLogs(ctx, f.Identity, jobmodel.AgentLogsInput{AgentId: f.Identity.AgentId, Chunks: chunks})
}

func (f leasedLogFixture) heartbeat(ctx context.Context, attempts ...leasedLogAttempt) error {
	running := make([]jobmodel.AgentRunningAttempt, 0, len(attempts))
	for _, attempt := range attempts {
		running = append(running, jobmodel.AgentRunningAttempt{
			ExecutionId: f.ExecutionId, JobId: f.JobId, ShardId: attempt.ShardId, AttemptId: attempt.Id, LeaseToken: attempt.LeaseToken,
			StartedAt: time.Now().UTC().Format(time.RFC3339Nano), HandlerName: "http",
		})
	}
	return f.Service.AgentHeartbeat(ctx, f.Identity, jobmodel.AgentHeartbeatInput{
		AgentId: f.Identity.AgentId, Environment: f.Identity.EnvironmentCode, TotalSlots: len(attempts), Running: running,
	})
}

type attemptLogState struct {
	LogBytes int64 `json:"log_bytes"`
	Chunks   int   `json:"chunks"`
	Notices  int   `json:"notices"`
}

func readAttemptLogState(t *testing.T, attemptID int64) attemptLogState {
	t.Helper()
	var state attemptLogState
	if err := g.DB().Raw(`SELECT a.log_bytes,
		(SELECT COUNT(*) FROM shared.job_log_chunk l WHERE l.tenant_id=a.tenant_id AND l.attempt_id=a.id AND l.stream<>'system') AS chunks,
		(SELECT COUNT(*) FROM shared.job_log_chunk l WHERE l.tenant_id=a.tenant_id AND l.attempt_id=a.id AND l.stream='system') AS notices
		FROM shared.job_execution_attempt a WHERE a.tenant_id='default' AND a.id=$1`, attemptID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

// waitForLockWaiters 等到本库至少有 count 个会话在等锁，确定并发的两个事务已经停在预期的位置。
func waitForLockWaiters(t *testing.T, count int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		waiting, err := g.DB().GetCount(context.Background(),
			"SELECT COUNT(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'")
		if err != nil {
			t.Fatal(err)
		}
		if waiting >= count {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("fewer than %d sessions reached the expected lock wait", count)
}

func waitForResult(t *testing.T, name string, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s failed: %v", name, err)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("%s did not finish", name)
	}
}

// 修复前日志上报在一个事务里按尝试 ID 依次锁定每个尝试行，心跳按 Agent 上报的原始顺序更新尝试行，两者交叉等锁时死锁。
// 这里让日志上报在持有第一个尝试后停住（另一个事务占着同一序号的日志行），再让心跳先更新第二个尝试、等第一个；
// 修复前放开后日志上报去拿第二个尝试，PostgreSQL 报告死锁。修复后每个尝试在独立的短事务里计费和写入，心跳也按尝试 ID 更新。
func TestAgentLogsAndHeartbeatDoNotDeadlockPostgres(t *testing.T) {
	fixture := newLeasedLogFixture(t, 2)
	first, second := fixture.Attempts[0], fixture.Attempts[1]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	blocker, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blocker.Rollback() }()
	if _, err = blocker.ExecContext(ctx, `INSERT INTO shared.job_log_chunk
		(id,tenant_id,execution_id,shard_id,attempt_id,seq,stream,level,content,logged_at,created_by,updated_by)
		VALUES($1,'default',$2,$3,$4,1,'stdout','info','held by another upload',NOW(),0,0)`,
		time.Now().UnixNano()/100+100, fixture.ExecutionId, first.ShardId, first.Id); err != nil {
		t.Fatal(err)
	}
	contents := map[int64]string{first.Id: "first attempt", second.Id: "second attempt"}
	logsDone := make(chan error, 1)
	go func() {
		logsDone <- fixture.upload(ctx, fixture.chunk(first, 1, contents[first.Id]), fixture.chunk(second, 1, contents[second.Id]))
	}()
	waitForLockWaiters(t, 1)
	heartbeatDone := make(chan error, 1)
	go func() { heartbeatDone <- fixture.heartbeat(ctx, second, first) }()
	waitForLockWaiters(t, 2)
	if err = blocker.Rollback(); err != nil {
		t.Fatal(err)
	}
	waitForResult(t, "log upload", logsDone)
	waitForResult(t, "heartbeat", heartbeatDone)
	for _, attempt := range fixture.Attempts {
		want := attemptLogState{LogBytes: attemptLogChargeBytes(contents[attempt.Id]), Chunks: 1}
		if state := readAttemptLogState(t, attempt.Id); state != want {
			t.Fatalf("attempt %d log state = %+v after concurrent upload and heartbeat, want %+v", attempt.Id, state, want)
		}
	}
}

// 修复前先按累计字节判断是否超限、再幂等写入：重传一个已经写入、恰好用满预算的日志块时，会误写一条“后续输出已丢弃”的提示。
// 修复后已存在的 (tenant_id, attempt_id, seq) 直接视为成功，不计费也不写提示。
func TestAgentLogResendIsNotChargedOrTruncatedPostgres(t *testing.T) {
	fixture := newLeasedLogFixture(t, 1)
	attempt := fixture.Attempts[0]
	ctx := context.Background()
	const content = "resent line"
	charge := attemptLogChargeBytes(content)
	for range 2 {
		if err := fixture.upload(ctx, fixture.chunk(attempt, 1, content)); err != nil {
			t.Fatal(err)
		}
	}
	if state := readAttemptLogState(t, attempt.Id); state != (attemptLogState{LogBytes: charge, Chunks: 1}) {
		t.Fatalf("a resent chunk changed the attempt log state: %+v", state)
	}
	if _, err := g.DB().Exec(ctx, "UPDATE shared.job_execution_attempt SET log_bytes=$1 WHERE tenant_id='default' AND id=$2", maxAttemptLogBytes-charge, attempt.Id); err != nil {
		t.Fatal(err)
	}
	// 第 2 块正好用满预算；重传它不能被当成超限的新日志。
	for range 2 {
		if err := fixture.upload(ctx, fixture.chunk(attempt, 2, content)); err != nil {
			t.Fatal(err)
		}
	}
	if state := readAttemptLogState(t, attempt.Id); state != (attemptLogState{LogBytes: maxAttemptLogBytes, Chunks: 2}) {
		t.Fatalf("resending the chunk that filled the budget = %+v, want %d bytes, 2 chunks and no notice", state, maxAttemptLogBytes)
	}
	for range 2 {
		if err := fixture.upload(ctx, fixture.chunk(attempt, 3, content)); err != nil {
			t.Fatal(err)
		}
	}
	if state := readAttemptLogState(t, attempt.Id); state != (attemptLogState{LogBytes: maxAttemptLogBytes, Chunks: 2, Notices: 1}) {
		t.Fatalf("an over-budget chunk and its resend = %+v, want the chunk dropped and exactly one notice", state)
	}
}
