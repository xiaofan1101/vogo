package agentmanager

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/security/agentsecret"
	"vogo/internal/testutil/pgtest"
)

// 修复前密钥迁移和启动预检跳过已软删除的配置和已删除的租户：移除旧密钥后再从回收站恢复，这些密钥就解不开了。
func TestEncryptionMigrationCoversSoftDeletedConfigurationsOfDeletedTenantsPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	tenantID := fmt.Sprintf("agentdel_%d", base)
	environmentID, configurationID := base+1, base+2
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_configuration WHERE tenant_id=$1", tenantID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_runtime_environment WHERE tenant_id=$1", tenantID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM public.tenant WHERE id=$1", tenantID)
	}
	cleanup()
	t.Cleanup(cleanup)
	oldRing := agentsecret.Keyring{PrimaryID: "v1", Primary: []byte("12345678901234567890123456789012"), Previous: map[string][]byte{}}
	newRing := agentsecret.Keyring{PrimaryID: "v2", Primary: []byte("abcdefghijklmnopqrstuvwxyz123456"), Previous: map[string][]byte{"v1": oldRing.Primary}}
	stored, err := prepareSecretSettingsWithKeyring(oldRing, tenantID, configurationID, []agentmodel.SecretSettingSaveInput{
		{Key: "LOCAL_TOKEN", Provider: "plaintext", Value: "local-secret"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := json.Marshal(storeSecretSettings(map[string]any{}, stored))
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO public.tenant (id,name,schema_mode,schema_name,status,deleted_at) VALUES($1,$1,'shared','shared',1,NOW())", []any{tenantID}},
		{"INSERT INTO shared.agent_runtime_environment (id,tenant_id,code,name,status) VALUES($1,$2,$3,'deleted','enabled')", []any{environmentID, tenantID, fmt.Sprintf("del-%d", base)}},
		{`INSERT INTO shared.agent_configuration (id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,settings,status,deleted_at)
			VALUES($1,$2,$3,'task','round_robin','serial',1,$4::jsonb,'disabled',NOW())`, []any{configurationID, tenantID, environmentID, string(settings)}},
	} {
		if _, err = g.DB().Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	var visited bool
	if err = New().forEachAgentManagerEncryptionTenant(ctx, func(id string) error {
		visited = visited || id == tenantID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !visited {
		t.Fatal("a deleted tenant can be restored from the recycle bin, so its secrets must be migrated too")
	}
	stats, err := New().inspectTenantEncryptionKeyring(ctx, newRing, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if stats.RemainingOld == 0 {
		t.Fatal("the preflight must see the old-key secret of a soft-deleted configuration")
	}
}
