package cmd

import (
	"os"
	"strings"
	"testing"
)

func TestAgentTrafficUsesDedicatedMTLSWebSocketGateway(t *testing.T) {
	raw, err := os.ReadFile("cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, legacy := range []string{
		`group.Bind(clientApi.Job.AgentRegister)`,
		`group.Bind(clientApi.Job.AgentHeartbeat)`,
		`group.Bind(clientApi.Job.AgentPoll)`,
		`group.Bind(clientApi.Job.AgentStart)`,
		`group.Bind(clientApi.Job.AgentRenew)`,
		`group.Bind(clientApi.Job.AgentLogs)`,
		`group.Bind(clientApi.Job.AgentComplete)`,
		`group.Bind(clientApi.Job.AgentCommand)`,
	} {
		if strings.Contains(text, legacy) {
			t.Fatalf("legacy bearer-only Agent route remains mounted: %s", legacy)
		}
	}
	for _, expected := range []string{
		`group.Bind(clientApi.Job.Trigger)`,
		`agentmanagerService.AgentManager().RegisterProvider(agentmanagerService.NewTaskProvider(jobcenterService.JobCenter()))`,
		`agentmanagerService.AgentManager().Start(ctx)`,
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("Agent Manager startup integration is missing %q", expected)
		}
	}
}

func TestAgentManagerAdminConnectionListIsBound(t *testing.T) {
	raw, err := os.ReadFile("cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, expected := range []string{`group.Group("/agent-manager"`, `group.Bind(admin.AgentManager.ConnectionList)`} {
		if !strings.Contains(text, expected) {
			t.Fatalf("missing Agent Manager admin route: %s", expected)
		}
	}
}
