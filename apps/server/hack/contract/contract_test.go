package contract

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestGenerateIncludesBoundRoutesAndPermissions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)

		payment := findEndpoint(spec.Endpoints, "POST", "/api/v1/payment/callback")
		t.Assert(payment.Request, "CommercePaymentCallbackReq")
		t.Assert(payment.Permission, "public")

		login := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/auth/login")
		t.Assert(login.Request, "LoginReq")
		t.Assert(login.Permission, "public")

		restore := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/platform/backup/restore")
		t.Assert(restore.Request, "TenantBackupRestoreReq")
		t.Assert(restore.Permission, "tenant:backup:restore")

		dataSource := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/data-integration/source/list")
		t.Assert(dataSource.Request, "DataIntegrationSourceListReq")
		t.Assert(dataSource.Permission, "data-integration:source:list")

		sink := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/data-integration/sink/list")
		t.Assert(sink.Request, "DataIntegrationSinkListReq")
		t.Assert(sink.Permission, "data-integration:sink:list")

		agent := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/agent/list")
		t.Assert(agent.Request, "AgentListReq")
		t.Assert(agent.Permission, "agent:list")

		agentApprove := findEndpoint(spec.Endpoints, "POST", "/api/v1/admin/agent/approve")
		t.Assert(agentApprove.Request, "AgentApproveReq")
		t.Assert(agentApprove.Permission, "agent:approve")

		oldAgent := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/execution/agent/list")
		t.Assert(oldAgent.Request, "")

		ingest := findEndpoint(spec.Endpoints, "POST", "/api/v1/data-integration/ingest")
		t.Assert(ingest.Request, "DataIntegrationIngestReq")
		t.Assert(ingest.Permission, "public")

		oldDataSource := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/data/source/list")
		t.Assert(oldDataSource.Request, "")

		oldSink := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/data-integration/output-source/list")
		t.Assert(oldSink.Request, "")

		strategy := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/strategy/list")
		t.Assert(strategy.Request, "StrategyListReq")
		t.Assert(strategy.Permission, "strategy:policy:list")

		eventSchema := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/strategy/event-schema/list")
		t.Assert(eventSchema.Request, "StrategyEventSchemaListReq")
		t.Assert(eventSchema.Permission, "strategy:event-schema:list")

		oldRule := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/rule/list")
		t.Assert(oldRule.Request, "")

		oldRuleIngest := findEndpoint(spec.Endpoints, "POST", "/api/v1/rule/ingest")
		t.Assert(oldRuleIngest.Request, "")

		userInfo := findEndpoint(spec.Endpoints, "GET", "/api/v1/admin/user/info")
		t.Assert(userInfo.Request, "GetUserInfoReq")
		t.Assert(userInfo.Permission, "exempt")

		for _, endpoint := range spec.Endpoints {
			t.AssertNE(endpoint.Permission, "missing")
		}
	})
}

func TestRenderOpenAPIContainsGeneratedPaths(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		spec, err := Generate(projectRoot(t))
		t.AssertNil(err)

		raw, err := RenderOpenAPI(spec)
		t.AssertNil(err)
		text := string(raw)
		t.AssertNE(text, "")
		t.Assert(stringsContains(text, `"/api/v1/admin/platform/backup/restore"`), true)
		t.Assert(stringsContains(text, `"x-permission": "tenant:backup:restore"`), true)
		t.Assert(stringsContains(text, `"/api/v1/payment/callback"`), true)
	})
}

func TestGeneratedFilesAreCurrent(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := projectRoot(t)
		spec, err := Generate(root)
		t.AssertNil(err)

		expectedOpenAPI, err := RenderOpenAPI(spec)
		t.AssertNil(err)
		expectedOpenAPI = append(expectedOpenAPI, '\n')

		generatedDir := filepath.Join(root, "..", "..", "docs", "generated")
		actualContract, err := os.ReadFile(filepath.Join(generatedDir, "admin-api-contract.md"))
		t.AssertNil(err)
		actualOpenAPI, err := os.ReadFile(filepath.Join(generatedDir, "admin-openapi.json"))
		t.AssertNil(err)

		t.Assert(string(actualContract), string(RenderMarkdown(spec)))
		t.Assert(string(actualOpenAPI), string(expectedOpenAPI))
	})
}

func projectRoot(t *gtest.T) string {
	_, file, _, ok := runtime.Caller(0)
	t.Assert(ok, true)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func findEndpoint(endpoints []Endpoint, method, path string) Endpoint {
	for _, endpoint := range endpoints {
		if endpoint.Method == method && endpoint.Path == path {
			return endpoint
		}
	}
	return Endpoint{}
}

func stringsContains(text, needle string) bool {
	return strings.Contains(text, needle)
}
