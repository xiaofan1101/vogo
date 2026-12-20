package configcenter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// Token 读配置返回加密配置的明文；公开接口凭地址里的公开标识就能调用，不返回加密配置。
func TestManagedAPIConfigTokenAndPublicReadRecheckPublicationPostgres(t *testing.T) {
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
	actor := snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: actor})
	rollback := errors.New("rollback managed config fixtures")
	err = tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		role, app, environment, cluster, namespace, release := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		code := fmt.Sprintf("managed-%d", app)
		super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Fields("id").Value()
		if err != nil {
			return err
		}
		secret, err := encryptConfigCenterValue(ctx, consts.DefaultTenantId, "db.password", "s3cret-value")
		if err != nil {
			return err
		}
		for _, fixture := range []struct {
			table string
			data  any
		}{
			{dao.AdminUser.Table(), do.AdminUser{Id: actor, TenantId: consts.DefaultTenantId, Username: code, Password: "unusable", Status: 1}},
			{dao.AdminUserRole.Table(), do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: actor, RoleId: super.Int64()}},
			{dao.AdminRole.Table(), do.AdminRole{Id: role, TenantId: consts.DefaultTenantId, Name: "Managed config", Code: code, Status: 1, ApiPermissions: gjson.New([]string{systemopenapi.OpenAPIConfigRead})}},
			{dao.ConfigApp.Table(), do.ConfigApp{Id: app, TenantId: consts.DefaultTenantId, AppId: code, Name: code, Status: 1}},
			{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: environment, TenantId: consts.DefaultTenantId, AppId: app, Code: "TEST", Name: "test", Status: 1}},
			{dao.ConfigCluster.Table(), do.ConfigCluster{Id: cluster, TenantId: consts.DefaultTenantId, EnvironmentId: environment, Code: "default", Name: "test", Status: 1}},
			{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: namespace, TenantId: consts.DefaultTenantId, AppId: app, ClusterId: cluster, Name: "application", Format: "properties", CurrentReleaseId: release, Status: 1}},
			{dao.ConfigRelease.Table(), do.ConfigRelease{Id: release, TenantId: consts.DefaultTenantId, NamespaceId: namespace, ReleaseKey: code, Version: 1, Title: "test", Checksum: "test", Status: "published", Snapshot: gjson.New(configCenterSnapshot{"key": {Value: "value", ValueType: "string"}, "db.password": {Value: secret, ValueType: "string", Secret: true}})}},
		} {
			if _, err := tx.Model(fixture.table).Ctx(ctx).Data(fixture.data).Insert(); err != nil {
				return err
			}
		}
		existing, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: consts.DefaultTenantId, Code: systemopenapi.OpenAPIConfigRead}).Fields("id").Value()
		if err != nil {
			return err
		}
		fields := model.OpenAPIRegistrationCreateInput{Code: systemopenapi.OpenAPIConfigRead, Name: "Read test", Status: 1, AuthMode: "token"}
		registration := existing.Int64()
		if registration == 0 {
			registration, err = systemopenapi.New().CreateAPI(ctx, fields)
		} else {
			_, err = systemopenapi.New().UpdateAPI(ctx, model.OpenAPIRegistrationUpdateInput{Id: registration, OpenAPIRegistrationCreateInput: fields})
		}
		if err != nil {
			return err
		}
		scope := model.OpenAPIScope{ConfigAppId: app, ConfigEnvironmentId: environment, NamespaceScopes: []string{"application"}}
		_, token, err := systemopenapi.New().CreateToken(ctx, model.OpenAPITokenCreateInput{Name: "Read test", RoleId: role, Status: 1, OpenAPIScope: scope})
		if err != nil {
			return err
		}
		access, err := systemopenapi.AuthorizeManagedOpenAPI(ctx, systemopenapi.OpenAPIConfigRead, token, "")
		if err != nil {
			return err
		}
		identity, err := New().ManagedClient(systemopenapi.WithOpenAPIAccess(ctx, access))
		if err != nil {
			return err
		}
		input := model.ConfigCenterClientConfigInput{AppCode: code, Namespace: "application"}
		result, err := New().ClientConfig(ctx, identity, input)
		if err != nil {
			return err
		}
		if result.Configurations["key"] != "value" {
			return errors.New("managed token could not read its published scope")
		}
		if result.Configurations["db.password"] != "s3cret-value" {
			return errors.New("a managed token must receive the decrypted value of an encrypted item")
		}
		if _, err := systemopenapi.New().UpdateAPI(ctx, model.OpenAPIRegistrationUpdateInput{Id: registration, OpenAPIRegistrationCreateInput: model.OpenAPIRegistrationCreateInput{Code: systemopenapi.OpenAPIConfigRead, Name: "Public test", Status: 1, AuthMode: "public", OpenAPIScope: scope}}); err != nil {
			return err
		}
		if _, err := New().ClientConfig(ctx, identity, input); err == nil {
			return errors.New("old private identity survived publication policy change")
		}
		key, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: consts.DefaultTenantId, Id: registration}).Fields("public_key").Value()
		if err != nil {
			return err
		}
		publicAccess, err := systemopenapi.AuthorizeManagedOpenAPI(ctx, systemopenapi.OpenAPIConfigRead, "", key.String())
		if err != nil {
			return err
		}
		publicClient, err := New().ManagedClient(systemopenapi.WithOpenAPIAccess(ctx, publicAccess))
		if err != nil {
			return err
		}
		result, err = New().ClientConfig(ctx, publicClient, input)
		if err != nil || result == nil || result.Configurations["key"] != "value" {
			return fmt.Errorf("public config read failed: %w", err)
		}
		if _, exposed := result.Configurations["db.password"]; exposed {
			return errors.New("a public endpoint must not return encrypted items")
		}
		input.AppCode = "outside-public-scope"
		if _, err := New().ClientConfig(ctx, publicClient, input); err == nil {
			return errors.New("public client could choose another application")
		}
		input.AppCode = code
		if _, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: consts.DefaultTenantId, Id: registration}).Data(do.OpenApiRegistration{Status: 2}).Update(); err != nil {
			return err
		}
		if _, err := New().ClientConfig(ctx, publicClient, input); err == nil {
			return errors.New("public config read ignored registration suspension")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
