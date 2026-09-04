package cmd

import (
	"os"
	"strings"
	"testing"
)

func TestJobCenterRoutesAndEngineAreMounted(t *testing.T) {
	source, err := os.ReadFile("cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)

	for _, expected := range []string{
		`group.Group("/job-center"`,
		`group.Bind(admin.JobCenter.Overview)`,
		`group.Bind(admin.JobCenter.JobList)`,
		`group.Bind(admin.JobCenter.JobOptions)`,
		`group.Bind(admin.JobCenter.TaskEnvironmentOptions)`,
		`group.Bind(admin.JobCenter.TaskAgentConfigurationList)`,
		`group.Bind(admin.JobCenter.TaskAgentConfigurationSave)`,
		`group.Bind(admin.JobCenter.ExecutionList)`,
		`group.Bind(admin.JobCenter.AlertRuleList)`,
		`group.Group("/agent-manager"`,
		`group.Bind(admin.AgentManager.RuntimeEnvironmentOptions)`,
		`group.Bind(admin.AgentManager.NodeList)`,
		`group.Bind(admin.AgentManager.ConfigurationList)`,
		`group.Bind(admin.AgentManager.DiagnosticList)`,
		`group.Bind(admin.JobCenter.AlertRuleSave)`,
		`group.Bind(admin.JobCenter.AlertRuleDelete)`,
		`group.Bind(admin.JobCenter.AlertRuleStatus)`,
		`group.Bind(admin.JobCenter.AlertEventList)`,
		`group.Bind(admin.JobCenter.AlertEventRetry)`,
		`group.Bind(clientApi.Job.Trigger)`,
		`jobcenterService.JobCenter().Start(ctx)`,
		`agentmanagerService.AgentManager().Start(ctx)`,
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("job center integration is missing %q", expected)
		}
	}
}

func TestSystemCronEngineRemainsMountedAlongsideJobCenter(t *testing.T) {
	source, err := os.ReadFile("cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	if !strings.Contains(text, `service.CronEngine().Start(ctx)`) {
		t.Fatal("system maintenance cron engine must remain mounted")
	}
}

func TestJobCenterStartFailureStopsServerStartup(t *testing.T) {
	raw, err := os.ReadFile("cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	start := strings.Index(text, `if err := jobcenterService.JobCenter().Start(ctx); err != nil {`)
	if start < 0 {
		t.Fatal("job center startup guard is missing")
	}
	section := text[start:]
	end := strings.Index(section, "\n\t\t\t}")
	if end < 0 || !strings.Contains(section[:end], "return err") {
		t.Fatal("job center configuration or encryption rotation failure must stop server startup")
	}
}
