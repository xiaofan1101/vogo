package user

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestUserListCombinedFiltersPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where("id", f.User).Data(do.AdminUser{
			Phone: "123456789", Email: "search@example.test", CreatedAt: gtime.New("2026-09-06T23:59:59Z"),
		}).Update()
		if err != nil {
			return err
		}
		input := model.UserListInput{Page: 1, PageSize: 1, Username: f.Username, Phone: "456", Email: "EXAMPLE", RoleId: f.Role, Status: 1, CreatedFrom: "2026-09-06T00:00:00Z", CreatedTo: "2026-09-07T00:00:00Z"}
		result, err := Default().listTx(ctx, tx, consts.DefaultTenantId, &input)
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].Id != f.User {
			return fmt.Errorf("combined filters: total=%d items=%d", result.Total, len(result.Items))
		}
		input.Page = 2
		result, err = Default().listTx(ctx, tx, consts.DefaultTenantId, &input)
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 0 {
			return fmt.Errorf("filtered pagination count mismatch")
		}
		input.Page = 1
		input.CreatedTo = "2026-09-06T23:59:59Z"
		result, err = Default().listTx(ctx, tx, consts.DefaultTenantId, &input)
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("upper timestamp bound must be exclusive")
		}
		input.CreatedTo = "2026-09-07T00:00:00Z"
		// A historical role binding must never make an active user match that role.
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{UserId: f.User, RoleId: f.Role}).Delete(); err != nil {
			return err
		}
		result, err = Default().listTx(ctx, tx, consts.DefaultTenantId, &input)
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("soft-deleted role binding leaked into search")
		}
		return nil
	})
}

func TestUserListFiltersRetainTenantIsolationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		foreignUser, foreignRole := snowflake.GenID(), snowflake.GenID()
		phone := fmt.Sprint(f.User)
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where("id", f.User).Data(do.AdminUser{Phone: phone}).Update(); err != nil {
			return err
		}
		if err := pgtest.CreateTenantTx(ctx, tx, "filter_foreign_fixture"); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, "filter_foreign_fixture"); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: foreignUser, TenantId: "filter_foreign_fixture", Username: f.Username, Password: "unusable-test-hash", Phone: phone, Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: foreignRole, TenantId: "filter_foreign_fixture", Name: "Foreign filter role", Code: fmt.Sprintf("filter_%d", foreignRole), Status: 1}).Insert(); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		// Simulate a legacy inconsistent binding: a foreign role must not match it.
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.User, RoleId: foreignRole}).Insert(); err != nil {
			return err
		}
		result, err := Default().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 10, RoleId: foreignRole})
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("foreign role matched a local user")
		}
		if _, err := tx.Exec("SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		result, err = Default().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 10, Phone: phone})
		if err != nil {
			return err
		}
		if result.Total != 1 || result.Items[0].Id != f.User {
			return fmt.Errorf("phone filter leaked a foreign user or broke RLS")
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where("id", f.User).Delete(); err != nil {
			return err
		}
		result, err = Default().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 10, Phone: phone})
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("ordinary list returned a soft-deleted user")
		}
		return nil
	})
}

func TestUserListFiltersRespectDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		result, err := Default().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 100, Username: "deleted_fixture_"})
		if err != nil {
			return err
		}
		if result.Total != 1 || result.Items[0].Id != f.User {
			return fmt.Errorf("search must retain self data scope")
		}
		_, err = Default().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 100, Phone: "123"})
		if err == nil {
			return fmt.Errorf("hidden phone filter was accepted")
		}
		return nil
	})
}

func TestUserListSecondPrecisionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		input := model.UserListInput{Page: 1, PageSize: 10, Username: f.Username,
			CreatedFrom: "2026-09-07T10:15:32+08:00", CreatedTo: "2026-09-07T10:15:33+08:00"}
		for _, sample := range []struct {
			timestamp string
			want      int
		}{
			{"2026-09-07T02:15:31.999999Z", 0},
			{"2026-09-07T02:15:32Z", 1},
			{"2026-09-07T02:15:32.999999Z", 1},
			{"2026-09-07T02:15:33Z", 0},
		} {
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).
				Data(do.AdminUser{CreatedAt: gtime.New(sample.timestamp)}).Update(); err != nil {
				return err
			}
			result, err := Default().listTx(ctx, tx, consts.DefaultTenantId, &input)
			if err != nil {
				return err
			}
			if result.Total != sample.want || len(result.Items) != sample.want {
				return fmt.Errorf("second boundary %s: total=%d items=%d want=%d", sample.timestamp, result.Total, len(result.Items), sample.want)
			}
		}
		return nil
	})
}
