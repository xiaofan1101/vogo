package configcenter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	coreservice "vogo/internal/service"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

func TestConfigClientEnforcesFreshRoleAndCredentialScopesPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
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
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId})
	rollback := errors.New("rollback API client fixtures")
	err = coreservice.Tenant().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		role, app, environment, cluster, namespace, release, key := utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID()
		code := fmt.Sprintf("permission-%d", app)
		for _, fixture := range []struct {
			table string
			data  any
		}{
			{dao.AdminRole.Table(), do.AdminRole{Id: role, TenantId: consts.DefaultTenantId, Name: "API regression", Code: code, Status: 1, ApiPermissions: gjson.New([]string{coreservice.OpenAPIConfigRead})}},
			{dao.ConfigApp.Table(), do.ConfigApp{Id: app, TenantId: consts.DefaultTenantId, AppId: code, Name: "API regression", Status: 1}},
			{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: environment, TenantId: consts.DefaultTenantId, AppId: app, Code: "TEST", Name: "test", Status: 1}},
			{dao.ConfigCluster.Table(), do.ConfigCluster{Id: cluster, TenantId: consts.DefaultTenantId, EnvironmentId: environment, Code: "default", Name: "test", Status: 1}},
			{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: namespace, TenantId: consts.DefaultTenantId, AppId: app, ClusterId: cluster, Name: "application", Format: "properties", CurrentReleaseId: release, Status: 1}},
			{dao.ConfigRelease.Table(), do.ConfigRelease{Id: release, TenantId: consts.DefaultTenantId, NamespaceId: namespace, ReleaseKey: code, Version: 1, Title: "test", Checksum: "test", Status: "published", Snapshot: gjson.New(configCenterSnapshot{"key": {Value: "value", ValueType: "string"}})}},
			{dao.ConfigAccessKey.Table(), do.ConfigAccessKey{Id: key, TenantId: consts.DefaultTenantId, AppId: app, EnvironmentId: environment, KeyId: code, Name: "test", SecretHash: "unusable-test-hash", ApiRoleId: role, Status: 1, NamespaceScopes: gjson.New([]string{"application"})}},
		} {
			if _, err := tx.Model(fixture.table).Ctx(ctx).Data(fixture.data).Insert(); err != nil {
				return err
			}
		}
		identity := model.ConfigCenterClientIdentity{TenantId: consts.DefaultTenantId, AppId: app, AppCode: code, EnvironmentId: environment, KeyId: code, Scopes: []string{"*"}}
		input := model.ConfigCenterClientConfigInput{AppCode: code, Namespace: "application"}
		result, err := ConfigCenter().ClientConfig(ctx, identity, input)
		if err != nil {
			return err
		}
		if result.Configurations["key"] != "value" {
			return errors.New("authorized read failed")
		}
		input.PermissionCode = coreservice.OpenAPIConfigRaw
		if _, err := ConfigCenter().ClientConfig(ctx, identity, input); err == nil {
			return errors.New("read permission granted raw API")
		}
		if _, _, err := ConfigCenter().ClientNotifications(ctx, identity, code, "default", "", []model.ConfigCenterClientNotification{{NamespaceName: "application", NotificationId: -1}}); err == nil {
			return errors.New("read permission granted subscriptions")
		}
		input.PermissionCode = ""
		if _, err := dao.ConfigAccessKey.Ctx(ctx).TX(tx).Where("id", key).Data(do.ConfigAccessKey{NamespaceScopes: gjson.New([]string{"another"})}).Update(); err != nil {
			return err
		}
		if _, err := ConfigCenter().ClientConfig(ctx, identity, input); err == nil {
			return errors.New("cached namespace scope bypassed current credential")
		}
		if _, err := dao.ConfigAccessKey.Ctx(ctx).TX(tx).Where("id", key).Data(do.ConfigAccessKey{NamespaceScopes: gjson.New([]string{"application"})}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id", role).Data(do.AdminRole{ApiPermissions: gjson.New([]string{})}).Update(); err != nil {
			return err
		}
		if _, err := ConfigCenter().ClientConfig(ctx, identity, input); err == nil {
			return errors.New("cached identity survived role revocation")
		}
		if _, err := dao.ConfigAccessKey.Ctx(ctx).TX(tx).Where("id", key).Data(do.ConfigAccessKey{ApiRoleId: 0}).Update(); err != nil {
			return err
		}
		if _, err := ConfigCenter().ClientConfig(ctx, identity, input); err != nil {
			return fmt.Errorf("legacy fixture compatibility: %w", err)
		}
		if _, err := dao.ConfigAccessKey.Ctx(ctx).TX(tx).Where("id", key).Data(do.ConfigAccessKey{Status: 0}).Update(); err != nil {
			return err
		}
		if _, err := ConfigCenter().ClientConfig(ctx, identity, input); err == nil {
			return errors.New("revoked legacy credential still works")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
