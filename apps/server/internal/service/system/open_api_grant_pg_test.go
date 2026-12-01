package system

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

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

// 签发开放 API 访问能力等同于授权：没有对应业务权限的人不能签发、轮换、启用这种 Token，
// 不能给角色加这个开放 API 权限，也不能把它发布成公开接口；停用和删除永远可以。
// Token 读配置能拿到加密配置的明文，要求“下发加密配置”权限；公开接口不返回加密配置，只要求查看发布的权限。
func TestOpenAPIGrantsCannotExceedTheOperatorsBusinessPermissionsPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		if _, err := OpenAPIManagement().SaveAPI(ctx, model.OpenAPIRegistrationInput{GroupId: f.group, Code: OpenAPIConfigRaw, Name: "Raw", AuthMode: "token", Status: 1}); err != nil {
			return err
		}
		if err := f.issue(ctx); err != nil {
			return fmt.Errorf("an operator with the business permission must issue the token: %w", err)
		}
		if err := revokeFixtureBusinessCode(ctx, tx, f, "config-center:secret:read"); err != nil {
			return err
		}

		if _, _, err := OpenAPIManagement().SaveToken(ctx, model.OpenAPITokenInput{Name: "New", RoleId: f.role, Status: 1, OpenAPIScope: f.scope}); !isGrantCeilingError(err) {
			return fmt.Errorf("issuing a token beyond the operator must be rejected, got %v", err)
		}
		if _, err := OpenAPIManagement().RotateToken(ctx, f.token); !isGrantCeilingError(err) {
			return fmt.Errorf("rotating a token beyond the operator must be rejected, got %v", err)
		}
		edit := model.OpenAPITokenInput{Id: f.token, Name: "Renamed", RoleId: f.role, Status: 1, OpenAPIScope: f.scope}
		if _, _, err := OpenAPIManagement().SaveToken(ctx, edit); !isGrantCeilingError(err) {
			return fmt.Errorf("keeping a token beyond the operator enabled must be rejected, got %v", err)
		}
		edit.Status = 2
		if _, _, err := OpenAPIManagement().SaveToken(ctx, edit); err != nil {
			return fmt.Errorf("disabling a token must always be allowed, got %v", err)
		}
		edit.Status = 1
		if _, _, err := OpenAPIManagement().SaveToken(ctx, edit); !isGrantCeilingError(err) {
			return fmt.Errorf("re-enabling a token beyond the operator must be rejected, got %v", err)
		}

		snapshot, err := loadRolePermissionSnapshotTx(ctx, tx, f.tenant, f.role, false)
		if err != nil {
			return err
		}
		if err := validateNewManagedAPIGrants(ctx, tx, snapshot, []string{OpenAPIConfigRead, OpenAPIConfigRaw}); !isGrantCeilingError(err) {
			return fmt.Errorf("adding an open API the operator cannot use must be rejected, got %v", err)
		}
		if err := validateNewManagedAPIGrants(ctx, tx, snapshot, []string{OpenAPIConfigRead}); err != nil {
			return fmt.Errorf("keeping an existing open API grant must be allowed, got %v", err)
		}

		publish := model.OpenAPIRegistrationInput{Id: f.registration, GroupId: f.group, Code: OpenAPIConfigRead, Name: "Read", AuthMode: "public", Status: 1, OpenAPIScope: f.scope}
		if _, err := OpenAPIManagement().SaveAPI(ctx, publish); err != nil {
			return fmt.Errorf("a public endpoint never returns encrypted items, publishing it only needs the release view permission, got %v", err)
		}
		if err := revokeFixtureBusinessCode(ctx, tx, f, "config-center:release:list"); err != nil {
			return err
		}
		if _, err := OpenAPIManagement().SaveAPI(ctx, publish); !isGrantCeilingError(err) {
			return fmt.Errorf("publishing an open API the operator cannot use must be rejected, got %v", err)
		}
		if err := OpenAPIManagement().DeleteToken(ctx, f.token); err != nil {
			return fmt.Errorf("deleting a token must always be allowed, got %v", err)
		}
		return nil
	})
}

