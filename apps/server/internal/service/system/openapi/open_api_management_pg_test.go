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

// fixtureClientIP 是夹具请求的来源 IP，IP 白名单用例按它判断。
const fixtureClientIP = "198.51.100.7"

type managedAPIFixture struct {
	tenant                                        string
	actor, role, job, registration, client, token int64
	scope                                         model.OpenAPIScope
	plain                                         string
}

func withManagedAPIFixture(t *testing.T, run func(context.Context, gdb.TX, *managedAPIFixture) error) {
	t.Helper()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		f := &managedAPIFixture{tenant: fmt.Sprintf("api_test_%d", snowflake.GenID()), actor: snowflake.GenID(), role: snowflake.GenID(), job: snowflake.GenID()}
		if err := pgtest.CreateTenantTx(ctx, tx, f.tenant); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, f.tenant); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: f.tenant, UserID: f.actor, ClientIP: fixtureClientIP})
		for _, fixture := range []struct {
			table string
			data  any
		}{
			{dao.AdminRole.Table(), do.AdminRole{Id: f.role, TenantId: f.tenant, Name: "API test role", Code: "api-test", Status: 1, DataScope: systemaccess.DataScopeAll}},
			{dao.AdminUser.Table(), do.AdminUser{Id: f.actor, TenantId: f.tenant, Username: "api-test", Password: "unusable", Status: 1}},
			{dao.AdminUserRole.Table(), do.AdminUserRole{Id: snowflake.GenID(), TenantId: f.tenant, UserId: f.actor, RoleId: f.role}},
			// 允许接口触发的任务；运行环境编号只占位，开放 API 管理只核对任务本身的状态。
			{dao.JobDefinition.Table(), do.JobDefinition{Id: f.job, TenantId: f.tenant, RuntimeEnvironmentId: snowflake.GenID(), Code: "api-test", Name: "API test", HandlerType: "http", Status: "enabled", ApiTriggerEnabled: true}},
		} {
			if _, err := tx.Model(fixture.table).Ctx(ctx).Data(fixture.data).Insert(); err != nil {
				return err
			}
		}
		// 给应用授权、签发 Token 要求操作人自己有对应的后台业务权限。
		for _, code := range []string{"open-api:api:manage", "open-api:api:publish", "open-api:app:manage", "open-api:app:review", "job-center:job:trigger"} {
			id := snowflake.GenID()
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: id, TenantId: f.tenant, Name: code, Title: code, AuthCode: code, Type: 3, Status: 1, Pid: 0, Level: 1, TreePath: "0/"}).Insert(); err != nil {
				return err
			}
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: f.tenant, RoleId: f.role, MenuId: id}).Insert(); err != nil {
				return err
			}
		}
		f.scope = model.OpenAPIScope{JobId: f.job}
		return run(ctx, tx, f)
	})
}

func (f *managedAPIFixture) register(ctx context.Context) error {
	var err error
	f.registration, err = New().CreateAPI(ctx, model.OpenAPIRegistrationCreateInput{Code: OpenAPIJobTrigger, Name: "Trigger", AuthMode: "token", Status: 1, DeveloperVisible: true})
	return err
}

func (f *managedAPIFixture) grant() model.OpenAPIAppGrant {
	return model.OpenAPIAppGrant{ApiCodes: []string{OpenAPIJobTrigger}, OpenAPIScope: f.scope}
}

// createClient 注册接口、新建授权触发任务的自有应用并签发一把 Token。
func (f *managedAPIFixture) createClient(ctx context.Context) error {
	if err := f.register(ctx); err != nil {
		return fmt.Errorf("register API: %w", err)
	}
	var err error
	if f.client, err = New().CreateApp(ctx, model.OpenAPIAppCreateInput{Name: "Test app", OpenAPIAppGrant: f.grant()}); err != nil {
		return fmt.Errorf("create app: %w", err)
	}
	f.token, f.plain, err = New().CreateAppToken(ctx, model.OpenAPITokenCreateInput{AppId: f.client, Name: "Test"})
	return err
}

