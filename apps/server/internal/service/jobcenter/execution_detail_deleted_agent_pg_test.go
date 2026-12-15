package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/test/bizfixture"
)

// 执行详情的分片连了 Agent 节点，只为显示节点名（左连接）。GoFrame 会给连上的带软删除的表在 WHERE 里补「未删除」，
// 跑过这个分片的节点删掉以后，这个分片就从执行详情里消失了。节点删了，执行记录照样要完整。
func TestExecutionDetailKeepsShardsRunByADeletedAgentPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fixture, err := insertRetriedShardsTx(ctx, tx, f, 1)
		if err != nil {
			return err
		}
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		agent, err := insertTaskAgentTx(ctx, tx, environment, []string{"http"}, time.Now())
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_execution_shard SET assigned_agent_id=$1 WHERE tenant_id='default' AND id=$2`, agent, fixture.ShardIds[0]); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE agent_node SET deleted_at=NOW() WHERE tenant_id='default' AND id=$1`, agent); err != nil {
			return err
		}

		detail, err := JobCenter().ExecutionDetail(ctx, fixture.ExecutionId)

		if err != nil {
			return err
		}
		if len(detail.Shards) != 2 {
			return fmt.Errorf("执行详情返回 %d 个分片，想要 2 个（跑过第一个分片的节点已删除）", len(detail.Shards))
		}
		if detail.Shards[0].AgentName != "r8j-agent" {
			return fmt.Errorf("第一个分片的节点名 %q，想要已删除节点原来的名字 r8j-agent", detail.Shards[0].AgentName)
		}
		return nil
	})
}
