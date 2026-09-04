package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	"vogo/internal/testutil/pgtest"
)

func TestMain(m *testing.M) {
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure PostgreSQL integration database: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	if err = restore(); err != nil {
		fmt.Fprintf(os.Stderr, "restore PostgreSQL integration database configuration: %v\n", err)
		code = 1
	}
	os.Exit(code)
}

func TestTransactionRollsBackAllWritesOnCallbackError(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	tokenID := "rollback_" + time.Now().UTC().Format("150405000000000")
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM public.job_trigger_identity_locator WHERE token_id=$1", tokenID)
	}
	cleanup()
	t.Cleanup(cleanup)

	sentinel := errors.New("force rollback")
	err := (&Service{}).transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		if _, insertErr := tx.ExecContext(txCtx, `INSERT INTO public.job_trigger_identity_locator
			(token_id,tenant_id,job_id,status) VALUES($1,'default',1,'active')`, tokenID); insertErr != nil {
			return insertErr
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("transaction error = %v, want sentinel", err)
	}
	count, err := g.DB().GetCount(ctx, "SELECT COUNT(*) FROM public.job_trigger_identity_locator WHERE token_id=$1", tokenID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("rolled back locator count = %d, want 0", count)
	}
}

func TestAgentPollUnavailableNodeOrConfigurationReturnsEmptySuccess(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	environmentID, configurationID, agentID := base+1, base+2, base+3
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_node WHERE tenant_id='default' AND id=$1", agentID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_configuration WHERE tenant_id='default' AND id=$1", configurationID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_runtime_environment WHERE tenant_id='default' AND id=$1", environmentID)
	}
	cleanup()
	t.Cleanup(cleanup)

	environmentCode := fmt.Sprintf("poll-%d", environmentID)
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_runtime_environment
		(id,tenant_id,code,name,status) VALUES($1,'default',$2,'poll integration','enabled')`, environmentID, environmentCode); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_configuration
		(id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,status)
		VALUES($1,'default',$2,'task','round_robin','serial',1,'enabled')`, configurationID, environmentID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_node
		(id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,name,token_id,secret_hash,capabilities,total_slots,available_slots,status)
		VALUES($1,'default',$2,$3,'task',$4,'poll integration',$5,$6,'["http"]',1,1,'draining')`,
		agentID, environmentID, fmt.Sprintf("poll-machine-%d", agentID), fmt.Sprintf("poll-agent-%d", agentID),
		fmt.Sprintf("poll-token-%d", agentID), fmt.Sprintf("%064d", agentID)); err != nil {
		t.Fatal(err)
	}

	identity := jobmodel.AgentIdentity{
		TenantId: "default", AgentRecordId: agentID, AgentId: fmt.Sprintf("poll-agent-%d", agentID),
		RuntimeEnvironmentId: environmentID, EnvironmentCode: environmentCode, Status: "draining",
	}
	poll := func() {
		t.Helper()
		output, err := (&Service{}).AgentPoll(ctx, identity, jobmodel.AgentPollInput{
			AgentId: identity.AgentId, Environment: identity.EnvironmentCode, AvailableSlots: 1,
			WaitSeconds: 0, Capabilities: []string{"http"},
		})
		if err != nil {
			t.Fatalf("unavailable poll returned error: %v", err)
		}
		if len(output.Assignments) != 0 {
			t.Fatalf("unavailable poll = %#v, want no assignments", output)
		}
	}
	poll()

	if _, err := g.DB().Exec(ctx, "UPDATE shared.agent_node SET status='online' WHERE tenant_id='default' AND id=$1", agentID); err != nil {
		t.Fatal(err)
	}
	identity.Status = "online"
	poll()

	if _, err := g.DB().Exec(ctx, "UPDATE shared.agent_configuration SET status='disabled' WHERE tenant_id='default' AND id=$1", configurationID); err != nil {
		t.Fatal(err)
	}
	poll()
}

func TestAgentCommandsReadDrainAndResumeStateIndependently(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	environmentID, configurationID, agentID := base+1, base+2, base+3
	environmentCode := fmt.Sprintf("control-%d", environmentID)
	agentCode := fmt.Sprintf("control-agent-%d", agentID)
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_node WHERE tenant_id='default' AND id=$1", agentID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_configuration WHERE tenant_id='default' AND id=$1", configurationID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_runtime_environment WHERE tenant_id='default' AND id=$1", environmentID)
	}
	cleanup()
	t.Cleanup(cleanup)

	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_runtime_environment
		(id,tenant_id,code,name,status) VALUES($1,'default',$2,'control integration','enabled')`, environmentID, environmentCode); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_configuration
		(id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,status)
		VALUES($1,'default',$2,'task','round_robin','serial',1,'enabled')`, configurationID, environmentID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_node
		(id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,name,token_id,secret_hash,capabilities,total_slots,available_slots,status)
		VALUES($1,'default',$2,$3,'task',$4,'control integration',$5,$6,'["http"]',1,0,'draining')`,
		agentID, environmentID, fmt.Sprintf("control-machine-%d", agentID), agentCode,
		fmt.Sprintf("control-token-%d", agentID), fmt.Sprintf("%064d", agentID)); err != nil {
		t.Fatal(err)
	}

	identity := jobmodel.AgentIdentity{
		TenantId: "default", AgentRecordId: agentID, AgentId: agentCode,
		RuntimeEnvironmentId: environmentID, EnvironmentCode: environmentCode, Status: "draining",
	}
	commands, err := (&Service{}).AgentCommands(ctx, identity)
	if err != nil || len(commands) != 1 || commands[0].Type != "drain" {
		t.Fatalf("draining control commands=%#v err=%v", commands, err)
	}
	if _, err = g.DB().Exec(ctx, "UPDATE shared.agent_node SET status='offline' WHERE tenant_id='default' AND id=$1", agentID); err != nil {
		t.Fatal(err)
	}
	commands, err = (&Service{}).AgentCommands(ctx, identity)
	if err != nil || len(commands) != 1 || commands[0].Type != "resume" {
		t.Fatalf("resume control commands=%#v err=%v", commands, err)
	}
}