// expectReason 调用被拒且原因是 want；对外的错误码是无权限（限流、配额除外）。
func expectReason(err error, want DenyReason) error {
	if err == nil {
		return fmt.Errorf("want denial %s, got success", want)
	}
	if got := ReasonOf(err); got != want {
		return fmt.Errorf("want denial %s, got %s (%v)", want, got, err)
	}
	if want != ReasonRateLimited && want != ReasonQuotaExceeded && gerror.Code(err).Code() != consts.CodeNoPermission {
		return fmt.Errorf("denial %s must look like a plain permission error, got code %d", want, gerror.Code(err).Code())
	}
	return nil
}

func updateApp(ctx context.Context, tx gdb.TX, f *managedAPIFixture, data do.OpenApiApp) error {
	_, err := dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: f.tenant, Id: f.client}).Data(data).Update()
	return err
}

func TestManagedAPIAppGrantRevocationAndIsolationPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.createClient(ctx); err != nil {
			return err
		}
		access, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, "")
		if err != nil {
			return err
		}
		if access.TenantId != f.tenant || access.JobId != f.job || access.AppId != f.client || access.RateLimitPerMinute != AppRateLimitMax {
			return fmt.Errorf("wrong tenant, app or scope: %+v", access)
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, "openapi:unknown:read", f.plain, ""); expectReason(err, ReasonAPINotRegistered) != nil {
			return fmt.Errorf("undeclared API: %w", expectReason(err, ReasonAPINotRegistered))
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, "", ""); expectReason(err, ReasonCredentialInvalid) != nil {
			return fmt.Errorf("anonymous private API: %w", expectReason(err, ReasonCredentialInvalid))
		}
		// 收回应用的授权：已认证的身份在业务事务里复核也被拒。
		if err := updateApp(ctx, tx, f, do.OpenApiApp{ApiCodes: gjson.New([]string{})}); err != nil {
			return err
		}
		if _, err := RefreshManagedOpenAPIAccessTx(ctx, tx, access, OpenAPIJobTrigger); expectReason(err, ReasonAPINotGranted) != nil {
			return fmt.Errorf("grant revocation ignored: %w", expectReason(err, ReasonAPINotGranted))
		}
		if err := updateApp(ctx, tx, f, do.OpenApiApp{ApiCodes: gjson.New([]string{OpenAPIJobTrigger})}); err != nil {
			return err
		}
		if err := New().SetAppsStatus(ctx, []int64{f.client}, AppStatusDisabled); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, ""); expectReason(err, ReasonAppDisabled) != nil {
			return fmt.Errorf("disabled app: %w", expectReason(err, ReasonAppDisabled))
		}
		if err := New().SetAppsStatus(ctx, []int64{f.client}, AppStatusActive); err != nil {
			return err
		}
		// IP 白名单：不在白名单里的来源被拒，加上后放行。
		if err := updateApp(ctx, tx, f, do.OpenApiApp{IpAllowlist: gjson.New([]string{"203.0.113.0/24"})}); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, ""); expectReason(err, ReasonIPNotAllowed) != nil {
			return fmt.Errorf("IP allowlist: %w", expectReason(err, ReasonIPNotAllowed))
		}
		if err := updateApp(ctx, tx, f, do.OpenApiApp{IpAllowlist: gjson.New([]string{"203.0.113.0/24", "198.51.100.0/24"})}); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, ""); err != nil {
			return fmt.Errorf("allowed source rejected: %w", err)
		}
		expired := gtime.NewFromTime(time.Now().Add(-time.Hour))
		if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: f.tenant, Id: f.token}).Data(do.OpenApiToken{ExpiresAt: expired}).Update(); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, ""); expectReason(err, ReasonTokenExpired) != nil {
			return fmt.Errorf("expired token: %w", expectReason(err, ReasonTokenExpired))
		}
		// 跨租户的业务范围不能绑定。
		foreign := f.grant()
		foreign.JobId = 1
		if _, err := New().CreateApp(ctx, model.OpenAPIAppCreateInput{Name: "Cross tenant", OpenAPIAppGrant: foreign}); err == nil {
			return errors.New("cross-tenant job bound")
		}
		list, err := New().Apps(ctx, model.OpenAPIAppListInput{Page: 1, PageSize: 20})
		if err != nil {
			return err
		}
		if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ActiveTokens != 0 {
			return fmt.Errorf("app listing crossed tenant boundary or counted an expired token: %+v", list)
		}
		// 混入已不存在的 ID 时整批拒绝，Token 和它的定位记录都保留。
		if err := New().DeleteAppTokens(ctx, []int64{f.token, snowflake.GenID()}); err == nil {
			return errors.New("batch token delete accepted a missing token")
		}
		if kept, err := ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: f.tenant, RecordId: f.token, Kind: "token"}).Count(); err != nil || kept != 1 {
			return fmt.Errorf("rejected batch removed the token locator: count=%d err=%v", kept, err)
		}
		// 删除应用同时删掉它的 Token 和定位记录。
		if err := New().DeleteApps(ctx, []int64{f.client}); err != nil {
			return err
		}
		count, err := ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: f.tenant, RecordId: f.token, Kind: "token"}).Count()
		if err != nil || count != 0 {
			return fmt.Errorf("deleted app left the token locator: count=%d err=%v", count, err)
		}
		return nil
	})
}

