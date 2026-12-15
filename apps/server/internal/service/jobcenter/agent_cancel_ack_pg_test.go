package jobcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/test/bizfixture"
)

// 管理员取消运行中的执行后，服务端经控制通道给持有尝试的 Agent 下发取消命令，Agent 回执的命令编号是「cancel:尝试:租约」。
// 回执只认持有这个尝试、租约号一致的 Agent，别的节点拿到命令编号也不能冒充回执；取消中的尝试不能再续租，
// Agent 停不下来时等租约到期由调度器回收。Agent 报「已取消」后执行以取消结束，不再重试。
func TestCancelCommandAckIsAcceptedOnlyFromTheAttemptHolderPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		run, err := newAgentRunTx(ctx, tx, agentRunSetup{retryCount: 1, agents: 2})
		if err != nil {
			return err
		}
		holder, other := run.agents[0], run.agents[1]
		if _, err = JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: run.job, OperatorId: f.Actor}); err != nil {
			return err
		}
		assignment, err := run.claimTx(ctx, tx, holder)
		if err != nil {
			return err
		}
		if err = JobCenter().AgentStart(ctx, holder, agentStartInput(holder, assignment)); err != nil {
			return err
		}
		if err = JobCenter().ExecutionCancel(ctx, jobmodel.ExecutionActionInput{Id: assignment.ExecutionId, Reason: "人工停止", OperatorId: f.Actor}); err != nil {
			return err
		}
		cancelCommand := func(agent jobmodel.AgentIdentity) (*jobmodel.AgentCommand, error) {
			commands, err := JobCenter().AgentCommands(ctx, agent)
			if err != nil {
				return nil, err
			}
			for _, command := range commands {
				if command.Type == "cancel" {
					return &command, nil
				}
			}
			return nil, nil
		}
		command, err := cancelCommand(holder)
		if err != nil {
			return err
		}
		if command == nil || command.AttemptId != assignment.AttemptId || command.Id != cancelCommandID(assignment.AttemptId, assignment.LeaseToken) {
			return fmt.Errorf("the holder must be told to cancel attempt %d under its lease, got %+v", assignment.AttemptId, command)
		}
		if leaked, err := cancelCommand(other); err != nil || leaked != nil {
			return fmt.Errorf("another agent must not receive the holder's cancel command: command=%+v err=%v", leaked, err)
		}
		ack := func(agent jobmodel.AgentIdentity, commandID string) error {
			return JobCenter().AgentCommandAck(ctx, agent, jobmodel.AgentCommandAckInput{AgentId: agent.AgentId, CommandId: commandID, Status: "accepted"})
		}
		if err = ack(holder, command.Id); err != nil {
			return fmt.Errorf("the holder's acknowledgement must be accepted: %w", err)
		}
		if err = bizfixture.ExpectClientError(ack(other, command.Id), "job.command_agent_mismatch"); err != nil {
			return fmt.Errorf("another agent replaying the command id: %w", err)
		}
		if err = bizfixture.ExpectClientError(ack(holder, cancelCommandID(assignment.AttemptId, assignment.LeaseToken+1)), "job.command_agent_mismatch"); err != nil {
			return fmt.Errorf("an acknowledgement under another lease: %w", err)
		}

		renewed, err := JobCenter().AgentRenew(ctx, holder, jobmodel.AgentRenewInput{AgentId: holder.AgentId,
			Items: []jobmodel.AgentLeaseRef{{AttemptId: assignment.AttemptId, LeaseToken: assignment.LeaseToken}}})
		if err != nil {
			return err
		}
		if len(renewed.Items) != 1 || renewed.Items[0].Accepted {
			return fmt.Errorf("a cancelling attempt must not renew its lease, got %+v", renewed.Items)
		}

		if err = JobCenter().AgentComplete(ctx, holder, agentCompleteInput(holder, assignment, jobmodel.ExecutionStatusCancelled, true, "stopped")); err != nil {
			return err
		}
		attempts, err := readAttemptsTx(ctx, tx, assignment.ExecutionId)
		if err != nil {
			return err
		}
		execution, err := readExecutionTx(ctx, tx, assignment.ExecutionId)
		if err != nil {
			return err
		}
		if len(attempts) != 1 || execution.Status != jobmodel.ExecutionStatusCancelled || execution.FinishedAt == nil {
			return fmt.Errorf("a cancelled execution must end without a retry, got attempts=%d status=%s finished=%v", len(attempts), execution.Status, execution.FinishedAt)
		}
		return nil
	})
}
