package agent

import (
	"os"
	"strings"
	"testing"
)

func TestComputeAgentManagementUsesGoFrameOrm(t *testing.T) {
	raw, err := os.ReadFile("agent.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	for _, want := range []string{
		"dao.SysComputeAgent.Ctx(ctx)",
		"dao.SysComputeAgentFieldProfile.Ctx(ctx)",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("agent service should contain %q", want)
		}
	}
	for _, want := range []string{
		"agent.auth.clockSkewSeconds",
		"agent.auth.requireMtls",
		"agent.auth.enrollTokens",
	} {
		if strings.Contains(source, want) {
			t.Fatalf("agent service should not depend on removed auth config key %q", want)
		}
	}
	if strings.Contains(source, "g.DB()") {
		t.Fatal("agent service should use generated dao/do instead of g.DB()")
	}
}