// 轮换：过渡期内新旧两把都能用；过渡期选「立即」时旧 Token 当场删除；一个应用最多 2 把有效 Token。
func TestManagedAPITokenRotationGraceAndLimitPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.createClient(ctx); err != nil {
			return err
		}
		first := f.plain
		second, err := New().RotateAppToken(ctx, model.OpenAPITokenRotateInput{Id: f.token, Grace: "7d"})
		if err != nil {
			return err
		}
		for name, plain := range map[string]string{"old": first, "new": second} {
			if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, plain, ""); err != nil {
				return fmt.Errorf("%s token must work during the grace period: %w", name, err)
			}
		}
		old, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: f.tenant, Id: f.token}).Fields("expires_at").Value()
		if err != nil {
			return err
		}
		if gap := time.Until(old.Time()); gap <= 6*24*time.Hour || gap > 7*24*time.Hour+time.Minute {
			return fmt.Errorf("old token must expire about 7 days later, got %s", gap)
		}
		if _, _, err := New().CreateAppToken(ctx, model.OpenAPITokenCreateInput{AppId: f.client, Name: "Third"}); err == nil || !strings.Contains(err.Error(), "最多") {
			return fmt.Errorf("a third active token must be rejected, got %v", err)
		}
		if _, err := New().RotateAppToken(ctx, model.OpenAPITokenRotateInput{Id: f.token, Grace: "24h"}); err == nil {
			return errors.New("rotation with a grace period must not exceed two active tokens")
		}
		if _, err := New().RotateAppToken(ctx, model.OpenAPITokenRotateInput{Id: f.token, Grace: "bad"}); err == nil {
			return errors.New("unknown grace option accepted")
		}
		third, err := New().RotateAppToken(ctx, model.OpenAPITokenRotateInput{Id: f.token, Grace: "none"})
		if err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, first, ""); expectReason(err, ReasonCredentialNotFound) != nil {
			return fmt.Errorf("immediately rotated token: %w", expectReason(err, ReasonCredentialNotFound))
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, third, ""); err != nil {
			return err
		}
		tokens, err := New().AppTokens(ctx, f.client)
		if err != nil {
			return err
		}
		if len(tokens) != 2 {
			return fmt.Errorf("want 2 tokens after rotations, got %d", len(tokens))
		}
		return nil
	})
}

func TestManagedAPIPublicScopeAndSuspensionPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return fmt.Errorf("register API: %w", err)
		}
		input := model.OpenAPIRegistrationUpdateInput{Id: f.registration, OpenAPIRegistrationCreateInput: model.OpenAPIRegistrationCreateInput{Code: OpenAPIJobTrigger, Name: "Public trigger", AuthMode: "public", Status: 1, OpenAPIScope: f.scope}}
		unbound := input
		unbound.OpenAPIScope = model.OpenAPIScope{}
		if _, err := New().UpdateAPI(ctx, unbound); err == nil {
			return errors.New("public API without a bound job accepted")
		}
		if _, err := New().UpdateAPI(ctx, input); err != nil {
			return err
		}
		list, err := New().APIs(ctx)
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
		access, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, "", key)
		if err != nil {
			return err
		}
		if !access.Public || access.JobId != f.job {
			return errors.New("public scope incorrect")
		}
		input.Status = 2
		if _, err := New().UpdateAPI(ctx, input); err != nil {
			return err
		}
		if _, err := RefreshManagedOpenAPIAccessTx(ctx, tx, access, OpenAPIJobTrigger); expectReason(err, ReasonAPIDisabled) != nil {
			return fmt.Errorf("public call survived registration suspension: %w", expectReason(err, ReasonAPIDisabled))
		}
		if err := New().DeleteAPI(ctx, []int64{f.registration}); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, "", key); err == nil {
			return errors.New("unregistered public address accepted")
		}
		return nil
	})
}

