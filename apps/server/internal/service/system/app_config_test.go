package system

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lib/pq"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestAppConfigServiceUsesOrmAndDoesNotOverwriteExistingKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("app_config.go")
		t.AssertNil(err)

		source := string(content)
		t.Assert(strings.Contains(source, "dao.AppConfig.Ctx(ctx)"), true)
		t.Assert(strings.Contains(source, "do.AppConfig{"), true)
		t.Assert(strings.Contains(source, "ON CONFLICT"), false)
		t.Assert(strings.Contains(source, "DO UPDATE"), false)
		t.Assert(strings.Contains(source, "tenant_id"), false)
		t.Assert(strings.Contains(source, "app_code"), false)
		t.Assert(strings.Contains(source, "namespace"), false)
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

func TestInternalAppConfigKeysAreNeverExposedByGenericAPI(t *testing.T) {
	if !isInternalAppConfigKey("__vogo.internal.agent_manager.gateway_tls") {
		t.Fatal("Agent gateway TLS storage key was not classified as internal")
	}
	if isInternalAppConfigKey("portal.title") {
		t.Fatal("ordinary application configuration was classified as internal")
	}
	source, err := os.ReadFile("app_config.go")
	if err != nil {
		t.Fatal(err)
	}
	contract := string(source)
	for _, required := range []string{
		"LEFT(LOWER(config_key), ?) <> ?",
		"if isInternalAppConfigKey(configKey)",
		"if isInternalAppConfigKey(existingKey.String())",
		"LEFT(LOWER(config_key), ?) = ?",
	} {
		if !strings.Contains(contract, required) {
			t.Fatalf("generic AppConfig service is missing reserved-key protection %q", required)
		}
	}
	for _, ordinary := range []string{"_xvogo.internal.gateway", "__vogoXinternal.gateway", "portal.title"} {
		if isInternalAppConfigKey(ordinary) {
			t.Fatalf("ordinary near-prefix key %q was hidden", ordinary)
		}
	}
}

func TestInitialSqlSeparatesSystemConfigAndAppConfigMenu(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile(serverRootPath(t, "manifest", "sql", "shared.sql"))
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
		t.Assert(strings.Contains(sql, "CREATE TABLE shared.config_app"), true)
		t.Assert(strings.Contains(sql, "CREATE TABLE shared.config_namespace"), true)
		t.Assert(strings.Contains(sql, "ALTER TABLE shared.config_app ENABLE ROW LEVEL SECURITY"), true)
		t.Assert(strings.Contains(sql, "tenant_isolation_config_app"), true)
		t.Assert(strings.Contains(sql, "'ConfigCenter', '配置中心', '/config-center'"), true)
		t.Assert(strings.Contains(sql, "'AppConfigManagement', '应用配置', '/system/app-config'"), true)
		t.Assert(strings.Contains(sql, "'system:app-config:list'"), true)
		t.Assert(strings.Contains(sql, "'config-center:app:list'"), true)
	})
}

func serverRootPath(t *gtest.T, elem ...string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	t.Assert(ok, true)
	parts := append([]string{filepath.Dir(file), "..", "..", ".."}, elem...)
	return filepath.Clean(filepath.Join(parts...))
}
