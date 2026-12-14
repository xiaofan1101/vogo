package configcenter

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestConfigCenterEmptyResultsPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := restore(); err != nil {
			t.Error(err)
		}
	})
	tenantID := "config_scan_" + strconv.FormatInt(snowflake.GenID(), 10)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant (id, name) VALUES ($1, $2)`, tenantID, "empty result regression"); err != nil {
		t.Fatal(err)
	}
	pgtest.UseTenantPartitions(t, tenantID)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant WHERE id=$1", tenantID); err != nil {
			t.Error(err)
		}
	})
	rollback := errors.New("rollback empty-result config fixtures")
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		appID, environmentID, clusterID, namespaceID, releaseID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for _, fixture := range []struct {
			table string
			data  any
		}{
			{dao.ConfigApp.Table(), do.ConfigApp{Id: appID, TenantId: tenantID, AppId: "scan-test", Name: "scan test", Status: 1}},
			{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: environmentID, TenantId: tenantID, AppId: appID, Code: "DEV", Name: "test", Status: 1}},
			{dao.ConfigCluster.Table(), do.ConfigCluster{Id: clusterID, TenantId: tenantID, EnvironmentId: environmentID, Code: "default", Name: "test", Status: 1}},
			{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: namespaceID, TenantId: tenantID, AppId: appID, ClusterId: clusterID, Name: "application", Format: "properties", IsPublic: true, CurrentReleaseId: releaseID, Status: 1}},
			{dao.ConfigRelease.Table(), do.ConfigRelease{Id: releaseID, TenantId: tenantID, NamespaceId: namespaceID, ReleaseKey: "scan-release", Version: 1, Title: "test", Checksum: "test", Status: "published",
				Snapshot: gjson.New(configCenterSnapshot{"key": {Value: "value", ValueType: "string"}})}},
			{dao.ConfigNamespaceLink.Table(), do.ConfigNamespaceLink{Id: snowflake.GenID(), TenantId: tenantID, TargetClusterId: clusterID, SourceNamespaceId: namespaceID, NamespaceName: "linked", Status: 1}},
		} {
			if _, err := tx.Model(fixture.table).Ctx(ctx).Data(fixture.data).Insert(); err != nil {
				return err
			}
		}
		identity := model.ConfigCenterClientIdentity{TenantId: tenantID, AppId: appID, AppCode: "scan-test", EnvironmentId: environmentID}
		t.Run("default data center fallback", func(t *testing.T) {
			cluster, err := loadClientCluster(ctx, tx, identity, "default", "unconfigured")
			if err != nil || cluster.Id != clusterID || cluster.DataCenter != "" {
				t.Errorf("fallback: cluster=%+v err=%v", cluster, err)
			}
		})
		for _, name := range []string{"application", "linked"} {
			t.Run("read "+name+" without the other source", func(t *testing.T) {
				result, err := ConfigCenter().clientConfigInTenant(ctx, tx, identity, model.ConfigCenterClientConfigInput{AppCode: identity.AppCode, Namespace: name})
				if err != nil || result == nil || result.Configurations["key"] != "value" {
					t.Errorf("config read: result=%+v err=%v", result, err)
				}
			})
		}
		t.Run("missing namespace", func(t *testing.T) {
			_, err := ConfigCenter().clientConfigInTenant(ctx, tx, identity, model.ConfigCenterClientConfigInput{AppCode: identity.AppCode, Namespace: "missing"})
			if err == nil || isConfigCenterNoRows(err) || !strings.Contains(err.Error(), "命名空间不存在") {
				t.Errorf("missing namespace: %v", err)
			}
		})
		t.Run("first import and repeat import", func(t *testing.T) {
			items := []model.ConfigCenterImportItem{{Key: "new.key", Value: "value", ValueType: "string"}}
			for _, want := range []int{1, 0} {
				changed, err := ConfigCenter().ItemImport(ctx, namespaceID, "ignore", items)
				if err != nil || changed != want {
					t.Errorf("import: changed=%d want=%d err=%v", changed, want, err)
					break
				}
			}
		})
		t.Run("no matching gray release", func(t *testing.T) {
			release, err := effectiveNamespaceRelease(ctx, tx, tenantID, entity.ConfigNamespace{CurrentReleaseId: releaseID, CurrentGrayReleaseId: snowflake.GenID()}, "", nil)
			if err != nil || release.Id != releaseID || release.ReleaseKey != "scan-release" {
				t.Fatalf("gray fallback: release=%+v err=%v", release, err)
			}
			snapshot, err := loadClientReleaseSnapshot(ctx, tx, tenantID, release)
			if err != nil || snapshot["key"].Value != "value" {
				t.Errorf("gray fallback snapshot=%v err=%v", snapshot, err)
			}
		})
		t.Run("missing release scope", func(t *testing.T) {
			_, err := loadConfigCenterReleaseScopeTx(ctx, tx, tenantID, snowflake.GenID(), true)
			if err == nil || isConfigCenterNoRows(err) || !strings.Contains(err.Error(), "命名空间不存在") {
				t.Errorf("missing scope: %v", err)
			}
		})
		t.Run("cross tenant is absent", func(t *testing.T) {
			_, err := loadReleaseTx(ctx, tx, "other_scan_tenant", releaseID, false)
			if err == nil || isConfigCenterNoRows(err) || !strings.Contains(err.Error(), "发布记录不存在") {
				t.Errorf("cross tenant release: %v", err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("config fixtures: %v", err)
	}
}
