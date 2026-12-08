package jobcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 修复前节点对排空命令的回执不带状态条件地把节点写成“排空中”：与管理员“停用”并发时会覆盖“已停用”，
// 节点随后用原私钥重新接入就恢复了访问。现在节点发起的状态写入只在 online/offline/draining 之间转换。
func TestDrainAcknowledgementDoesNotOverrideADisabledNodePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		node, environment := snowflake.GenID(), snowflake.GenID()
		agentID := fmt.Sprintf("drain-agent-%d", node)
		if _, err := tx.ExecContext(ctx, `INSERT INTO agent_node (id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,token_id,secret_hash,status)
			VALUES ($1,'default',$2,'drain-machine','task',$3,$4,$5,'disabled')`, node, environment, agentID, fmt.Sprintf("tok%d", node), fmt.Sprintf("%064d", 0)); err != nil {
			return err
		}
		identity := jobmodel.AgentIdentity{TenantId: consts.DefaultTenantId, AgentRecordId: node, MachineId: "drain-machine", AgentId: agentID,
			RuntimeEnvironmentId: environment, EnvironmentCode: "drain-env", Status: "disabled"}
		if err := JobCenter().AgentCommandAck(ctx, identity, jobmodel.AgentCommandAckInput{AgentId: agentID, CommandId: drainCommandID(node), Status: "accepted"}); err != nil {
			return err
		}
		status, err := tx.GetValue("SELECT status FROM agent_node WHERE id=$1", node)
		if err != nil {
			return err
		}
		if status.String() != "disabled" {
			return fmt.Errorf("a drain acknowledgement must not override a disabled node, got %s", status.String())
		}
		return nil
	})
}
