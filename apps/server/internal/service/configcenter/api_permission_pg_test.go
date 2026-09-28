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
	systemservice "vogo/internal/service/system"
	"vogo/internal/tenancy"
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
	err = tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		role, app, environment, cluster, namespace, release, key, group, registration := utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID()
		code := fmt.Sprintf("permission-%d", app)
		for _, fixture := range []struct {
			table string
			data  any
		}{
			{dao.AdminRole.Table(), do.AdminRole{Id: role, TenantId: consts.DefaultTenantId, Name: "API regression", Code: code, Status: 1, ApiPermissions: gjson.New([]string{systemservice.OpenAPIConfigRead})}},
			{dao.ConfigApp.Table(), do.ConfigApp{Id: app, TenantId: consts.DefaultTenantId, AppId: code, Name: "API regression", Status: 1}},
			{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: environment, TenantId: consts.DefaultTenantId, AppId: app, Code: "TEST", Name: "test", Status: 1}},
			{dao.ConfigCluster.Table(), do.ConfigCluster{Id: cluster, TenantId: consts.DefaultTenantId, EnvironmentId: environment, Code: "default", Name: "test", Status: 1}},
			{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: namespace, TenantId: consts.DefaultTenantId, AppId: app, ClusterId: cluster, Name: "application", Format: "properties", CurrentReleaseId: release, Status: 1}},
			{dao.ConfigRelease.Table(), do.ConfigRelease{Id: release, TenantId: consts.DefaultTenantId, NamespaceId: namespace, ReleaseKey: code, Version: 1, Title: "test", Checksum: "test", Status: "published", Snapshot: gjson.New(configCenterSnapshot{"key": {Value: "value", ValueType: "string"}})}},
			{dao.OpenApiGroup.Table(), do.OpenApiGroup{Id: group, TenantId: consts.DefaultTenantId, Code: code, Name: "API test", Status: 1}},
			{dao.OpenApiRegistration.Table(), do.OpenApiRegistration{Id: registration, TenantId: consts.DefaultTenantId, Code: systemservice.OpenAPIConfigRead, Name: "Read", GroupId: group, Status: 1, AuthMode: "token", PublicKey: code}},
			{dao.OpenApiToken.Table(), do.OpenApiToken{Id: key, TenantId: consts.DefaultTenantId, TokenKey: code, Name: "test", SecretHash: "unusable-test-hash", RoleId: role, Status: 1, ConfigAppId: app, ConfigEnvironmentId: environment, NamespaceScopes: gjson.New([]string{"application"})}},
		} {
			if _, err := tx.Model(fixture.table).Ctx(ctx).Data(fixture.data).Insert(); err != nil {
				return err
			}
		}
		identity := model.ConfigCenterClientIdentity{TenantId: consts.DefaultTenantId, AppId: app, AppCode: code, EnvironmentId: environment, KeyId: code, Scopes: []string{"*"}, ManagedAccess: &model.OpenAPIAccess{TenantId: consts.DefaultTenantId, TokenId: key, Key: code, Code: systemservice.OpenAPIConfigRead}}
		input := model.ConfigCenterClientConfigInput{AppCode: code, Namespace: "application"}
		result, err := ConfigCenter().ClientConfig(ctx, identity, input)
		if err != nil {
			return err
		}
		if result.Configurations["key"] != "value" {
			return errors.New("authorized read failed")
		}
		input.PermissionCode = systemservice.OpenAPIConfigRaw
		if _, err := ConfigCenter().ClientConfig(ctx, identity, input); err == nil {
			return errors.New("read permission granted raw API")
		}
		if _, _, err := ConfigCenter().ClientNotifications(ctx, identity, code, "default", "", []model.ConfigCenterClientNotification{{NamespaceName: "application", NotificationId: -1}}); err == nil {
			return errors.New("read permission granted subscriptions")
		}
		input.PermissionCode = ""
		if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where("id", key).Data(do.OpenApiToken{NamespaceScopes: gjson.New([]string{"another"})}).Update(); err != nil {
			return err
		}
		if _, err := ConfigCenter().ClientConfig(ctx, identity, input); err == nil {
			return errors.New("cached namespace scope bypassed current credential")
		}
		if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where("id", key).Data(do.OpenApiToken{NamespaceScopes: gjson.New([]string{"application"})}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id", role).Data(do.AdminRole{ApiPermissions: gjson.New([]string{})}).Update(); err != nil {
			return err
		}
		if _, err := ConfigCenter().ClientConfig(ctx, identity, input); err == nil {
			return errors.New("cached identity survived role revocation")
		}
		if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where("id", key).Data(do.OpenApiToken{Status: 2}).Update(); err != nil {
			return err
		}
		if _, err := ConfigCenter().ClientConfig(ctx, identity, input); err == nil {
			return errors.New("revoked unified token still works")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

func TestConfigClientRejectsUnmanagedIdentity(t *testing.T) {
	identity := model.ConfigCenterClientIdentity{TenantId: consts.DefaultTenantId, KeyId: "retired-key", AppId: 1, EnvironmentId: 2}
	if _, err := ConfigCenter().refreshClientPermissionTx(context.Background(), nil, identity, systemservice.OpenAPIConfigRead); err == nil {
		t.Fatal("unmanaged identity bypassed API registration")
	}
}
