package service

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/lib/pq"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestBuildAppConfigInsertSQLDoesNotOverwriteExistingKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		query := buildAppConfigInsertSQL()

		t.Assert(strings.Contains(query, "app_config"), true)
		t.Assert(strings.Contains(query, "config_center"), false)
		t.Assert(strings.Contains(query, "ON CONFLICT"), false)
		t.Assert(strings.Contains(query, "DO UPDATE"), false)
		t.Assert(strings.Contains(query, "tenant_id"), false)
		t.Assert(strings.Contains(query, "app_code"), false)
		t.Assert(strings.Contains(query, "namespace"), false)
		t.Assert(strings.Contains(query, "name"), false)
		t.Assert(strings.Contains(query, "sys_config"), false)
	})
}

func TestAppConfigDuplicateKeyErrorRecognizesPostgresUniqueViolation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		err := &pq.Error{
			Code:       "23505",
			Constraint: "uk_app_config_key",
		}

		t.Assert(isAppConfigDuplicateKeyError(err), true)
		t.Assert(isAppConfigDuplicateKeyError(errors.New("other error")), false)
	})
}

func TestAppConfigGetByKeyRequiresOnlyConfigKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var _ func(context.Context, string) (string, error) = AppConfig().GetByKey
	})
}

func TestInitialSqlSeparatesSystemConfigAndAppConfigMenu(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("../../manifest/sql/shared.sql")
		t.AssertNil(err)

		sql := string(content)
		t.Assert(strings.Contains(sql, "CREATE TABLE shared.sys_config"), true)
		t.Assert(strings.Contains(sql, "CREATE TABLE shared.app_config"), true)
		t.Assert(strings.Contains(sql, "CREATE TABLE shared.app_config (\n    id bigint NOT NULL,\n    config_key"), true)
		t.Assert(strings.Contains(sql, "CREATE TABLE shared.config_center"), false)
		t.Assert(strings.Contains(sql, "ALTER TABLE shared.app_config ENABLE ROW LEVEL SECURITY"), false)
		t.Assert(strings.Contains(sql, "tenant_isolation_app_config"), false)
		t.Assert(strings.Contains(sql, "tenant_isolation_config_center"), false)
		t.Assert(strings.Contains(sql, "idx_app_config_tenant_id"), false)
		t.Assert(strings.Contains(sql, "idx_app_config_app"), false)
		t.Assert(strings.Contains(sql, "idx_app_config_namespace"), false)
		t.Assert(strings.Contains(sql, "uk_app_config_key ON shared.app_config USING btree (config_key)"), true)
		t.Assert(strings.Contains(sql, "seed: shared.sys_config"), true)
		t.Assert(strings.Contains(sql, "'security.login.maxFailedAttempts'"), true)
		t.Assert(strings.Contains(sql, "'agent.access.clockSkewSeconds'"), false)
		t.Assert(strings.Contains(sql, "'ConfigCenter', '配置中心', '/config-center'"), false)
		t.Assert(strings.Contains(sql, "'AppConfigManagement', '应用配置', '/system/app-config'"), true)
		t.Assert(strings.Contains(sql, "'system:app-config:list'"), true)
		t.Assert(strings.Contains(sql, "'config-center:config:list'"), false)
		t.Assert(strings.Contains(sql, "'DataIntegrationConfig', '数据集成配置', '/data-integration/config'"), true)
		t.Assert(strings.Contains(sql, "'StrategyConfig', '策略配置', '/strategy/config'"), true)
		t.Assert(strings.Contains(sql, "'AgentManagement', 'Agent 管理', '/agent'"), true)
		t.Assert(strings.Contains(sql, "'AgentWorkbench', '工作台', '/agent/workbench'"), true)
		t.Assert(strings.Contains(sql, "'agent:list'"), true)
		t.Assert(strings.Contains(sql, "'execution:agent:list'"), false)
		t.Assert(strings.Contains(sql, "'DataIntegrationAgent', '执行节点', '/data-integration/agent'"), false)
	})
}
