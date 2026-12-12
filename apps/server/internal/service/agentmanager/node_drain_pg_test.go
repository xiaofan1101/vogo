package agentmanager

import (
	"context"
	"slices"
	"testing"

	agentmodel "vogo/internal/model/agentmanager"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/service/jobcenter"
)

// drainAgent 是一台已接入的 Agent：用接入时拿到的凭证走任务中心的注册、心跳、取命令、命令回执。
type drainAgent struct {
	f        agentFixture
	identity jobmodel.AgentIdentity
}

func (f agentFixture) enrolledAgent(t *testing.T, agentID string) drainAgent {
	t.Helper()
	result, err := f.enroll(t, f.token, agentID, newAgentKey(t))
	if err != nil {
		t.Fatal(err)
	}
	identity, err := jobcenter.JobCenter().AuthenticateAgent(context.Background(), result.BearerToken)
	if err != nil {
		t.Fatal(err)
	}
	return drainAgent{f: f, identity: identity}
}

// start 模拟 Agent 进程启动：先注册，再报一次不排空的心跳。
func (a drainAgent) start(t *testing.T) {
	t.Helper()
	if _, err := jobcenter.JobCenter().AgentRegister(context.Background(), a.identity, jobmodel.AgentRegisterInput{
		AgentId: a.identity.AgentId, Environment: a.identity.EnvironmentCode, Hostname: "drain-host", Version: "1.0.0",
		Os: "linux", Arch: "amd64", Capabilities: []string{"python"}, TotalSlots: 1,
	}); err != nil {
		t.Fatal(err)
	}
	a.heartbeat(t, false)
}

func (a drainAgent) heartbeat(t *testing.T, draining bool) {
	t.Helper()
	if err := jobcenter.JobCenter().AgentHeartbeat(context.Background(), a.identity, jobmodel.AgentHeartbeatInput{
		AgentId: a.identity.AgentId, Environment: a.identity.EnvironmentCode, Draining: draining, TotalSlots: 1, AvailableSlots: 1,
	}); err != nil {
		t.Fatal(err)
	}
}

func (a drainAgent) commands(t *testing.T) []jobmodel.AgentCommand {
	t.Helper()
	commands, err := jobcenter.JobCenter().AgentCommands(context.Background(), a.identity)
	if err != nil {
		t.Fatal(err)
	}
	return commands
}

func (a drainAgent) commandTypes(t *testing.T) []string {
	t.Helper()
	types := make([]string, 0)
	for _, command := range a.commands(t) {
		types = append(types, command.Type)
	}
	return types
}

func (a drainAgent) command(t *testing.T, commandType string) jobmodel.AgentCommand {
	t.Helper()
	for _, command := range a.commands(t) {
		if command.Type == commandType {
			return command
		}
	}
	t.Fatalf("the Server sent no %s command", commandType)
	return jobmodel.AgentCommand{}
}

func (a drainAgent) status(t *testing.T) string {
	t.Helper()
	_, status := a.f.nodeStatus(t, a.identity.AgentId)
	return status
}

func (a drainAgent) drain(t *testing.T, draining bool) {
	t.Helper()
	if err := a.f.service.NodeDrain(platformAdmin(), agentmodel.NodeDrainInput{Id: a.identity.AgentRecordId, Draining: draining}); err != nil {
		t.Fatal(err)
	}
}

// 修复前 Agent 正常停止时报的排空被存成“排空中”，重启后 Server 分不出这是管理员要求的还是 Agent 自己的，
// 一律保留并继续下发排空命令，节点从此领不到任务。Agent 自己报的排空只在那次进程内有效。
func TestAgentRestartedAfterItsOwnGracefulDrainTakesTasksAgainPostgres(t *testing.T) {
	agent := newAgentFixture(t).enrolledAgent(t, "self-drain-agent")
	agent.start(t)
	agent.heartbeat(t, true)
	if status := agent.status(t); status != "draining" {
		t.Fatalf("an Agent that is stopping must show as draining, got %s", status)
	}

	agent.start(t)

	if status := agent.status(t); status != "online" {
		t.Fatalf("a restarted Agent must be online again after its own graceful drain, got %s", status)
	}
	if commands := agent.commandTypes(t); slices.Contains(commands, "drain") {
		t.Fatalf("the Server must not drain a restarted Agent that no admin drained, got commands %v", commands)
	}
}

