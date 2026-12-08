package bizfixture

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

type Fixture struct {
	Actor, User, Role, OldRole int64
	Username                   string
	// OperationLog 收集业务交给操作日志的变更：夹具模拟经过操作日志中间件的请求。
	OperationLog *operlog.Recorder
}

func With(t *testing.T, test func(context.Context, gdb.TX, Fixture) error) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	rollback := errors.New("rollback deleted-data fixture")
	err := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		f := Fixture{Actor: snowflake.GenID(), User: snowflake.GenID(), Role: snowflake.GenID(), OldRole: snowflake.GenID()}
		f.Username = fmt.Sprintf("deleted_fixture_%d", f.User)
		for _, id := range []int64{f.Role, f.OldRole} {
			if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: id, TenantId: consts.DefaultTenantId, Name: "删除回归角色", Code: fmt.Sprintf("deleted_fixture_%d", id), DataScope: 4, Status: 1, CreatedBy: f.Actor}).Insert(); err != nil {
				return err
			}
		}
		for _, id := range []int64{f.Actor, f.User} {
			name := f.Username
			if id == f.Actor {
				name += "_actor"
			}
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: consts.DefaultTenantId, Username: name, Password: "unusable-test-hash", RealName: "删除回归用户", Status: 1, CreatedBy: f.Actor}).Insert(); err != nil {
				return err
			}
			// Seed a pending local employee without depending on a service under test.
			if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: id, PrimaryDeptId: 0, PrimaryMode: "pending", CreatedBy: bizctx.UserID(ctx)}).Insert(); err != nil {
				return err
			}
		}
		super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Fields("id").One()
		if err != nil {
			return err
		}
		if super.IsEmpty() {
			return errors.New("integration database needs the default superadmin role")
		}
		for _, binding := range [][2]int64{{f.Actor, super["id"].Int64()}, {f.User, f.Role}, {f.User, f.OldRole}} {
			if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: binding[0], RoleId: binding[1]}).Insert(); err != nil {
				return err
			}
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		ctx, f.OperationLog = operlog.WithRecorder(ctx, 0)
		if err := test(ctx, tx, f); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		var pg *pq.Error
		if errors.As(err, &pg) {
			t.Logf("fixture database error: code=%s column=%s message=%s", pg.Code, pg.Column, pg.Message)
		}
		t.Fatalf("deleted-data transaction: %v", err)
	}
}

func SetActorPermissions(ctx context.Context, tx gdb.TX, f Fixture, scope int, codes []string) error {
	if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Delete(); err != nil {
		return err
	}
	roleID := snowflake.GenID()
	if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: roleID, TenantId: consts.DefaultTenantId, Name: "删除权限回归", Code: fmt.Sprintf("deleted_permission_%d", roleID), DataScope: scope, Status: 1}).Insert(); err != nil {
		return err
	}
	if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: roleID}).Insert(); err != nil {
		return err
	}
	for _, code := range codes {
		// 按钮权限标识在租户内唯一，已有的按钮直接复用。
		existing, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Type: 3, AuthCode: code}).Fields("id").Value()
		if err != nil {
			return err
		}
		id := existing.Int64()
		if id == 0 {
			id = snowflake.GenID()
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("DeletedPermission%d", id), Title: "删除权限回归", Type: 3, AuthCode: code, Status: 1}).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, RoleId: roleID, MenuId: id}).Insert(); err != nil {
			return err
		}
	}
	return nil
}