// 业务范围里的任务停用后：应用照样能停用，但不能再启用；公开接口同理。
func TestManagedAPISuspensionStillWorksAfterBusinessScopeRevocationPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.createClient(ctx); err != nil {
			return err
		}
		publication := model.OpenAPIRegistrationUpdateInput{Id: f.registration, OpenAPIRegistrationCreateInput: model.OpenAPIRegistrationCreateInput{Code: OpenAPIJobTrigger, Name: "Public", AuthMode: "public", Status: 1, OpenAPIScope: f.scope}}
		if _, err := New().UpdateAPI(ctx, publication); err != nil {
			return err
		}
		if _, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: f.tenant, Id: f.job}).Data(do.JobDefinition{Status: "disabled"}).Update(); err != nil {
			return err
		}
		if err := New().SetAppsStatus(ctx, []int64{f.client}, AppStatusDisabled); err != nil {
			return fmt.Errorf("disabling an app must stay allowed after its scope is revoked: %w", err)
		}
		if err := New().UpdateApp(ctx, model.OpenAPIAppUpdateInput{Id: f.client, Name: "Renamed", OpenAPIAppGrant: f.grant()}); err != nil {
			return fmt.Errorf("renaming without changing the grant must stay allowed: %w", err)
		}
		if err := New().SetAppsStatus(ctx, []int64{f.client}, AppStatusActive); err == nil {
			return errors.New("re-enabled app with inactive business scope")
		}
		publication.Status = 2
		if _, err := New().UpdateAPI(ctx, publication); err != nil {
			return err
		}
		publication.Status = 1
		if _, err := New().UpdateAPI(ctx, publication); err == nil {
			return errors.New("re-enabled public API with inactive business scope")
		}
		return nil
	})
}

func TestManagedAPILocatorIntegrityScanIsTenantScopedAndReadOnlyPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.createClient(ctx); err != nil {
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
		if err := f.createClient(ctx); err != nil {
			return err
		}
		// Explicit cross-schema fixture update, limited to this transaction's tenant.
		if _, err := tx.ExecContext(ctx, "UPDATE public.tenant SET status=$1 WHERE id=$2", consts.TenantStatusExpired, f.tenant); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, ""); expectReason(err, ReasonTenantUnavailable) != nil {
			return fmt.Errorf("expired tenant status accepted without an expire_at timestamp: %w", expectReason(err, ReasonTenantUnavailable))
		}
		return nil
	})
}

// insertDeveloperAppTx 建一个会员、开发者资料和开发者的待审批应用，申请 codes。
func insertDeveloperAppTx(ctx context.Context, tx gdb.TX, f *managedAPIFixture, codes []string) (member, developer, app int64, err error) {
	member, developer, app = snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
	for _, fixture := range []struct {
		table string
		data  any
	}{
		{dao.TenantMember.Table(), do.TenantMember{Id: member, TenantId: f.tenant, UserId: fmt.Sprintf("d%09d", member%1e9), Username: fmt.Sprintf("dev_%d", member), Email: "dev@example.com", Status: 1, LocalLoginEnabled: false}},
		{dao.OpenApiDeveloper.Table(), do.OpenApiDeveloper{Id: developer, TenantId: f.tenant, MemberId: member, DisplayName: "Partner", Status: 1}},
		{dao.OpenApiApp.Table(), do.OpenApiApp{Id: app, TenantId: f.tenant, Name: "Partner app", OwnerType: AppOwnerDeveloper, DeveloperId: developer, Status: AppStatusPending,
			PendingApiCodes: gjson.New(codes), PendingReason: "trigger reconciliation", PendingAt: gtime.Now()}},
	} {
		if _, err = tx.Model(fixture.table).Ctx(ctx).Data(fixture.data).Insert(); err != nil {
			return
		}
	}
	return
}

