package cmd

import (
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestAgentRuntimeAndJobCenterSchemasAreTenantScoped(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../manifest/sql/public.sql")
		sharedSQL := readInitSQL(t, "../../manifest/sql/shared.sql")

		for _, table := range []string{"agent_identity_locator", "open_api_access_locator"} {
			t.Assert(strings.Contains(publicSQL, "CREATE TABLE public."+table), true)
		}
		for _, table := range []string{
			"agent_runtime_environment", "agent_configuration", "agent_enrollment_ticket", "agent_node",
			"agent_certificate_authority", "agent_node_certificate", "agent_diagnostic_sample",
			"job_definition", "job_dependency", "job_execution", "job_execution_shard",
			"job_execution_attempt", "job_log_chunk", "job_alert_rule", "job_alert_event",
		} {
			t.Assert(strings.Contains(sharedSQL, "CREATE TABLE shared."+table), true)
			t.Assert(strings.Contains(sharedSQL, "ALTER TABLE shared."+table+" ENABLE ROW LEVEL SECURITY"), true)
			t.Assert(strings.Contains(sharedSQL, "ALTER TABLE shared."+table+" FORCE ROW LEVEL SECURITY"), true)
			t.Assert(strings.Contains(sharedSQL, "CREATE POLICY tenant_isolation_"+table), true)
		}
		for _, removed := range []string{"job_agent_identity_locator", "job_executor_group", "job_agent"} {
			t.Assert(strings.Contains(publicSQL, "CREATE TABLE public."+removed), false)
			t.Assert(strings.Contains(sharedSQL, "CREATE TABLE shared."+removed), false)
		}
		t.Assert(strings.Contains(sharedSQL, "CREATE UNIQUE INDEX uk_job_alert_event_dedupe_v2 ON shared.job_alert_event"), true)
		jobDefinition := regexp.MustCompile(`(?is)CREATE TABLE shared\.job_definition\s*\((.*?)\);`).FindStringSubmatch(sharedSQL)
		t.Assert(len(jobDefinition), 2)
		t.Assert(strings.Contains(jobDefinition[1], "handler_type"), true)
		t.Assert(strings.Contains(jobDefinition[1], "handler_name"), false)
		alertRule := regexp.MustCompile(`(?is)CREATE TABLE shared\.job_alert_rule\s*\((.*?)\);`).FindStringSubmatch(sharedSQL)
		t.Assert(len(alertRule), 2)
		t.Assert(strings.Contains(alertRule[1], "channel character varying(16)"), true)
		t.Assert(strings.Contains(alertRule[1], "channels jsonb"), false)
	})
}

func TestPublicLocatorsContainRoutingDataOnly(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../manifest/sql/public.sql")
		for table, required := range map[string][]string{
			"agent_identity_locator":  {"token_id", "tenant_id", "runtime_environment_id", "node_id", "agent_type", "status"},
			"open_api_access_locator": {"key_id", "tenant_id", "record_id", "kind"},
		} {
			re := regexp.MustCompile(`(?is)CREATE TABLE public\.` + table + `\s*\((.*?)\);`)
			match := re.FindStringSubmatch(publicSQL)
			t.Assert(len(match), 2)
			definition := strings.ToLower(match[1])
			for _, column := range required {
				t.Assert(strings.Contains(definition, column), true)
			}
			for _, forbidden := range []string{"secret", "token_hash", "credential", "payload"} {
				t.Assert(strings.Contains(definition, forbidden), false)
			}
		}
	})
}

func TestAgentCredentialAndCAPrivateKeyStorageContracts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../manifest/sql/public.sql")
		sharedSQL := strings.ToLower(readInitSQL(t, "../../manifest/sql/shared.sql"))
		t.Assert(strings.Contains(publicSQL, "chk_agent_identity_locator_status CHECK (status IN ('active', 'disabled', 'revoked'))"), true)
		for _, required := range []string{
			"secret_hash character varying", "private_key_ciphertext jsonb not null",
			"chk_agent_certificate_authority_ciphertext",
		} {
			t.Assert(strings.Contains(sharedSQL, required), true)
		}
		for _, forbidden := range []string{"private_key_pem", "api_token_plain", "secret_plain"} {
			t.Assert(strings.Contains(sharedSQL, forbidden), false)
		}
	})
}

func TestAgentManagerAndJobCenterMenusAreSeeded(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sharedSQL := readInitSQL(t, "../../manifest/sql/shared.sql")
		for _, required := range []string{
			"'AgentManager', 'menu.seed.AgentManager', '/agent-manager'",
			"'AgentNodes', 'menu.seed.AgentNodes', '/agent-manager/nodes'",
			"#/views/agent-manager/environments/index.vue",
			"#/views/agent-manager/nodes/index.vue",
			"#/views/agent-manager/configuration/index.vue",
			"#/views/agent-manager/diagnostics/index.vue",
			"'agent-manager:environment:manage'", "'agent-manager:node:list'",
			"'agent-manager:configuration:manage'", "'agent-manager:ca:manage'",
			"'agent-manager:configuration:package'", "'AgentConfigurationPackage'",
			"'agent-manager:diagnostic:list'", "'job-center:job:script'",
			"'JobCenterAlertList', 'menu.seed.JobCenterAlertList'",
			"'JobCenterConfiguration', 'menu.seed.JobCenterConfiguration', '/task-center/configuration'",
			"#/views/task-center/configuration/index.vue",
			"'job-center:configuration:list'", "'job-center:configuration:manage'",
		} {
			t.Assert(strings.Contains(sharedSQL, required), true)
		}
		for _, removed := range []string{
			"#/views/task-center/agents/index.vue", "'job-center:agent:", "'job-center:executor-group:",
			"'agent-manager:node:credential'", "'agent-manager:node:certificate'",
		} {
			t.Assert(strings.Contains(sharedSQL, removed), false)
		}
	})
}

func TestTaskAgentTrustedExecutionLivesInConfiguration(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sharedSQL := readInitSQL(t, "../../manifest/sql/shared.sql")
		t.Assert(strings.Contains(sharedSQL, "CREATE TABLE shared.agent_configuration"), true)
		t.Assert(strings.Contains(sharedSQL, "trusted_execution boolean DEFAULT false NOT NULL"), true)
		t.Assert(strings.Contains(sharedSQL, "CREATE TABLE shared.job_executor_group"), false)
	})
}