func TestManualTriggerCreatesQueuedExecution(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	environmentID, configurationID, agentID, jobID := base+1, base+2, base+3, base+4
	var executionID int64
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_log_chunk WHERE tenant_id='default' AND execution_id=$1", executionID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_execution_attempt WHERE tenant_id='default' AND execution_id=$1", executionID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_execution_shard WHERE tenant_id='default' AND execution_id=$1", executionID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_execution WHERE tenant_id='default' AND id=$1", executionID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_definition WHERE tenant_id='default' AND id=$1", jobID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_node WHERE tenant_id='default' AND id=$1", agentID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_configuration WHERE tenant_id='default' AND id=$1", configurationID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_runtime_environment WHERE tenant_id='default' AND id=$1", environmentID)
	}
	cleanup()
	t.Cleanup(cleanup)

	environmentCode := fmt.Sprintf("trigger-%d", environmentID)
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_runtime_environment
		(id,tenant_id,code,name,status) VALUES($1,'default',$2,'trigger integration','enabled')`, environmentID, environmentCode); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_configuration
		(id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,status)
		VALUES($1,'default',$2,'task','round_robin','serial',1,'enabled')`, configurationID, environmentID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_node
		(id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,name,token_id,secret_hash,capabilities,total_slots,available_slots,status)
		VALUES($1,'default',$2,$3,'task',$4,'trigger integration',$5,$6,'["http"]',1,1,'online')`,
		agentID, environmentID, fmt.Sprintf("trigger-machine-%d", agentID), fmt.Sprintf("trigger-agent-%d", agentID),
		fmt.Sprintf("trigger-token-%d", agentID), fmt.Sprintf("%064d", agentID)); err != nil {
		t.Fatal(err)
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		t.Fatal(err)
	}
	handlerParams, err := jobpayload.EncryptJSONObject(key, "default", jobID, jobpayload.PurposeJobHandlerParams, map[string]any{"url": "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.job_definition
		(id,tenant_id,runtime_environment_id,code,name,schedule_type,handler_type,handler_params,agent_selector,
		 route_strategy,block_strategy,shard_count,max_concurrency,status)
		VALUES($1,'default',$2,$3,'trigger integration','none','http',$4::jsonb,'{}',
		 'inherit','inherit',1,1,'enabled')`, jobID, environmentID, fmt.Sprintf("trigger-job-%d", jobID), gjson.New(handlerParams).MustToJsonString()); err != nil {
		t.Fatal(err)
	}

	service := &Service{}
	var output *jobmodel.JobTriggerOutput
	err = service.withTenant(ctx, "default", func(txCtx context.Context, tx gdb.TX) error {
		var triggerErr error
		output, triggerErr = service.triggerJobTx(txCtx, tx, "default", jobID, "manual", fmt.Sprintf("request-%d", jobID), nil, 0, 0, nil, true)
		return triggerErr
	})
	if err != nil {
		t.Fatalf("manual trigger returned error: %v", err)
	}
	executionID = output.ExecutionId
	if executionID == 0 {
		t.Fatal("manual trigger returned an empty execution id")
	}
	count, err := g.DB().GetCount(ctx, "SELECT COUNT(*) FROM shared.job_execution_attempt WHERE tenant_id='default' AND execution_id=$1 AND status='queued'", executionID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("queued attempt count = %d, want 1", count)
	}

	var leased struct {
		ShardId   int64 `json:"shard_id"`
		AttemptId int64 `json:"attempt_id"`
	}
	if err = g.DB().Raw(`SELECT s.id AS shard_id,a.id AS attempt_id
		FROM shared.job_execution_shard s
		JOIN shared.job_execution_attempt a ON a.shard_id=s.id AND a.deleted_at IS NULL
		WHERE s.tenant_id='default' AND s.execution_id=$1 AND s.deleted_at IS NULL`, executionID).Scan(&leased); err != nil {
		t.Fatal(err)
	}
	leaseToken := base + 4
	if _, err = g.DB().Exec(ctx, `UPDATE shared.job_execution_attempt
		SET agent_id=$1,lease_token=$2,status='running',lease_expires_at=NOW()+INTERVAL '1 minute'
		WHERE tenant_id='default' AND id=$3`, agentID, leaseToken, leased.AttemptId); err != nil {
		t.Fatal(err)
	}
	identity := jobmodel.AgentIdentity{
		TenantId: "default", AgentRecordId: agentID, AgentId: fmt.Sprintf("trigger-agent-%d", agentID),
		RuntimeEnvironmentId: environmentID, EnvironmentCode: environmentCode, Status: "online",
	}
	if err = service.AgentLogs(ctx, identity, jobmodel.AgentLogsInput{
		AgentId: identity.AgentId,
		Chunks: []jobmodel.AgentLogChunk{{
			ExecutionId: executionID, JobId: jobID, ShardId: leased.ShardId, AttemptId: leased.AttemptId,
			LeaseToken: leaseToken, Seq: 1, Stream: "stdout", Content: "integration log", CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		}},
	}); err != nil {
		t.Fatalf("append log with snowflake shard id: %v", err)
	}
	count, err = g.DB().GetCount(ctx, "SELECT COUNT(*) FROM shared.job_log_chunk WHERE tenant_id='default' AND execution_id=$1", executionID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("log chunk count = %d, want 1", count)
	}
}
