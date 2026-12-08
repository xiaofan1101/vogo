package cmd

import (
	"os"
	"strings"
	"testing"
)

func TestAgentRuntimeSchemaReplacesTaskExecutorTables(t *testing.T) {
	shared := mustReadContractFile(t, "../../manifest/sql/shared.sql")
	public := mustReadContractFile(t, "../../manifest/sql/public.sql")

	for _, required := range []string{
		"CREATE TABLE shared.agent_runtime_environment",
		"CREATE TABLE shared.agent_node",
		"CREATE TABLE shared.agent_enrollment_ticket",
		"CREATE TABLE shared.agent_configuration",
		"CREATE TABLE shared.agent_certificate_authority",
		"CREATE TABLE shared.agent_node_certificate",
		"CREATE TABLE shared.agent_diagnostic_sample",
		"runtime_environment_id bigint NOT NULL",
		"agent_selector jsonb DEFAULT '{}'::jsonb NOT NULL",
		"machine_id character varying(128) NOT NULL",
		"chk_agent_enrollment_ticket_status CHECK (status IN ('issued', 'consumed', 'revoked', 'expired'))",
		"CREATE UNIQUE INDEX uk_agent_enrollment_ticket_token_hash",
		"ALTER TABLE shared.agent_enrollment_ticket ENABLE ROW LEVEL SECURITY",
		"ALTER TABLE shared.agent_enrollment_ticket FORCE ROW LEVEL SECURITY",
	} {
		if !strings.Contains(shared, required) {
			t.Fatalf("missing Agent runtime schema contract %q", required)
		}
	}
	for _, forbidden := range []string{
		"CREATE TABLE shared.job_executor_group",
		"CREATE TABLE shared.job_agent",
		"executor_group_id",
		"#/views/task-center/agents/index.vue",
		"job-center:executor-group:",
		"job-center:agent:",
	} {
		if strings.Contains(shared, forbidden) {
			t.Fatalf("legacy Task Center executor contract remains: %q", forbidden)
		}
	}

	if !strings.Contains(public, "CREATE TABLE public.agent_identity_locator") {
		t.Fatal("generic Agent identity locator is missing")
	}
	if strings.Contains(public, "job_agent_identity_locator") {
		t.Fatal("Task-specific Agent locator must be removed")
	}
}

func TestAgentManagerMenusCoverRuntimeNodesConfigurationAndDiagnostics(t *testing.T) {
	shared := mustReadContractFile(t, "../../manifest/sql/shared.sql")
	for _, required := range []string{
		"'/agent-manager/environments'",
		"'/agent-manager/nodes'",
		"'/agent-manager/configuration'",
		"'/agent-manager/diagnostics'",
		"agent-manager:environment:list",
		"agent-manager:node:list",
		"agent-manager:configuration:list",
		"agent-manager:diagnostic:list",
	} {
		if !strings.Contains(shared, required) {
			t.Fatalf("missing Agent Manager menu or permission %q", required)
		}
	}
}

func TestAgentEnrollmentReplacesManualNodeProvisioning(t *testing.T) {
	cmd := mustReadContractFile(t, "../router/routes.go")
	for _, required := range []string{
		`group.Bind(admin.AgentManager.ConfigurationPackage)`,
		`group.Bind(admin.AgentManager.NodeApprove)`,
	} {
		if !strings.Contains(cmd, required) {
			t.Fatalf("missing automatic Agent enrollment route %q", required)
		}
	}
	for _, forbidden := range []string{
		`group.Bind(admin.AgentManager.NodeCredential)`,
		`group.Bind(admin.AgentManager.NodeCertificateIssue)`,
		`group.Bind(admin.AgentManager.NodeCertificateRevoke)`,
	} {
		if strings.Contains(cmd, forbidden) {
			t.Fatalf("manual Agent provisioning route remains mounted: %q", forbidden)
		}
	}
}

