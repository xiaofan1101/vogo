package openapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

type managedAPIFixture struct {
	tenant                                     string
	actor, role, app, env, registration, token int64
	scope                                      model.OpenAPIScope
	plain                                      string
}

func withManagedAPIFixture(t *testing.T, run func(context.Context, gdb.TX, *managedAPIFixture) error) {
	t.Helper()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		f := &managedAPIFixture{tenant: fmt.Sprintf("api_test_%d", snowflake.GenID()), actor: snowflake.GenID(), role: snowflake.GenID(), app: snowflake.GenID(), env: snowflake.GenID()}
		if err := pgtest.CreateTenantTx(ctx, tx, f.tenant); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, f.tenant); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: f.tenant, UserID: f.actor})
		for _, fixture := range []struct {
			table string
			data  any
		}{
			{dao.AdminRole.Table(), do.AdminRole{Id: f.role, TenantId: f.tenant, Name: "API test role", Code: "api-test", Status: 1, DataScope: systemaccess.DataScopeAll, ApiPermissions: gjson.New([]string{OpenAPIConfigRead})}},
			{dao.AdminUser.Table(), do.AdminUser{Id: f.actor, TenantId: f.tenant, Username: "api-test", Password: "unusable", Status: 1}},
			{dao.AdminUserRole.Table(), do.AdminUserRole{Id: snowflake.GenID(), TenantId: f.tenant, UserId: f.actor, RoleId: f.role}},
			{dao.ConfigApp.Table(), do.ConfigApp{Id: f.app, TenantId: f.tenant, AppId: "api-test", Name: "API test", Status: 1}},
			{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: f.env, TenantId: f.tenant, AppId: f.app, Code: "TEST", Name: "test", Status: 1}},
		} {
			if _, err := tx.Model(fixture.table).Ctx(ctx).Data(fixture.data).Insert(); err != nil {
				return err
			}
		}
		// 签发开放 API 访问能力要求操作人自己有对应的后台业务权限。
		for _, code := range []string{"open-api:api:manage", "open-api:api:publish", "open-api:token:manage", "config-center:release:list", "config-center:secret:read", "job-center:job:trigger"} {
			id := snowflake.GenID()
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: id, TenantId: f.tenant, Name: code, Title: code, AuthCode: code, Type: 3, Status: 1, Pid: 0, Level: 1, TreePath: "0/"}).Insert(); err != nil {
				return err
			}
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: f.tenant, RoleId: f.role, MenuId: id}).Insert(); err != nil {
				return err
			}
		}
		f.scope = model.OpenAPIScope{ConfigAppId: f.app, ConfigEnvironmentId: f.env, NamespaceScopes: []string{"application"}}
		return run(ctx, tx, f)
	})
}
func (f *managedAPIFixture) register(ctx context.Context) error {
	var err error
	f.registration, err = OpenAPIManagement().SaveAPI(ctx, model.OpenAPIRegistrationInput{Code: OpenAPIConfigRead, Name: "Read", AuthMode: "token", Status: 1})
	return err
}
func (f *managedAPIFixture) issue(ctx context.Context) error {
	var err error
	f.token, f.plain, err = OpenAPIManagement().SaveToken(ctx, model.OpenAPITokenInput{Name: "Test", RoleId: f.role, Status: 1, OpenAPIScope: f.scope})
	return err
}
func TestManagedAPITokenRegistrationRevocationAndIsolationPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.issue(ctx); err != nil {
			return fmt.Errorf("issue token: %w", err)
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRead, f.plain, ""); gerror.Code(err).Code() != consts.CodeNoPermission {
			return fmt.Errorf("unregistered API must return permission denial: %w", err)
		}
		if err := f.register(ctx); err != nil {
			return fmt.Errorf("register API: %w", err)
		}
		access, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRead, f.plain, "")
		if err != nil {
			return err
		}
		if access.TenantId != f.tenant || access.ConfigAppId != f.app {
			return errors.New("wrong tenant/resource")
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRaw, f.plain, ""); err == nil {
			return errors.New("token escalated to another API")
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRead, "", ""); err == nil {
			return errors.New("anonymous private API accepted")
		}
		// Rotation must invalidate a previously authenticated in-memory identity too.
		rotated, err := OpenAPIManagement().RotateToken(ctx, f.token)
		if err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRead, f.plain, ""); err == nil {
			return errors.New("old token still valid")
		}
		if _, err := RefreshManagedOpenAPIAccessTx(ctx, tx, access, OpenAPIConfigRead); err == nil {
			return errors.New("cached rotated token still valid")
		}
		f.plain = rotated
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRead, f.plain, ""); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: f.tenant, Id: f.role}).Data(do.AdminRole{ApiPermissions: gjson.New([]string{})}).Update(); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRead, f.plain, ""); err == nil {
			return errors.New("role revocation ignored")
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: f.tenant, Id: f.role}).Data(do.AdminRole{ApiPermissions: gjson.New([]string{OpenAPIConfigRead})}).Update(); err != nil {
			return err
		}
		expired := gtime.NewFromTime(time.Now().Add(-time.Hour))
		if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: f.tenant, Id: f.token}).Data(do.OpenApiToken{ExpiresAt: expired}).Update(); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRead, f.plain, ""); err == nil {
			return errors.New("expired token accepted")
		}
		// Cross-tenant identifiers must fail without mutating foreign records.
		in := model.OpenAPITokenInput{Name: "Cross tenant", RoleId: 1, Status: 1, OpenAPIScope: f.scope}
		if _, _, err := OpenAPIManagement().SaveToken(ctx, in); err == nil {
			return errors.New("cross-tenant role bound")
		}
		in.RoleId = f.role
		in.ConfigAppId = 1
		if _, _, err := OpenAPIManagement().SaveToken(ctx, in); err == nil {
			return errors.New("cross-tenant app bound")
		}
		items, _, err := OpenAPIManagement().Tokens(ctx, 1, 20, "")
		if err != nil {
			return err
		}
		if len(items) != 1 {
			return errors.New("token listing crossed tenant boundary")
		}
		// 混入已不存在的 ID 时整批拒绝，Token 和它的定位记录都保留。
		if err := OpenAPIManagement().DeleteToken(ctx, []int64{f.token, snowflake.GenID()}); err == nil {
			return errors.New("batch token delete accepted a missing token")
		}
		if kept, err := ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: f.tenant, RecordId: f.token, Kind: "token"}).Count(); err != nil || kept != 1 {
			return fmt.Errorf("rejected batch removed the token locator: count=%d err=%v", kept, err)
		}
		if err := OpenAPIManagement().DeleteToken(ctx, []int64{f.token}); err != nil {
			return err
		}
		count, err := ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: f.tenant, RecordId: f.token, Kind: "token"}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("deleted token left locator")
		}
		return nil
	})
}
func TestManagedAPIPublicScopeAndSuspensionPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return fmt.Errorf("register API: %w", err)
		}
		input := model.OpenAPIRegistrationInput{Id: f.registration, Code: OpenAPIConfigRead, Name: "Public read", AuthMode: "public", Status: 1, OpenAPIScope: f.scope}
		wildcard := input
		wildcard.NamespaceScopes = []string{"*"}
		if _, err := OpenAPIManagement().SaveAPI(ctx, wildcard); err == nil {
			return errors.New("public wildcard scope accepted")
		}
		if _, err := OpenAPIManagement().SaveAPI(ctx, input); err != nil {
			return err
		}
		list, err := OpenAPIManagement().APIs(ctx)
		if err != nil {
			return err
		}
		var key string
		for _, item := range list {
			if item.Id == f.registration {
				key = item.PublicKey
			}
		}
		if !strings.HasPrefix(key, "pub_") {
			return errors.New("missing public address")
		}
		access, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRead, "", key)
		if err != nil {
			return err
		}
		if !access.Public || access.ConfigEnvironmentId != f.env || len(access.NamespaceScopes) != 1 {
			return errors.New("public scope incorrect")
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRaw, "", key); err == nil {
			return errors.New("public locator granted another API")
		}
		input.Status = 2
		if _, err := OpenAPIManagement().SaveAPI(ctx, input); err != nil {
			return err
		}
		if _, err := RefreshManagedOpenAPIAccessTx(ctx, tx, access, OpenAPIConfigRead); err == nil {
			return errors.New("public call survived registration suspension")
		}
		if err := OpenAPIManagement().DeleteAPI(ctx, []int64{f.registration}); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRead, "", key); err == nil {
			return errors.New("unregistered public address accepted")
		}
		return nil
	})
}

