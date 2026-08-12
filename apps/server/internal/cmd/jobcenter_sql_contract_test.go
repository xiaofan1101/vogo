package cmd

import (
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestJobCenterInitSQLContainsTenantSchemaAndRoutingLocators(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../manifest/sql/public.sql")
		sharedSQL := readInitSQL(t, "../../manifest/sql/shared.sql")

		for _, table := range []string{
			"job_agent_identity_locator",
			"job_trigger_identity_locator",
		} {
			t.Assert(strings.Contains(publicSQL, "CREATE TABLE public."+table), true)
		}
		for _, table := range []string{
			"job_executor_group",
			"job_agent",
			"job_definition",
			"job_dependency",
			"job_execution",
			"job_execution_shard",
			"job_execution_attempt",
			"job_log_chunk",
			"job_alert_rule",
			"job_alert_event",
		} {
			t.Assert(strings.Contains(sharedSQL, "CREATE TABLE shared."+table), true)
			t.Assert(strings.Contains(sharedSQL, "ALTER TABLE shared."+table+" ENABLE ROW LEVEL SECURITY"), true)
			t.Assert(strings.Contains(sharedSQL, "ALTER TABLE shared."+table+" FORCE ROW LEVEL SECURITY"), true)
			t.Assert(strings.Contains(sharedSQL, "CREATE POLICY tenant_isolation_"+table), true)
		}
	})
}

func TestJobCenterPublicLocatorsContainRoutingDataOnly(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../manifest/sql/public.sql")
		for table, required := range map[string][]string{
			"job_agent_identity_locator":   {"token_id", "tenant_id", "agent_id", "status"},
			"job_trigger_identity_locator": {"token_id", "tenant_id", "job_id", "status"},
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

func TestJobAgentLocatorSupportsReversibleDisable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../manifest/sql/public.sql")
		t.Assert(strings.Contains(publicSQL, "chk_job_agent_identity_locator_status CHECK (status IN ('active', 'disabled', 'revoked'))"), true)
	})
}

func TestJobCenterInitSQLConstrainsStatusesAndNeverStoresPlaintextTokens(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sharedSQL := strings.ToLower(readInitSQL(t, "../../manifest/sql/shared.sql"))
		for _, needle := range []string{
			"api_trigger_enabled boolean",
			"api_token_id character varying",
			"api_token_hash character varying",
			"secret_hash character varying",
			"check (status in ('disabled', 'enabled'))",
			"check (misfire_policy in ('ignore', 'fire_once', 'catch_up'))",
			"check (status in ('queued', 'dispatching', 'running', 'succeeded', 'failed', 'timed_out', 'cancelling', 'cancelled', 'skipped'))",
		} {
			t.Assert(strings.Contains(sharedSQL, needle), true)
		}
		for _, forbidden := range []string{"api_token_plain", "secret_plain"} {
			t.Assert(strings.Contains(sharedSQL, forbidden), false)
		}
	})
}

func TestJobCenterMenusAndPermissionsAreSeeded(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sharedSQL := readInitSQL(t, "../../manifest/sql/shared.sql")
		for _, needle := range []string{
			"'JobCenter', '任务中心', '/task-center'",
			"#/views/task-center/overview/index.vue",
			"#/views/task-center/jobs/index.vue",
			"#/views/task-center/agents/index.vue",
			"#/views/task-center/executions/index.vue",
			"'job-center:job:add'",
			"'job-center:job:edit'",
			"'job-center:job:delete'",
			"'job-center:job:status'",
			"'job-center:job:trigger'",
			"'job-center:job:script'",
			"'job-center:agent:credential'",
			"'job-center:agent:status'",
			"'job-center:agent:drain'",
			"'job-center:agent:delete'",
			"'job-center:execution:cancel'",
			"'job-center:execution:retry'",
			"'JobCenterAlertList', '查看告警规则与投递记录'",
			"'JobCenterAlertManage', '管理告警规则与失败重试'",
		} {
			t.Assert(strings.Contains(sharedSQL, needle), true)
		}
	})
}

func TestJobCenterScriptHandlersRequireTrustedExecutorGroups(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sharedSQL := readInitSQL(t, "../../manifest/sql/shared.sql")
		t.Assert(strings.Contains(sharedSQL, "trusted_execution boolean DEFAULT false NOT NULL"), true)
		t.Assert(strings.Contains(sharedSQL, "'job-center:job:script'"), true)
	})
}
