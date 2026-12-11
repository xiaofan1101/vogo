package agentmanager

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/test/pgtest"
)

// 任务通道取任务时先锁 Agent 节点、再锁运行环境的配置；配置通道确认配置版本时要按同一顺序加锁。
// 防的是配置通道先锁配置、再改节点：同一个 Agent 的两个通道同时到达（多节点时通常落在不同 Server 上）就会互相等待，
// PostgreSQL 判定死锁并中止其中一个事务。
func TestConfigurationAcknowledgementFollowsTheTaskPollLockOrderPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	environmentID, configurationID, nodeID := base+1, base+2, base+3
	cleanup := func() {
		for _, query := range []string{
			"DELETE FROM shared.agent_node WHERE tenant_id='default' AND runtime_environment_id=$1",
			"DELETE FROM shared.agent_configuration WHERE tenant_id='default' AND runtime_environment_id=$1",
			"DELETE FROM shared.agent_runtime_environment WHERE tenant_id='default' AND id=$1",
		} {
			if _, err := g.DB().Exec(ctx, query, environmentID); err != nil {
				t.Errorf("cleanup lock order fixture: %v", err)
			}
		}
	}
	t.Cleanup(cleanup)
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO shared.agent_runtime_environment (id,tenant_id,code,name,status) VALUES($1,'default',$2,'lock order','enabled')`,
			[]any{environmentID, fmt.Sprintf("lock-order-%d", base)}},
		{`INSERT INTO shared.agent_configuration (id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,settings,status,revision)
			VALUES($1,'default',$2,'task','round_robin','serial',10,'{}'::jsonb,'enabled',3)`, []any{configurationID, environmentID}},
		{`INSERT INTO shared.agent_node (id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,token_id,secret_hash,status)
			VALUES($1,'default',$2,'machine-lock-order','task','agent-lock-order','token-lock-order','hash','online')`, []any{nodeID, environmentID}},
	} {
		if _, err := g.DB().Exec(ctx, statement.query, statement.args...); err != nil {
			t.Fatal(err)
		}
	}

	// 模拟任务通道正在取任务：已锁住节点，接下来要锁配置。
	poll, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = poll.Rollback() }()
	if _, err = poll.Exec("SELECT id FROM shared.agent_node WHERE id=$1 FOR UPDATE", nodeID); err != nil {
		t.Fatal(err)
	}
	identity := agentmodel.Identity{TenantId: "default", RuntimeEnvironmentId: environmentID, AgentType: agentmodel.AgentTypeTask, AgentRecordId: nodeID}
	acknowledged := make(chan error, 1)
	go func() {
		_, ackErr := New().AgentConfiguration(ctx, identity, agentmodel.ConfigGetRequest{KnownRevision: 3})
		acknowledged <- ackErr
	}()
	waitForLockWait(t, nodeID)

	if _, err = poll.Exec("SELECT id FROM shared.agent_configuration WHERE id=$1 FOR UPDATE", configurationID); err != nil {
		t.Fatalf("task poll could not lock the configuration while the configuration channel waited: %v", err)
	}
	if err = poll.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = <-acknowledged; err != nil {
		t.Fatalf("configuration acknowledgement failed: %v", err)
	}
	revision, err := g.DB().GetValue(ctx, "SELECT config_revision FROM shared.agent_node WHERE id=$1", nodeID)
	if err != nil {
		t.Fatal(err)
	}
	if revision.Int64() != 3 {
		t.Fatalf("acknowledged revision = %d, want 3", revision.Int64())
	}
}

// waitForLockWait 等到确认配置版本的事务已在等节点的行锁，保证两个事务按测试设定的先后交错。
func waitForLockWait(t *testing.T, nodeID int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		waiting, err := g.DB().GetValue(context.Background(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%agent_node%'`)
		if err != nil {
			t.Fatal(err)
		}
		if waiting.Int() > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the configuration acknowledgement for node %d never waited on the node row lock", nodeID)
}
