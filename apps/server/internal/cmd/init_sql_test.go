package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestInitSQLMatchesCurrentRuntimeSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../manifest/sql/public.sql")
		sharedSQL := readInitSQL(t, "../../manifest/sql/shared.sql")

		requiredPublic := []string{
			"CREATE SCHEMA IF NOT EXISTS public",
			"CREATE TABLE public.tenant",
			"CREATE TABLE public.tenant_package",
			"CREATE TABLE public.tenant_schema_version",
			"CREATE TABLE public.tenant_subscription",
			"CREATE TABLE public.tenant_order",
			"CREATE TABLE public.tenant_payment",
			"CREATE TABLE public.tenant_refund",
			"CREATE TABLE public.tenant_payment_reconcile",
			"CREATE TABLE public.tenant_backup_record",
			"CREATE TABLE public.platform_audit_log",
			"CREATE TABLE public.cron_distributed_lock",
			"INSERT INTO public.tenant",
		}
		for _, needle := range requiredPublic {
			t.Assert(strings.Contains(publicSQL, needle), true)
		}
		t.Assert(strings.Contains(publicSQL, "shared."), false)

		requiredShared := []string{
			"CREATE SCHEMA IF NOT EXISTS shared",
			"CREATE TABLE shared.admin_user",
			"CREATE TABLE shared.admin_role_dept",
			"CREATE TABLE shared.admin_user_data_scope",
			"CREATE TABLE shared.sys_log",
			"CREATE TABLE shared.sys_attachment_delete_queue",
			"CREATE TABLE shared.sys_cron_log",
			"CREATE TABLE shared.sys_rule_set",
			"CREATE TABLE shared.sys_rule",
			"CREATE TABLE shared.sys_rule_action",
			"CREATE TABLE shared.sys_data_integration_field_template",
			"CREATE TABLE shared.sys_rule_action_definition",
			"CREATE TABLE shared.sys_rule_execution_log",
			"CREATE TABLE shared.sys_rule_event_queue",
			"CREATE TABLE shared.sys_data_integration_source",
			"CREATE TABLE shared.sys_data_integration_clean_task",
			"CREATE TABLE shared.sys_data_integration_sink",
			"CREATE TABLE shared.sys_data_integration_clean_log",
			"CREATE TABLE shared.sys_rule_output_log",
			"sink_type character varying(32) NOT NULL",
			"clean_enabled boolean DEFAULT false NOT NULL",
			"clean_config jsonb DEFAULT '{}'::jsonb NOT NULL",
			"clean_error_policy character varying(16) DEFAULT 'skip'::character varying NOT NULL",
			"dispatch_config jsonb DEFAULT '{\"targets\":[{\"type\":\"strategy_engine\",\"enabled\":true}],\"mode\":\"parallel\",\"failurePolicy\":\"continue\"}'::jsonb NOT NULL",
			"CREATE TABLE shared.sys_security_event",
			"CREATE TABLE shared.sys_security_ip_block",
			"CREATE TABLE shared.sys_security_account_lock",
			"CREATE TABLE shared.sys_app",
			"CREATE TABLE shared.tenant_member",
			"CREATE TABLE shared.tenant_member_level",
			"CREATE TABLE shared.cms_article",
			"CREATE TABLE shared.cms_block",
			"'admin'",
			"'tenant_expire_check'",
			"'attachment_delete_queue'",
			"'strategy_event_queue'",
			"'data_integration_source_poll'",
			"'member:tenant-member:list'",
			"'cms:article:list'",
			"'system:cron-log:list'",
			"'system:migration:list'",
			"'system:storage:list'",
			"'strategy:set:list'",
			"'strategy:policy:list'",
			"'strategy:policy:test'",
			"'strategy:event-schema:list'",
			"'strategy:action:list'",
			"'strategy:log:list'",
			"'strategy:log:retry'",
			"'data-integration:source:list'",
			"'data-integration:clean:list'",
			"'data-integration:sink:list'",
			"'execution:agent:list'",
			"'data-integration:field-template:list'",
			"'data-integration:clean:sample'",
			"'security:event:list'",
			"'security:block-ip:list'",
			"'security:account:unlock'",
			"(200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, '', '', FALSE, FALSE, 1, 1",
			"(300, 'default', 0, 1, '0/', 'Monitor', '系统监控', '/monitor', '', 'lucide:activity', 1, '', '', FALSE, FALSE, 1, 2",
			"(400, 'default', 0, 1, '0/', 'Tenant', '租户管理', '/tenant', '', 'lucide:building-2', 1, '', '', FALSE, FALSE, 1, 3",
			"(600, 'default', 0, 1, '0/', 'Member', '会员管理', '/member', '', 'lucide:users-round', 1, '', '', FALSE, FALSE, 1, 4",
			"(700, 'default', 0, 1, '0/', 'Content', '内容管理', '/cms', '', 'lucide:newspaper', 1, '', '', FALSE, FALSE, 1, 5",
			"(500, 'default', 0, 1, '0/', 'DevTools', '开发工具', '/dev', '', 'lucide:code', 1, '', '', FALSE, FALSE, 1, 6",
			"(1100, 'default', 0, 1, '0/', 'DataIntegration', '数据集成', '/data-integration', '', 'lucide:database', 1, '', '', FALSE, FALSE, 1, 7",
			"(1000, 'default', 0, 1, '0/', 'StrategyEngine', '策略引擎', '/strategy', '', 'lucide:workflow', 1, '', '', FALSE, FALSE, 1, 8",
			"(1300, 'default', 0, 1, '0/', 'ExecutionCenter', '执行中心', '/execution', '', 'lucide:server-cog', 1, '', '', FALSE, FALSE, 1, 9",
			"(203, 'default', 200, 2, '0/200/', 'MenuManagement', '菜单管理', '/system/menu'",
			"(1008, 'default', 1100, 2, '0/1100/', 'DataIntegrationSource', '数据源', '/data-integration/source'",
			"(1014, 'default', 1100, 2, '0/1100/', 'DataIntegrationClean', '数据清洗', '/data-integration/clean'",
			"(1003, 'default', 1100, 2, '0/1100/', 'DataIntegrationFieldTemplate', '字段模板', '/data-integration/field-template'",
			"(1015, 'default', 1100, 2, '0/1100/', 'DataIntegrationConfig', '数据集成配置', '/data-integration/config'",
			"(1301, 'default', 1300, 2, '0/1300/', 'ExecutionAgent', '执行节点', '/execution/agent'",
			"'ExecutionAgentListButton', '查看执行节点'",
			"'DataIntegrationFieldTemplateListButton', '查看字段模板'",
			"(1001, 'default', 1000, 2, '0/1000/', 'StrategyWorkbench', '工作台', '/strategy/workbench'",
			"(1002, 'default', 1000, 2, '0/1000/', 'StrategyList', '策略管理', '/strategy/list'",
			"(1009, 'default', 1000, 2, '0/1000/', 'StrategyEventSchema', '事件模型', '/strategy/event-schema'",
			"'StrategyEventSchemaListButton', '查看事件模型'",
			"(1004, 'default', 1000, 2, '0/1000/', 'StrategyActionList', '动作定义', '/strategy/action'",
			"(1005, 'default', 1000, 2, '0/1000/', 'StrategyTestRunner', '测试运行', '/strategy/test'",
			"(1006, 'default', 1000, 2, '0/1000/', 'StrategyExecutionLog', '执行日志', '/strategy/log'",
			"(1007, 'default', 1000, 2, '0/1000/', 'StrategySecurityDetection', '安全检测', '/strategy/security'",
			"(1010, 'default', 1000, 2, '0/1000/', 'StrategyIngestLog', '接入日志', '/strategy/ingest-log'",
			"(1012, 'default', 1000, 2, '0/1000/', 'StrategyOutputLog', '输出日志', '/strategy/output-log'",
			"(1013, 'default', 1000, 2, '0/1000/', 'StrategyEventQueue', '事件队列', '/strategy/event-queue'",
			"(1017, 'default', 1000, 2, '0/1000/', 'StrategyConfig', '策略配置', '/strategy/config'",
			"(503, 'default', 500, 2, '0/500/', 'VisualCodeGenerator', '可视化代码生成', '/dev/gen/visual', '#/views/dev/gen/visual.vue'",
			"(802, 'default', 200, 2, '0/200/', 'SystemCronLog', '任务日志', '/system/cron-log'",
			"(803, 'default', 200, 2, '0/200/', 'SystemMigration', '迁移状态', '/system/migration'",
			"(804, 'default', 200, 2, '0/200/', 'SystemStorage', '存储状态', '/system/storage'",
			"(900, 'default', 0, 1, '0/', 'About', '关于', '/about', '#/views/_core/about/index.vue'",
			"(11067, 'default', 1, 1100, NOW())",
			"(12061, 'default', 1, 1300, NOW())",
			"(12078, 'default', 1, 1301, NOW())",
			"(12079, 'default', 1, 13010, NOW())",
			"(12080, 'default', 1, 1017, NOW())",
			"(12062, 'default', 1, 100300, NOW())",
			"(14001, 'default', 1, 900, NOW())",
			"(14002, 'default', 2, 900, NOW())",
			"#/views/dev/gen/visual.vue",
			"#/views/system/cron-log/index.vue",
			"#/views/system/migration/index.vue",
			"#/views/system/storage/index.vue",
			"#/views/strategy/list/index.vue",
			"#/views/strategy/event-schema/index.vue",
			"#/views/strategy/security/index.vue",
			"#/views/data-integration/source/index.vue",
			"#/views/data-integration/clean/index.vue",
			"#/views/data-integration/field-template/index.vue",
			"#/views/data-integration/config/index.vue",
			"#/views/execution/agent/index.vue",
			"#/views/strategy/config/index.vue",
			"#/views/strategy/ingest-log/index.vue",
			"#/views/strategy/output-log/index.vue",
			"#/views/strategy/event-queue/index.vue",
			"'auth.login.failed'",
			"'permission.denied'",
			"'cron.task.finished'",
			"'security_request_high_risk_deny'",
			"'auth_login_failed_lock'",
			"'risk-http'",
			"'strategy-log'",
			"'output.send'",
			"'security.lock_account'",
			"condition_json jsonb DEFAULT '{}'::jsonb NOT NULL",
			"action_result jsonb DEFAULT '[]'::jsonb NOT NULL",
			"ALTER TABLE shared.sys_rule_set ENABLE ROW LEVEL SECURITY",
			"ALTER TABLE shared.sys_rule ENABLE ROW LEVEL SECURITY",
			"ALTER TABLE shared.sys_data_integration_source ENABLE ROW LEVEL SECURITY",
			"ALTER TABLE shared.sys_data_integration_clean_task ENABLE ROW LEVEL SECURITY",
			"ALTER TABLE shared.sys_data_integration_sink ENABLE ROW LEVEL SECURITY",
			"ALTER TABLE shared.sys_security_event ENABLE ROW LEVEL SECURITY",
			"ALTER TABLE shared.admin_role_dept ENABLE ROW LEVEL SECURITY",
			"ALTER TABLE shared.admin_user_data_scope ENABLE ROW LEVEL SECURITY",
		}
		for _, needle := range requiredShared {
			t.Assert(strings.Contains(sharedSQL, needle), true)
		}
		t.Assert(strings.Contains(sharedSQL, "public."), false)

		forbidden := []string{
			"'vben'",
			"CREATE TABLE shared.sys_oper_log",
			"API测试",
			"invoke_target', 'test'",
			"(200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, '', '', FALSE, FALSE, 1, 10",
			"(800, 'default', 0, 1, '0/', 'Ops', '运维管理'",
			"'OpsOverview'",
			"'OpsCronLog'",
			"'OpsMigration'",
			"'OpsStorage'",
			"'ops:cron-log:list'",
			"'ops:migration:list'",
			"'ops:storage:list'",
			"'运维总览'",
			"'ops:overview:list'",
			"'0/800/'",
			"'/ops/overview'",
			"'/system/rule'",
			"'/system/security'",
			"'/rule/data-source'",
			"'/rule/workbench'",
			"'/rule/list'",
			"'/rule/action'",
			"'/rule/test'",
			"'/rule/log'",
			"'/rule/security'",
			"'/rule/ingest-log'",
			"'/rule/output-log'",
			"'/rule/event-queue'",
			"'RuleEngine', '规则引擎'",
			"'RuleWorkbench'",
			"'RuleList', '规则管理'",
			"'RuleActionList'",
			"'RuleTestRunner'",
			"'RuleExecutionLog'",
			"'RuleSecurityDetection'",
			"'RuleIngestLog'",
			"'RuleOutputLog'",
			"'RuleEventQueue'",
			"'rule:set:list'",
			"'rule:rule:list'",
			"'rule:rule:test'",
			"'rule:log:list'",
			"'rule:log:retry'",
			"\"type\":\"rule_engine\"",
			"'/rule/data-clean'",
			"'/rule/agent'",
			"'/rule/field-template'",
			"'RuleDataSource', '数据源'",
			"'RuleDataClean', '数据清洗'",
			"'RuleAgent', '执行节点'",
			"'RuleFieldTemplate', '字段模板'",
			"'DataManagement'",
			"'DataSource', '数据源'",
			"'DataClean', '数据清洗'",
			"'DataAgent', '执行节点'",
			"'DataFieldTemplate', '字段模板'",
			"'/data/source'",
			"'/data/clean'",
			"'/data/agent'",
			"'/data/field-template'",
			"'data:source:",
			"'data:clean:",
			"'data:output-source:",
			"'data:agent:",
			"'data:field-template:",
			"#/views/rule/data-source/index.vue",
			"#/views/rule/ingest-task/index.vue",
			"#/views/rule/agent/index.vue",
			"#/views/rule/event-schema/index.vue",
			"'/rule/output-source'",
			"'RuleOutputSource', '数据输出'",
			"#/views/rule/output-source/index.vue",
			"'rule:data-source:",
			"'rule:data-clean:",
			"'rule:output-source:",
			"'data-integration:output-source:",
			"'/data-integration/output-source'",
			"'DataIntegrationOutputSource",
			"CREATE TABLE shared.sys_data_integration_output_source",
			"ALTER TABLE shared.sys_data_integration_output_source",
			"'/rule/ingest-task'",
			"'RuleIngestTask', '数据集成'",
			"'rule:ingest-task:",
			"'/rule/output-route'",
			"'RuleOutputRoute'",
			"'rule:output-route:",
			"#/views/rule/output-route/index.vue",
			"CREATE TABLE shared.sys_rule_output_route",
			"ALTER TABLE shared.sys_rule_output_route",
			"CREATE TABLE shared.sys_rule_event_schema",
			"CREATE TABLE shared.sys_rule_data_source",
			"CREATE TABLE shared.sys_rule_ingest_task",
			"CREATE TABLE shared.sys_rule_output_sink",
			"CREATE TABLE shared.sys_rule_ingest_log",
			"ALTER TABLE shared.sys_rule_data_source",
			"ALTER TABLE shared.sys_rule_ingest_task",
			"ALTER TABLE shared.sys_rule_output_sink",
			"'rule_data_source_poll'",
			"'/monitor/overview'",
			"'/monitor/cron-log'",
			"'/monitor/migration'",
			"'/monitor/storage'",
			"(14003, 'default', 3, 900, NOW())",
			"#/views/ops/",
			"#/views/monitor/overview/index.vue",
			"#/views/monitor/cron-log/index.vue",
			"#/views/monitor/migration/index.vue",
			"#/views/monitor/storage/index.vue",
		}
		for _, needle := range forbidden {
			t.Assert(strings.Contains(publicSQL, needle), false)
			t.Assert(strings.Contains(sharedSQL, needle), false)
		}
	})
}

func readInitSQL(t *gtest.T, path string) string {
	raw, err := os.ReadFile(path)
	t.AssertNil(err)
	return string(raw)
}

func TestOnlyCurrentInitSQLIsKeptForDevelopment(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var sqlFiles []string
		err := filepath.WalkDir("../..", func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || filepath.Ext(path) != ".sql" {
				return nil
			}
			sqlFiles = append(sqlFiles, filepath.ToSlash(path))
			return nil
		})
		t.AssertNil(err)
		t.Assert(sqlFiles, []string{
			"../../manifest/sql/public.sql",
			"../../manifest/sql/shared.sql",
		})

		initMatches, err := filepath.Glob("../../manifest/sql/*.sql")
		t.AssertNil(err)
		t.Assert(initMatches, []string{
			"../../manifest/sql/public.sql",
			"../../manifest/sql/shared.sql",
		})

		migrationMatches, err := filepath.Glob("../../manifest/migrations/*.sql")
		t.AssertNil(err)
		t.Assert(len(migrationMatches), 0)

		tenantMigrationMatches, err := filepath.Glob("../../manifest/tenant_migrations/*.sql")
		t.AssertNil(err)
		t.Assert(len(tenantMigrationMatches), 0)
	})
}
