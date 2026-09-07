package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility"
)

func TestUserListCombinedFiltersPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where("id", f.user).Data(do.AdminUser{
			Phone: "123456789", Email: "search@example.test", CreatedAt: gtime.New("2026-09-06T23:59:59Z"),
		}).Update()
		if err != nil {
			return err
		}
		input := model.UserListInput{Page: 1, PageSize: 1, Username: f.username, Phone: "456", Email: "EXAMPLE", RoleId: f.role, Status: 1, CreatedFrom: "2026-09-06T00:00:00Z", CreatedTo: "2026-09-07T00:00:00Z"}
		result, err := User().listTx(ctx, tx, consts.DefaultTenantId, &input)
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].Id != f.user {
			return fmt.Errorf("combined filters: total=%d items=%d", result.Total, len(result.Items))
		}
		input.Page = 2
		result, err = User().listTx(ctx, tx, consts.DefaultTenantId, &input)
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 0 {
			return fmt.Errorf("filtered pagination count mismatch")
		}
		input.Page = 1
		input.CreatedTo = "2026-09-06T23:59:59Z"
		result, err = User().listTx(ctx, tx, consts.DefaultTenantId, &input)
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("upper timestamp bound must be exclusive")
		}
		input.CreatedTo = "2026-09-07T00:00:00Z"
		// A historical role binding must never make an active user match that role.
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{UserId: f.user, RoleId: f.role}).Delete(); err != nil {
			return err
		}
		result, err = User().listTx(ctx, tx, consts.DefaultTenantId, &input)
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
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		foreignUser, foreignRole := utility.GenID(), utility.GenID()
		phone := fmt.Sprint(f.user)
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where("id", f.user).Data(do.AdminUser{Phone: phone}).Update(); err != nil {
			return err
		}
		if err := setTenantScopeTx(ctx, tx, "filter_foreign_fixture", "shared"); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: foreignUser, TenantId: "filter_foreign_fixture", Username: f.username, Password: "unusable-test-hash", Phone: phone, Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: foreignRole, TenantId: "filter_foreign_fixture", Name: "Foreign filter role", Code: fmt.Sprintf("filter_%d", foreignRole), Status: 1}).Insert(); err != nil {
			return err
		}
		if err := setTenantScopeTx(ctx, tx, consts.DefaultTenantId, "shared"); err != nil {
			return err
		}
		// Simulate a legacy inconsistent binding: a foreign role must not match it.
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: utility.GenID(), TenantId: consts.DefaultTenantId, UserId: f.user, RoleId: foreignRole}).Insert(); err != nil {
			return err
		}
		result, err := User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 10, RoleId: foreignRole})
		if err != nil {
			return err
		}
		if result.Total != 0 {
			return fmt.Errorf("foreign role matched a local user")
		}
		if _, err := tx.Exec("SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		result, err = User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 10, Phone: phone})
		if err != nil {
			return err
		}
		if result.Total != 1 || result.Items[0].Id != f.user {
			return fmt.Errorf("phone filter leaked a foreign user or broke RLS")
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where("id", f.user).Delete(); err != nil {
			return err
		}
		result, err = User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 10, Phone: phone})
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
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.user})
		result, err := User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 100, Username: "deleted_fixture_"})
		if err != nil {
			return err
		}
		if result.Total != 1 || result.Items[0].Id != f.user {
			return fmt.Errorf("search must retain self data scope")
		}
		_, err = User().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 100, Phone: "123"})
		if err == nil {
			return fmt.Errorf("hidden phone filter was accepted")
		}
		return nil
	})
}

func TestUserListSecondPrecisionPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		input := model.UserListInput{Page: 1, PageSize: 10, Username: f.username,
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
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.user}).
				Data(do.AdminUser{CreatedAt: gtime.New(sample.timestamp)}).Update(); err != nil {
				return err
			}
			result, err := User().listTx(ctx, tx, consts.DefaultTenantId, &input)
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

func TestMemberCheckinTimeRangePostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		memberId := utility.GenID()
		memberUserID, err := generateMemberUserID()
		if err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: memberId, TenantId: consts.DefaultTenantId,
			UserId: memberUserID, Username: fmt.Sprintf("time_fixture_%d", memberId), Password: "unusable-test-hash"}).Insert(); err != nil {
			return err
		}
		for i, timestamp := range []string{"2026-09-07T02:15:31.999999Z", "2026-09-07T02:15:32Z", "2026-09-07T02:15:32.999999Z", "2026-09-07T02:15:33Z"} {
			if _, err := dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Data(do.TenantMemberCheckin{Id: utility.GenID(), TenantId: consts.DefaultTenantId,
				MemberId: memberId, CheckinDate: gtime.New(fmt.Sprintf("2026-09-%02d", i+1)), CreatedAt: gtime.New(timestamp)}).Insert(); err != nil {
				return err
			}
		}
		input := model.MemberCheckinListInput{Page: 1, PageSize: 1, MemberId: memberId,
			CreatedFrom: "2026-09-07T10:15:32+08:00", CreatedTo: "2026-09-07T10:15:33+08:00"}
		for _, page := range []int{1, 2, 3} {
			input.Page = page
			result, err := Member().CheckinList(ctx, &input)
			if err != nil {
				return err
			}
			wantRows := 1
			if page == 3 {
				wantRows = 0
			}
			if result.Total != 2 || len(result.Items) != wantRows {
				return fmt.Errorf("checkin time pagination: page=%d total=%d items=%d", page, result.Total, len(result.Items))
			}
		}
		// Existing business-date filters remain available and combine with the timestamp filter.
		input.Page, input.PageSize, input.BeginDate, input.EndDate = 1, 10, "2026-09-02", "2026-09-02"
		result, err := Member().CheckinList(ctx, &input)
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].CheckinDate != "2026-09-02" {
			return fmt.Errorf("checkin lost legacy business-date filtering")
		}
		return nil
	})
}