func TestManagedAPISuspensionStillWorksAfterBusinessScopeRevocationPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		if err := f.issue(ctx); err != nil {
			return err
		}
		publication := model.OpenAPIRegistrationInput{Id: f.registration, Code: OpenAPIConfigRead, Name: "Public", AuthMode: "public", Status: 1, OpenAPIScope: f.scope}
		if _, err := OpenAPIManagement().SaveAPI(ctx, publication); err != nil {
			return err
		}
		if _, err := dao.ConfigApp.Ctx(ctx).TX(tx).Where(do.ConfigApp{TenantId: f.tenant, Id: f.app}).Data(do.ConfigApp{Status: 2}).Update(); err != nil {
			return err
		}
		token := model.OpenAPITokenInput{Id: f.token, Name: "Suspended", RoleId: f.role, Status: 2, OpenAPIScope: f.scope}
		if _, secret, err := OpenAPIManagement().SaveToken(ctx, token); err != nil || secret != "" {
			return fmt.Errorf("cannot suspend existing token without issuing a new secret: %w", err)
		}
		token.Status = 1
		if _, _, err := OpenAPIManagement().SaveToken(ctx, token); err == nil {
			return errors.New("re-enabled token with inactive business scope")
		}
		publication.Status = 2
		if _, err := OpenAPIManagement().SaveAPI(ctx, publication); err != nil {
			return err
		}
		publication.Status = 1
		if _, err := OpenAPIManagement().SaveAPI(ctx, publication); err == nil {
			return errors.New("re-enabled public API with inactive business scope")
		}
		return nil
	})
}