func TestAgentEnrollmentUsesOneTimeTicketsAndExplicitApproval(t *testing.T) {
	api := mustReadContractFile(t, "../../api/admin/agentmanager/configuration.go")
	nodeAPI := mustReadContractFile(t, "../../api/admin/agentmanager/node.go")
	controller := mustReadContractFile(t, "../controller/admin/agentmanager/configuration.go")
	cmd := mustReadContractFile(t, "../router/routes.go")
	permissions := mustReadContractFile(t, "../middleware/permission.go")
	packageService := mustReadContractFile(t, "../service/agentmanager/package.go")
	shared := mustReadContractFile(t, "../../manifest/sql/shared.sql")
	for _, required := range []string{
		"ConfigurationPackageReq",
		`POST /admin/agent-manager/configurations/package`,
		`v:"in:pending,ticket#agent.activation_invalid"`,
		"ValidityMinutes",
		"NodeApproveReq",
		`POST /admin/agent-manager/nodes/approve`,
		"agent-manager:node:approve",
		"'AgentNodeApprove'",
		"ConfigurationEnrollmentTicket(ctx",
	} {
		combined := api + nodeAPI + permissions + packageService + shared
		if !strings.Contains(combined, required) {
			t.Fatalf("missing one-time enrollment or approval contract %q", required)
		}
	}
	publicSurface := api + controller + cmd + permissions
	for _, forbidden := range []string{
		"EnrollmentTokenConfigured",
		"ConfigurationEnrollmentTokenReq",
		"ConfigurationEnrollmentTicketReq",
		"ConfigurationEnrollmentTicketRes",
		`/configurations/enrollment-ticket`,
		`group.Bind(admin.AgentManager.ConfigurationEnrollmentTicket)`,
	} {
		if strings.Contains(publicSurface, forbidden) {
			t.Fatalf("standalone plaintext enrollment ticket contract remains: %q", forbidden)
		}
	}
}

func TestAgentPackageAppendsOnlyTenantBootstrapData(t *testing.T) {
	api := mustReadContractFile(t, "../../api/admin/agentmanager/configuration.go")
	controller := mustReadContractFile(t, "../controller/admin/agentmanager/configuration.go")
	service := mustReadContractFile(t, "../service/agentmanager/package.go")
	permissions := mustReadContractFile(t, "../middleware/permission.go")
	shared := mustReadContractFile(t, "../../manifest/sql/shared.sql")
	combined := api + controller + service + permissions + shared
	for _, required := range []string{
		"ConfigurationPackageReq", "ConfigurationPackage(ctx", "agentbundle.Pack",
		"TenantID:", "Environment:", "EnrollmentToken:",
		"agent-manager:configuration:package", "'AgentConfigurationPackage'",
		`Header().Set("Cache-Control", "no-store")`,
	} {
		if !strings.Contains(combined, required) {
			t.Fatalf("missing Agent package contract %q", required)
		}
	}
	for _, forbidden := range []string{"MachineID:", "AgentID:", "BearerToken:", "PrivateKey:"} {
		if strings.Contains(service, forbidden) {
			t.Fatalf("runtime-generated identity or credential leaked into package footer: %q", forbidden)
		}
	}
}

func TestCommonAgentConfigurationExcludesTaskExecutionPolicy(t *testing.T) {
	api := mustReadContractFile(t, "../../api/admin/agentmanager/configuration.go")
	for _, forbidden := range []string{
		"RouteStrategy", "BlockStrategy", "MaxConcurrency", "TrustedExecution", `json:"settings"`,
	} {
		if strings.Contains(api, forbidden) {
			t.Fatalf("Task-only field remains in common Agent configuration API: %q", forbidden)
		}
	}
	if !strings.Contains(api, "max:3650") {
		t.Fatal("Agent certificate validity must allow up to ten years (3650 days)")
	}
}

func TestPlatformAgentRuntimeEnvironmentRoutesAreMountedSeparately(t *testing.T) {
	cmd := mustReadContractFile(t, "../router/routes.go")
	for _, required := range []string{
		`group.Group("/platform"`,
		`group.Group("/agent-manager"`,
		`group.Bind(admin.AgentManager.PlatformTenantOptions)`,
		`group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentList)`,
		`group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentSave)`,
		`group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentStatus)`,
		`group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentDelete)`,
	} {
		if !strings.Contains(cmd, required) {
			t.Fatalf("missing platform Agent runtime route %q", required)
		}
	}
}

func TestAgentPrivateKeysAreCiphertextOnlyAtRest(t *testing.T) {
	shared := strings.ToLower(mustReadContractFile(t, "../../manifest/sql/shared.sql"))
	start := strings.Index(shared, "create table shared.agent_certificate_authority")
	if start < 0 {
		t.Fatal("Agent certificate authority table is missing")
	}
	end := strings.Index(shared[start:], ");")
	if end < 0 {
		t.Fatal("Agent certificate authority table is incomplete")
	}
	definition := shared[start : start+end]
	if !strings.Contains(definition, "private_key_ciphertext") {
		t.Fatal("encrypted CA private key column is missing")
	}
	for _, forbidden := range []string{"private_key_pem", "private_key_plaintext"} {
		if strings.Contains(definition, forbidden) {
			t.Fatalf("plaintext CA private key column is forbidden: %s", forbidden)
		}
	}
}

func mustReadContractFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