// 管理员要求的排空跨 Agent 重启和重新接入（含证书续期）保留，直到管理员恢复：
// 更早的修复前，重新接入会把排空改回离线，节点又能领到任务。
func TestAdminDrainSurvivesAgentRestartAndReEnrollmentPostgres(t *testing.T) {
	f := newAgentFixture(t)
	key := newAgentKey(t)
	result, err := f.enroll(t, f.token, "admin-drain-agent", key)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := jobcenter.JobCenter().AuthenticateAgent(context.Background(), result.BearerToken)
	if err != nil {
		t.Fatal(err)
	}
	agent := drainAgent{f: f, identity: identity}
	agent.start(t)
	agent.drain(t, true)

	agent.start(t)
	if status := agent.status(t); status != "draining" {
		t.Fatalf("an admin drain must survive an Agent restart, got %s", status)
	}
	if commands := agent.commandTypes(t); !slices.Contains(commands, "drain") {
		t.Fatalf("the Server must keep draining the restarted Agent, got commands %v", commands)
	}

	renewed, err := f.enroll(t, "", "admin-drain-agent", key)
	if err != nil {
		t.Fatal(err)
	}
	if agent.identity, err = jobcenter.JobCenter().AuthenticateAgent(context.Background(), renewed.BearerToken); err != nil {
		t.Fatal(err)
	}
	agent.start(t)
	if status := agent.status(t); status != "draining" {
		t.Fatalf("an admin drain must survive re-enrollment, got %s", status)
	}
}

// 修复前排空命令的回执迟于管理员“恢复”到达时，会把节点写回“排空中”，Server 随后又下发排空，管理员的恢复被吞掉。
func TestLateDrainAcknowledgementDoesNotUndoAnAdminResumePostgres(t *testing.T) {
	agent := newAgentFixture(t).enrolledAgent(t, "late-ack-agent")
	agent.start(t)
	agent.drain(t, true)
	drainCommand := agent.command(t, "drain")
	agent.drain(t, false)

	if err := jobcenter.JobCenter().AgentCommandAck(context.Background(), agent.identity, jobmodel.AgentCommandAckInput{
		AgentId: agent.identity.AgentId, CommandId: drainCommand.Id, Status: "completed",
	}); err != nil {
		t.Fatal(err)
	}

	if status := agent.status(t); status == "draining" {
		t.Fatal("a drain acknowledgement must not put back a drain the admin already resumed")
	}
	commands := agent.commandTypes(t)
	if slices.Contains(commands, "drain") || !slices.Contains(commands, "resume") {
		t.Fatalf("the Server must keep resuming the Agent, got commands %v", commands)
	}
}

// 排空接口只在管理员要求排空的状态真的变化时才动节点：字段权限按 drain_requested 比对，只读用户提交与库里相同的值
// 能通过；修复前这样的请求照样重写状态，Agent 自己停机排空时会被改成离线，Server 随后给正在停机的进程下发恢复。
func TestDrainRequestThatChangesNothingLeavesTheNodeAlonePostgres(t *testing.T) {
	agent := newAgentFixture(t).enrolledAgent(t, "unchanged-drain-agent")
	agent.start(t)
	agent.heartbeat(t, true)

	agent.drain(t, false)

	if status := agent.status(t); status != "draining" {
		t.Fatalf("an unchanged drain request must leave the node as it was, got %s", status)
	}
	if commands := agent.commandTypes(t); slices.Contains(commands, "resume") {
		t.Fatalf("an unchanged drain request must not resume an Agent that is stopping, got commands %v", commands)
	}
}
