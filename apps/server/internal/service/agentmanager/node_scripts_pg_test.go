package agentmanager

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo-agent-scriptspec"

	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/service/jobcenter"
)

// Agent 注册时报的内置脚本清单要存进节点：任务编辑据此列出可选的脚本，分配执行据此只发给有这个脚本的节点。
// 修复前注册只校验清单、没有写进 agent_node.scripts，环境里永远选不到脚本。
func TestRegisterStoresTheReportedBuiltInScriptsPostgres(t *testing.T) {
	agent := newAgentFixture(t).enrolledAgent(t, "script-catalog-agent")
	scripts := []scriptspec.Spec{
		{Type: "python", Name: "example_echo", Digest: strings.Repeat("b", 64), Params: []scriptspec.Param{{Name: "message", Type: "string", Required: true}}},
		{Type: "go", Name: "example_echo"},
	}
	if _, err := jobcenter.JobCenter().AgentRegister(context.Background(), agent.identity, jobmodel.AgentRegisterInput{
		AgentId: agent.identity.AgentId, Environment: agent.identity.EnvironmentCode, Hostname: "script-host", Version: "1.2.3",
		Os: "linux", Arch: "amd64", Capabilities: []string{"python", "go"}, Scripts: scripts, TotalSlots: 1,
	}); err != nil {
		t.Fatal(err)
	}
	stored, err := g.DB().GetValue(context.Background(),
		"SELECT scripts::text FROM shared.agent_node WHERE tenant_id=$1 AND id=$2", agent.identity.TenantId, agent.identity.AgentRecordId)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stored.String(), `"example_echo"`) || !strings.Contains(stored.String(), strings.Repeat("b", 64)) ||
		!strings.Contains(stored.String(), `"go"`) {
		t.Fatalf("registered scripts were not stored: %s", stored.String())
	}
}
