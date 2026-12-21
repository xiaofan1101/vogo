package openapi

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

// revokeFixtureBusinessCode 去掉夹具操作人的一个后台业务权限，模拟只有开放 API 管理权限、没有对应业务权限的人。
func revokeFixtureBusinessCode(ctx context.Context, tx gdb.TX, f *managedAPIFixture, code string) error {
	menuIds, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: f.tenant, AuthCode: code}).Fields("id").Array()
	if err != nil || len(menuIds) == 0 {
		return fmt.Errorf("fixture menu %s missing: %v", code, err)
	}
	_, err = dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: f.tenant, RoleId: f.role}).WhereIn("menu_id", menuIds).Delete()
	return err
}

func isGrantCeilingError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "自己没有的")
}

// 给应用授权、启用应用、签发和轮换 Token 等同于交出业务能力：没有对应业务权限的人不能做，也不能把它发布成公开接口；
// 停用应用、只改名称和删除 Token 永远可以。Token 读配置能拿到加密配置的明文，要求“下发加密配置”权限；
// 公开接口不返回加密配置，只要求查看发布的权限。
func TestOpenAPIGrantsCannotExceedTheOperatorsBusinessPermissionsPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.createClient(ctx); err != nil {
			return fmt.Errorf("an operator with the business permission must create the app and token: %w", err)
		}
		if err := revokeFixtureBusinessCode(ctx, tx, f, "config-center:secret:read"); err != nil {
			return err
		}
		if _, err := New().CreateApp(ctx, model.OpenAPIAppCreateInput{Name: "New", Status: AppStatusDisabled, OpenAPIAppGrant: f.grant()}); !isGrantCeilingError(err) {
			return fmt.Errorf("granting an API beyond the operator must be rejected even for a disabled app, got %v", err)
		}
		if err := New().DeleteAppTokens(ctx, []int64{f.token}); err != nil {
			return fmt.Errorf("revoking a token must always be allowed, got %v", err)
		}
		if _, _, err := New().CreateAppToken(ctx, model.OpenAPITokenCreateInput{AppId: f.client, Name: "New"}); !isGrantCeilingError(err) {
			return fmt.Errorf("issuing a token beyond the operator must be rejected, got %v", err)
		}
		if err := New().UpdateApp(ctx, model.OpenAPIAppUpdateInput{Id: f.client, Name: "Renamed", OpenAPIAppGrant: f.grant()}); err != nil {
			return fmt.Errorf("renaming without changing the grant must stay allowed, got %v", err)
		}
		if err := New().SetAppsStatus(ctx, []int64{f.client}, AppStatusDisabled); err != nil {
			return fmt.Errorf("disabling an app must always be allowed, got %v", err)
		}
		if err := New().SetAppsStatus(ctx, []int64{f.client}, AppStatusActive); !isGrantCeilingError(err) {
			return fmt.Errorf("re-enabling an app beyond the operator must be rejected, got %v", err)
		}
		publish := model.OpenAPIRegistrationUpdateInput{Id: f.registration, OpenAPIRegistrationCreateInput: model.OpenAPIRegistrationCreateInput{Code: OpenAPIConfigRead, Name: "Read", AuthMode: "public", Status: 1, OpenAPIScope: f.scope}}
		if _, err := New().UpdateAPI(ctx, publish); err != nil {
			return fmt.Errorf("a public endpoint never returns encrypted items, publishing it only needs the release view permission, got %v", err)
		}
		if err := revokeFixtureBusinessCode(ctx, tx, f, "config-center:release:list"); err != nil {
			return err
		}
		if _, err := New().UpdateAPI(ctx, publish); !isGrantCeilingError(err) {
			return fmt.Errorf("publishing an open API the operator cannot use must be rejected, got %v", err)
		}
		return nil
	})
}

// 管理员轮换 Token 时同样会拿到明文，按应用的授权检查业务权限。
func TestOpenAPITokenRotationRequiresTheBusinessPermissionPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.createClient(ctx); err != nil {
			return err
		}
		if err := revokeFixtureBusinessCode(ctx, tx, f, "config-center:secret:read"); err != nil {
			return err
		}
		if _, err := New().RotateAppToken(ctx, model.OpenAPITokenRotateInput{Id: f.token, Grace: "none"}); !isGrantCeilingError(err) {
			return fmt.Errorf("rotating a token beyond the operator must be rejected, got %v", err)
		}
		return nil
	})
}

// 过期时间可以不设（永不过期）；设置时必须晚于当前时间。
func TestOpenAPITokenExpiryMustBeInTheFuturePostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.createClient(ctx); err != nil {
			return err
		}
		if err := New().DeleteAppTokens(ctx, []int64{f.token}); err != nil {
			return err
		}
		past := time.Now().Add(-time.Hour).Format(time.RFC3339)
		if _, _, err := New().CreateAppToken(ctx, model.OpenAPITokenCreateInput{AppId: f.client, Name: "Past", ExpiresAt: past}); err == nil || !strings.Contains(err.Error(), "晚于当前时间") {
			return fmt.Errorf("a token must not be issued already expired, got %v", err)
		}
		future := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
		if _, _, err := New().CreateAppToken(ctx, model.OpenAPITokenCreateInput{AppId: f.client, Name: "Future", ExpiresAt: future}); err != nil {
			return err
		}
		if _, _, err := New().CreateAppToken(ctx, model.OpenAPITokenCreateInput{AppId: f.client, Name: "Forever"}); err != nil {
			return fmt.Errorf("a token without expiry must be allowed, got %v", err)
		}
		tokens, err := New().AppTokens(ctx, f.client)
		if err != nil {
			return err
		}
		states := map[string]bool{}
		for _, token := range tokens {
			states[token.State] = true
		}
		if !states["expiring"] || !states["active"] {
			return fmt.Errorf("a token expiring tomorrow must be marked expiring, got %+v", tokens)
		}
		return nil
	})
}