func TestManagedAPIRotationRollsBackWhenLocatorIsMissingPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.issue(ctx); err != nil {
			return err
		}
		_, key, _ := managedAPICredential(ctx, f.plain, "")
		if _, err := ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{Kind: "token", TenantId: f.tenant, RecordId: f.token}).Delete(); err != nil {
			return err
		}
		// Mirror the request transaction boundary: propagate the service error
		// through a savepoint so the fixture transaction itself can inspect rollback.
		if err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationNested}, func(ctx context.Context, _ gdb.TX) error {
			_, err := OpenAPIManagement().RotateToken(ctx, f.token)
			return err
		}); err == nil {
			return errors.New("rotation accepted a missing locator")
		}
		stored, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: f.tenant, Id: f.token}).Fields("token_key").Value()
		if err != nil {
			return err
		}
		if stored.String() != key {
			return errors.New("failed locator update left a partially rotated token")
		}
		return nil
	})
}

func TestManagedAPILocatorIntegrityScanIsTenantScopedAndReadOnlyPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		if err := f.issue(ctx); err != nil {
			return err
		}
		found, err := ScanManagedAPILocatorsTx(ctx, tx, f.tenant)
		if err != nil {
			return err
		}
		if len(found) != 0 {
			return errors.New("healthy API locators reported as orphaned")
		}
		if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: f.tenant, Id: f.token}).Delete(); err != nil {
			return err
		}
		found, err = ScanManagedAPILocatorsTx(ctx, tx, f.tenant)
		if err != nil {
			return err
		}
		if len(found) != 1 || !strings.Contains(found[0], "open_api_token=1") {
			return errors.New("missing token locator corruption was not reported")
		}
		foreign, err := ScanManagedAPILocatorsTx(ctx, tx, "not-this-tenant")
		if err != nil {
			return err
		}
		if len(foreign) != 0 {
			return errors.New("locator report leaked another tenant")
		}
		count, err := ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: f.tenant, Kind: "token", RecordId: f.token}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("read-only scan removed an orphan locator")
		}
		return nil
	})
}

