package tenant

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationservice "vogo/internal/service/notification"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func expiryNotificationFixture(t *testing.T, withAdmins bool) (context.Context, string, []int64) {
	t.Helper()
	tenant := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant})
	users := []int64{snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()}
	role := snowflake.GenID()
	t.Cleanup(func() {
		if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			for _, table := range []string{"admin_notice_recipient", "admin_notice", "admin_user_role", "admin_user", "admin_role"} {
				if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE tenant_id=$1", tenant); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Error(err)
		}
	})
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenant}).Data(do.Tenant{ExpireAt: gtime.New(time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second))}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: role, TenantId: tenant, Code: consts.RoleCodeTenantAdmin, Name: "租户管理员", IsBuiltin: true, DataScope: 1, Status: 1}).Insert(); err != nil {
			return err
		}
		for i, id := range users {
			status := 1
			if i == 3 {
				status = 2
			}
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: tenant, Username: fmt.Sprint(id), Password: "unused", Status: status}).Insert(); err != nil {
				return err
			}
			if withAdmins && i != 2 {
				if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: tenant, UserId: id, RoleId: role}).Insert(); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return ctx, tenant, users
}
func TestTenantExpiryNotificationReachesAdminsPostgres(t *testing.T) {
	ctx, tenant, users := expiryNotificationFixture(t, true)
	var stale expiryReminderTenant
	if err := pgmodel.Public(ctx, dao.Tenant).Fields("id,name,expire_at").Where(do.Tenant{Id: tenant}).Scan(&stale); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- NewTenantCronService().NotifyExpiring(context.Background()) }()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		for i, user := range users {
			inbox, err := notificationservice.NewNoticeService().InboxList(bizctx.WithValues(ctx, bizctx.Values{UserID: user}), model.NoticeInboxListInput{Page: 1, PageSize: 10, Category: "system"})
			if err != nil {
				return err
			}
			want := 0
			if i < 2 {
				want = 1
			}
			if inbox.Total != want {
				return fmt.Errorf("recipient %d inbox=%d want=%d", i, inbox.Total, want)
			}
		}
		count, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: tenant}).Count()
		if err != nil {
			return err
		}
		if count != 2 {
			return fmt.Errorf("retry created duplicate/orphan notices: %d", count)
		}
		_, err = pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenant}).Data(do.Tenant{ExpireAt: gtime.New(time.Now().Add(120 * time.Hour).UTC().Truncate(time.Second))}).Update()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if handled, err := NewTenantCronService().notifyExpiringTenant(ctx, stale, time.Now(), time.Now().AddDate(0, 0, 7)); err != nil || handled {
		t.Fatalf("stale expiry snapshot delivered: %v %v", handled, err)
	}
	if err := NewTenantCronService().NotifyExpiring(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		inbox, err := notificationservice.NewNoticeService().InboxList(bizctx.WithValues(ctx, bizctx.Values{UserID: users[0]}), model.NoticeInboxListInput{Page: 1, PageSize: 10, Category: "system"})
		if err != nil {
			return err
		}
		if inbox.Total != 2 {
			return fmt.Errorf("new expiry did not create a new reminder: %d", inbox.Total)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func TestTenantExpiryNotificationReportsFailureAndContinuesPostgres(t *testing.T) {
	expiryNotificationFixture(t, false)
	ctx, tenant, users := expiryNotificationFixture(t, true)
	if err := NewTenantCronService().NotifyExpiring(context.Background()); err == nil {
		t.Fatal("missing recipients reported success")
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		inbox, err := notificationservice.NewNoticeService().InboxList(bizctx.WithValues(ctx, bizctx.Values{UserID: users[0]}), model.NoticeInboxListInput{Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if inbox.Total != 1 {
			return fmt.Errorf("one failed tenant blocked healthy tenant: %d", inbox.Total)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
