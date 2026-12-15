package jobcenter

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/test/bizfixture"
)

// 轮询路由从上一个分片的首选节点之后（按节点编号）接着轮：三个节点依次触发四个单分片任务，首选节点是第 1、2、3、1 个；
// 再触发一个两分片的任务，两个分片从第 2 个节点起依次往后取。游标不再按环境累计的分片数算（每次派发都要数一遍全部历史分片），
// 候选节点不变时轮到的顺序和原来一样。
func TestRoundRobinRoutingContinuesAfterTheLastPreferredAgentPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		agents := make([]int64, 3)
		for index := range agents {
			if agents[index], err = insertTaskAgentTx(ctx, tx, environment, []string{"http"}, now); err != nil {
				return err
			}
		}
		slices.Sort(agents)
		if _, err = tx.ExecContext(ctx, "UPDATE agent_node SET available_slots=1 WHERE tenant_id=$1 AND runtime_environment_id=$2",
			consts.DefaultTenantId, environment); err != nil {
			return err
		}
		trigger := func(shardCount int) ([]int64, error) {
			job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: shardCount})
			if err != nil {
				return nil, err
			}
			output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
			if err != nil {
				return nil, err
			}
			preferred, err := dao.JobExecutionShard.Ctx(ctx).TX(tx).
				Where(do.JobExecutionShard{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).
				OrderAsc("shard_index").Array("preferred_agent_id")
			if err != nil {
				return nil, err
			}
			ids := make([]int64, 0, len(preferred))
			for _, id := range preferred {
				ids = append(ids, id.Int64())
			}
			return ids, nil
		}
		var routed []int64
		for range 4 {
			ids, err := trigger(1)
			if err != nil {
				return err
			}
			routed = append(routed, ids...)
		}
		if want := []int64{agents[0], agents[1], agents[2], agents[0]}; !slices.Equal(routed, want) {
			return fmt.Errorf("single-shard executions were routed to %v, want %v", routed, want)
		}
		sharded, err := trigger(2)
		if err != nil {
			return err
		}
		if want := []int64{agents[1], agents[2]}; !slices.Equal(sharded, want) {
			return fmt.Errorf("a two-shard execution was routed to %v, want %v", sharded, want)
		}
		return nil
	})
}