func TestManagedAPITenantStateRevokesTokenWithoutExpiryTimestampPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		if err := f.issue(ctx); err != nil {
			return err
		}
		// Explicit cross-schema fixture update, limited to this transaction's tenant.
		if _, err := tx.ExecContext(ctx, "UPDATE public.tenant SET status=$1 WHERE id=$2", consts.TenantStatusExpired, f.tenant); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIConfigRead, f.plain, ""); err == nil {
			return errors.New("expired tenant status accepted without an expire_at timestamp")
		}
		return nil
	})
}

// 签发配置读取令牌时，命名空间下拉框列出所选环境里各集群启用的命名空间：同名的只列一次（命名空间按名字授权），
// 停用的、别的环境的、已删除集群里的都不列；关键字按名字过滤。防的是把别的环境或已删除集群的命名空间给出去选。
func TestNamespaceOptionsListTheEnvironmentsEnabledNamespacesPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		otherEnv := snowflake.GenID()
		if _, err := dao.ConfigEnvironment.Ctx(ctx).TX(tx).Data(do.ConfigEnvironment{Id: otherEnv, TenantId: f.tenant, AppId: f.app, Code: "OTHER", Name: "other", Status: 1}).Insert(); err != nil {
			return err
		}
		primary, secondary, deleted, other := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for cluster, env := range map[int64]int64{primary: f.env, secondary: f.env, deleted: f.env, other: otherEnv} {
			if _, err := dao.ConfigCluster.Ctx(ctx).TX(tx).Data(do.ConfigCluster{Id: cluster, TenantId: f.tenant, EnvironmentId: env, Code: fmt.Sprintf("c%d", cluster), Name: "cluster", Status: 1}).Insert(); err != nil {
				return err
			}
		}
		for _, ns := range []struct {
			cluster int64
			name    string
			status  int
		}{
			{primary, "application", 1}, {secondary, "application", 1}, {primary, "shared.db", 1}, {primary, "paused", 2},
			{deleted, "from-deleted-cluster", 1}, {other, "from-other-env", 1},
		} {
			if _, err := dao.ConfigNamespace.Ctx(ctx).TX(tx).Data(do.ConfigNamespace{Id: snowflake.GenID(), TenantId: f.tenant, AppId: f.app, ClusterId: ns.cluster, Name: ns.name, Status: ns.status}).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.ConfigCluster.Ctx(ctx).TX(tx).Where(do.ConfigCluster{TenantId: f.tenant, Id: deleted}).Delete(); err != nil {
			return err
		}
		names := func(keyword string) (string, error) {
			options, err := OpenAPIManagement().Options(ctx, "namespace", keyword, f.env)
			if err != nil {
				return "", err
			}
			list := make([]string, 0, len(options))
			for _, option := range options {
				if option.Id != option.Name {
					return "", fmt.Errorf("namespace option %+v must use the name as its value", option)
				}
				list = append(list, option.Name)
			}
			return strings.Join(list, ","), nil
		}
		if got, err := names(""); err != nil || got != "application,shared.db" {
			return fmt.Errorf("namespace options = %q (err=%v), want application,shared.db", got, err)
		}
		if got, err := names("shared"); err != nil || got != "shared.db" {
			return fmt.Errorf("namespace options for keyword shared = %q (err=%v), want shared.db", got, err)
		}
		return nil
	})
}
