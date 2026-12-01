package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/testutil/bizfixture"
)

// 修复前分片的首选节点只要在线、报有空闲槽位，其他节点就永远领不到这个分片：被攻陷的节点只发心跳、从不领取，
// 就能让环境里的任务停摆。首选只在分片可领取后的 preferredAgentClaimWindow 内有效。
func TestPreferredAgentOnlyHoldsAShardForTheClaimWindowPostgres(t *testing.T) {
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
		now := time.Now().UTC()
		var agents [2]int64
		for index := range agents {
			if agents[index], err = insertTaskAgentTx(ctx, tx, environment, []string{"http"}, now); err != nil {
				return err
			}
		}
		if _, err = tx.ExecContext(ctx, "UPDATE agent_node SET available_slots=1 WHERE tenant_id=$1 AND runtime_environment_id=$2", consts.DefaultTenantId, environment); err != nil {
			return err
		}
		output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		pinner, other := agents[0], agents[1]
		if _, err = tx.ExecContext(ctx, "UPDATE job_execution_shard SET preferred_agent_id=$3 WHERE tenant_id=$1 AND execution_id=$2", consts.DefaultTenantId, output.ExecutionId, pinner); err != nil {
			return err
		}
		claim := func(availableFor time.Duration) (int, error) {
			// 认领按事务开始时间 NOW() 比较，可领取时间相对 Go 侧当前时间往前推，保证早于 NOW()。
			if _, err := tx.ExecContext(ctx, "UPDATE job_execution_attempt SET available_at=$3 WHERE tenant_id=$1 AND execution_id=$2",
				consts.DefaultTenantId, output.ExecutionId, now.Add(-availableFor)); err != nil {
				return 0, err
			}
			identity := jobmodel.AgentIdentity{TenantId: consts.DefaultTenantId, AgentRecordId: other, AgentId: fmt.Sprintf("r8j-agent-%d", other),
				RuntimeEnvironmentId: environment, EnvironmentCode: fmt.Sprintf("r7e-env-%d", environment), Status: "online"}
			assignments, err := JobCenter().claimAgentAssignments(ctx, tx, identity, []string{"http"}, 1)
			return len(assignments), err
		}
		if claimed, err := claim(preferredAgentClaimWindow / 2); err != nil || claimed != 0 {
			return fmt.Errorf("inside the window only the preferred agent may claim: claimed=%d err=%v", claimed, err)
		}
		if claimed, err := claim(preferredAgentClaimWindow + time.Minute); err != nil || claimed != 1 {
			return fmt.Errorf("after the window any eligible agent must be able to claim: claimed=%d err=%v", claimed, err)
		}
		return nil
	})
}
