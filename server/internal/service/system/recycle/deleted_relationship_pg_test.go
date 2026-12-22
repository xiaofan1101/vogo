package recycle

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// Uses rolled-back fixture rows only; never alters or clears application data.
func TestDeletedRoleBindingRemainsStoredAndCanBeReassignedPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the PostgreSQL integration database")
	}
	ctx := context.Background()
	rollback := errors.New("rollback deleted-binding fixture")
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		id, userID, roleID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO shared, public"); err != nil {
			return err
		}
		if err := pgtest.CreateTenantTx(ctx, tx, "deleted_binding_test"); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, "deleted_binding_test"); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{
			Id: id, TenantId: "deleted_binding_test", UserId: userID, RoleId: roleID,
		}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).
			Where(do.AdminUserRole{Id: id, TenantId: "deleted_binding_test"}).Delete(); err != nil {
			return err
		}
		stored, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Unscoped().
			Where(do.AdminUserRole{Id: id, TenantId: "deleted_binding_test"}).Count()
		if err != nil {
			return err
		}
		if stored != 1 {
			t.Error("deleting a binding must retain the original row for recovery")
		}
		active, err := dao.AdminUserRole.Ctx(ctx).TX(tx).
			Where(do.AdminUserRole{UserId: userID, TenantId: "deleted_binding_test"}).Count()
		if err != nil {
			return err
		}
		if active != 0 {
			t.Error("deleted bindings must not be returned by ordinary queries")
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{
			Id: snowflake.GenID(), TenantId: "deleted_binding_test", UserId: userID, RoleId: roleID,
		}).Insert(); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("binding deletion/reassignment: %v", err)
	}
}
