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
	OperatorCode               string // 仅 WithMfaOperator 设置，可用一次。
	// OperationLog 收集业务交给操作日志的变更：夹具模拟经过操作日志中间件的请求。
	OperationLog *operlog.Recorder
}

// With 在默认租户的一个事务里建好夹具数据，交给 test 执行，结束后一律回滚：夹具从不提交。
//
// 回滚放在 defer 里，不交给 g.DB().Transaction：test 里调用 t.Fatal 时协程直接退出（runtime.Goexit），回调不会返回，
// Transaction 看到「没有错误」就会提交，失败用例的半截数据会留在库里，让之后的测试领到别人的记录。
func With(t testing.TB, test func(context.Context, gdb.TX, Fixture) error) {
	t.Helper()
	withActor(t, 0, test)
}

func withActor(t testing.TB, actor int64, test func(context.Context, gdb.TX, Fixture) error) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	tx, err := g.DB().Begin(context.Background())
	if err != nil {
		t.Fatalf("begin deleted-data transaction: %v", err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil {
			t.Errorf("roll back deleted-data transaction: %v", err)
		}
	}()
	// 与 g.DB().Transaction 一样把事务放进上下文：服务方法的 WithTenantContext 沿用这个事务。
	tx = tx.Ctx(gdb.WithTX(tx.GetCtx(), tx))
	ctx, f, err := seedFixtureTx(tx.GetCtx(), tx, actor)
	if err == nil {
		err = test(ctx, tx, f)
	}
	if err != nil {
		var pg *pq.Error
		if errors.As(err, &pg) {
			t.Logf("fixture database error: code=%s column=%s message=%s", pg.Code, pg.Column, pg.Message)
		}
		t.Fatalf("deleted-data transaction: %v", err)
	}
}

// seedFixtureTx 在默认租户建夹具的操作人（超级管理员）、普通用户和两个角色，返回带操作人身份和操作日志收集器的上下文。
func seedFixtureTx(ctx context.Context, tx gdb.TX, actor int64) (context.Context, Fixture, error) {
	if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
		return ctx, Fixture{}, err
	}
	f := Fixture{Actor: snowflake.GenID(), User: snowflake.GenID(), Role: snowflake.GenID(), OldRole: snowflake.GenID()}
	if actor != 0 {
		f.Actor = actor
	}
	f.Username = fmt.Sprintf("deleted_fixture_%d", f.User)
	for _, id := range []int64{f.Role, f.OldRole} {
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: id, TenantId: consts.DefaultTenantId, Name: "删除回归角色", Code: fmt.Sprintf("deleted_fixture_%d", id), DataScope: 4, Status: 1, CreatedBy: f.Actor}).Insert(); err != nil {
			return ctx, f, err
		}
	}
	for _, id := range []int64{f.Actor, f.User} {
		if id != actor {
			name := f.Username
			if id == f.Actor {
				name += "_actor"
			}
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: consts.DefaultTenantId, Username: name, Password: "unusable-test-hash", RealName: "删除回归用户", Status: 1, CreatedBy: f.Actor}).Insert(); err != nil {
				return ctx, f, err
			}
		}
		// Seed a pending local employee without depending on a service under test.
		if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: id, PrimaryDeptId: 0, PrimaryMode: "pending", CreatedBy: bizctx.UserID(ctx)}).Insert(); err != nil {
			return ctx, f, err
		}
	}
	super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Fields("id").One()
	if err != nil {
		return ctx, f, err
	}
	if super.IsEmpty() {
		return ctx, f, errors.New("integration database needs the default superadmin role")
	}
	for _, binding := range [][2]int64{{f.Actor, super["id"].Int64()}, {f.User, f.Role}, {f.User, f.OldRole}} {
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: binding[0], RoleId: binding[1]}).Insert(); err != nil {
			return ctx, f, err
		}
	}
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
	ctx, f.OperationLog = operlog.WithRecorder(ctx, 0)
	return ctx, f, nil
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