// 审批开发者的申请：只能批申请过的、开发者可申请的接口；驳回必须写原因；管理员不能替开发者签发 Token；
// 开发者资料停用或会员停用后调用被拒。
func TestDeveloperAppReviewAndDeveloperStatePostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		member, developer, app, err := insertDeveloperAppTx(ctx, tx, f, []string{OpenAPIJobTrigger})
		if err != nil {
			return err
		}
		review := model.OpenAPIAppReviewInput{Id: app, Approve: true, OpenAPIAppGrant: f.grant()}
		// 申请的是别的接口时，不能批成触发任务。
		f.client = app
		if err := updateApp(ctx, tx, f, do.OpenApiApp{PendingApiCodes: gjson.New([]string{"openapi:unknown:read"})}); err != nil {
			return err
		}
		if err := New().ReviewApp(ctx, review); err == nil {
			return errors.New("approved an API the developer did not request")
		}
		if err := updateApp(ctx, tx, f, do.OpenApiApp{PendingApiCodes: gjson.New([]string{OpenAPIJobTrigger})}); err != nil {
			return err
		}
		if err := New().ReviewApp(ctx, model.OpenAPIAppReviewInput{Id: app}); err == nil {
			return errors.New("rejected without a reason")
		}
		if err := New().ReviewApp(ctx, review); err != nil {
			return err
		}
		detail, err := New().AppDetail(ctx, app)
		if err != nil {
			return err
		}
		if detail.Status != AppStatusActive || len(detail.PendingApiCodes) != 0 || detail.Developer == nil || detail.Developer.ContactEmail != "dev@example.com" {
			return fmt.Errorf("approval did not activate the app: %+v", detail)
		}
		if err := New().ReviewApp(ctx, review); err == nil {
			return errors.New("reviewed an app without a pending request")
		}
		if _, _, err := New().CreateAppToken(ctx, model.OpenAPITokenCreateInput{AppId: app, Name: "Admin issued"}); err == nil {
			return errors.New("an administrator issued a developer app's token")
		}
		// 开发者的 Token 由开发者端签发；这里直接写入一把，检查调用时对开发者状态的判断。
		_, plain, err := insertTokenTx(ctx, tx, f.tenant, tokenIssue{appID: app, name: "Developer", createdByMember: member})
		if err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, plain, ""); err != nil {
			return fmt.Errorf("approved developer app rejected: %w", err)
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: f.tenant, Id: member}).Data(do.TenantMember{Status: 2}).Update(); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, plain, ""); expectReason(err, ReasonDeveloperDisabled) != nil {
			return fmt.Errorf("disabled member: %w", expectReason(err, ReasonDeveloperDisabled))
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: f.tenant, Id: member}).Data(do.TenantMember{Status: 1}).Update(); err != nil {
			return err
		}
		if _, err := dao.OpenApiDeveloper.Ctx(ctx).TX(tx).Where(do.OpenApiDeveloper{TenantId: f.tenant, Id: developer}).Data(do.OpenApiDeveloper{Status: 2}).Update(); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, plain, ""); expectReason(err, ReasonDeveloperDisabled) != nil {
			return fmt.Errorf("disabled developer: %w", expectReason(err, ReasonDeveloperDisabled))
		}
		// 待审批的应用调用被拒，驳回后变为已驳回。
		_, _, pending, err := insertDeveloperAppTx(ctx, tx, f, []string{OpenAPIJobTrigger})
		if err != nil {
			return err
		}
		_, pendingPlain, err := insertTokenTx(ctx, tx, f.tenant, tokenIssue{appID: pending, name: "Pending"})
		if err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, pendingPlain, ""); expectReason(err, ReasonAppPending) != nil {
			return fmt.Errorf("pending app: %w", expectReason(err, ReasonAppPending))
		}
		if err := New().ReviewApp(ctx, model.OpenAPIAppReviewInput{Id: pending, ReviewRemark: "not now"}); err != nil {
			return err
		}
		if err := New().SetAppsStatus(ctx, []int64{pending}, AppStatusActive); err == nil {
			return errors.New("a rejected app was enabled without review")
		}
		return nil
	})
}