// 重新启用分组会让组内已启用的公开接口恢复对外，与单独发布公开接口一样要求操作人有对应的后台业务权限。
func TestReenablingAPIGroupCannotExceedTheOperatorsBusinessPermissionsPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		if _, err := OpenAPIManagement().SaveAPI(ctx, model.OpenAPIRegistrationInput{Id: f.registration, GroupId: f.group, Code: OpenAPIConfigRead, Name: "Public", AuthMode: "public", Status: 1, OpenAPIScope: f.scope}); err != nil {
			return err
		}
		group := model.OpenAPIGroupInput{Id: f.group, Code: "testing", Name: "Test", Status: 2}
		if _, err := OpenAPIManagement().SaveGroup(ctx, group); err != nil {
			return err
		}
		if err := revokeFixtureBusinessCode(ctx, tx, f, "config-center:release:list"); err != nil {
			return err
		}
		group.Status = 1
		if _, err := OpenAPIManagement().SaveGroup(ctx, group); !isGrantCeilingError(err) {
			return fmt.Errorf("re-enabling a group with a public API the operator cannot use must be rejected, got %v", err)
		}
		status, err := dao.OpenApiGroup.Ctx(ctx).TX(tx).Where(do.OpenApiGroup{TenantId: f.tenant, Id: f.group}).Fields("status").Value()
		if err != nil {
			return err
		}
		if status.Int() != 2 {
			return fmt.Errorf("denied group re-enable changed the group status to %d", status.Int())
		}
		group.Status = 2
		group.Name = "Renamed"
		if _, err := OpenAPIManagement().SaveGroup(ctx, group); err != nil {
			return fmt.Errorf("editing a disabled group must still be allowed, got %v", err)
		}
		return nil
	})
}

// 过期时间可以不设（永不过期）；设置时必须晚于当前时间，已过期的旧值不影响停用等修改。
func TestOpenAPITokenExpiryMustBeInTheFuturePostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		past := time.Now().Add(-time.Hour).Format(time.RFC3339)
		if _, _, err := OpenAPIManagement().SaveToken(ctx, model.OpenAPITokenInput{Name: "Past", RoleId: f.role, Status: 1, ExpiresAt: past, OpenAPIScope: f.scope}); err == nil || !strings.Contains(err.Error(), "晚于当前时间") {
			return fmt.Errorf("a token must not be issued already expired, got %v", err)
		}
		future := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
		id, _, err := OpenAPIManagement().SaveToken(ctx, model.OpenAPITokenInput{Name: "Future", RoleId: f.role, Status: 1, ExpiresAt: future, OpenAPIScope: f.scope})
		if err != nil {
			return err
		}
		if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: f.tenant, Id: id}).Data(do.OpenApiToken{ExpiresAt: gtime.NewFromTime(time.Now().Add(-time.Minute))}).Update(); err != nil {
			return err
		}
		stored, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: f.tenant, Id: id}).Fields("expires_at").Value()
		if err != nil {
			return err
		}
		disable := model.OpenAPITokenInput{Id: id, Name: "Future", RoleId: f.role, Status: 2, ExpiresAt: stored.GTime().Format("Y-m-d\\TH:i:sP"), OpenAPIScope: f.scope}
		if _, _, err := OpenAPIManagement().SaveToken(ctx, disable); err != nil {
			return fmt.Errorf("an expired token must still be editable without moving its expiry, got %v", err)
		}
		if _, _, err := OpenAPIManagement().SaveToken(ctx, model.OpenAPITokenInput{Name: "Forever", RoleId: f.role, Status: 1, OpenAPIScope: f.scope}); err != nil {
			return fmt.Errorf("a token without expiry must be allowed, got %v", err)
		}
		return nil
	})
}

// 修复前新建 Token 时状态选“停用”就不检查业务权限，明文却照样返回给操作人：等有权限的人启用后，
// 没有“下发加密配置”权限的人就拿到了能读加密配置明文的 Token。改停用 Token 的角色或范围同理。
// 把明文交给操作人（新建、轮换）或改变授权内容（角色、范围），都要检查，与保存后的状态无关。
func TestDisabledTokenIssuanceStillRequiresTheBusinessPermissionPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		if err := f.issue(ctx); err != nil {
			return err
		}
		if err := revokeFixtureBusinessCode(ctx, tx, f, "config-center:secret:read"); err != nil {
			return err
		}
		if _, plain, err := OpenAPIManagement().SaveToken(ctx, model.OpenAPITokenInput{Name: "Dormant", RoleId: f.role, Status: 2, OpenAPIScope: f.scope}); !isGrantCeilingError(err) {
			return fmt.Errorf("a disabled token's plaintext must not be issued beyond the operator, got plain=%t err=%v", plain != "", err)
		}
		rename := model.OpenAPITokenInput{Id: f.token, Name: "Renamed while disabled", RoleId: f.role, Status: 2, OpenAPIScope: f.scope}
		if _, _, err := OpenAPIManagement().SaveToken(ctx, rename); err != nil {
			return fmt.Errorf("disabling or renaming without changing the grant must stay allowed, got %v", err)
		}
		return nil
	})
}
