package openapi

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

// 审批提醒只发给此刻真的能审批的人：角色过期、账号过期、停用的上级菜单都会让审批权限失效，收到提醒也打不开页面。
func TestReviewNotificationsOnlyReachEffectiveReviewersPostgres(t *testing.T) {
	past, future := gtime.New(time.Now().Add(-time.Hour)), gtime.New(time.Now().Add(time.Hour))
	cases := map[string]struct {
		change func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error
		want   int
	}{
		"effective reviewer": {change: func(context.Context, gdb.TX, *managedAPIFixture) error { return nil }, want: 1},
		"role expired": {change: func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
			_, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: f.tenant, Id: f.role}).Data(do.AdminRole{ValidUntil: past}).Update()
			return err
		}},
		"role not started": {change: func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
			_, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: f.tenant, Id: f.role}).Data(do.AdminRole{ValidFrom: future}).Update()
			return err
		}},
		"account expired": {change: func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
			_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: f.tenant, Id: f.actor}).Data(do.AdminUser{ValidUntil: past}).Update()
			return err
		}},
		"account disabled": {change: func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
			_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: f.tenant, Id: f.actor}).Data(do.AdminUser{Status: 2}).Update()
			return err
		}},
		"parent page disabled": {change: func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
			page := snowflake.GenID()
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: page, TenantId: f.tenant, Name: "apps", Title: "apps", Type: 2, Status: 2, Pid: 0, Level: 1, TreePath: "0/"}).Insert(); err != nil {
				return err
			}
			_, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: f.tenant, AuthCode: "open-api:app:review"}).
				Data(do.AdminMenu{Pid: page, TreePath: fmt.Sprintf("0/%d/", page)}).Update()
			return err
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
				if err := tc.change(ctx, tx, f); err != nil {
					return err
				}
				if err := notifyReviewersTx(ctx, tx, f.tenant, entity.OpenApiApp{Id: snowflake.GenID(), Name: "Partner"}, time.Now()); err != nil {
					return err
				}
				got, err := reviewNoticeCount(ctx, tx, f)
				if err != nil || got != tc.want {
					return fmt.Errorf("review notices = %d (err=%v), want %d", got, err, tc.want)
				}
				return nil
			})
		})
	}
}

func reviewNoticeCount(ctx context.Context, tx gdb.TX, f *managedAPIFixture) (int, error) {
	return dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: f.tenant}).WhereLike("source_key", "open-api-review:%").Count()
}

// 轮换后旧 Token 在过渡期结束时失效是预期的，新 Token 已经发给调用方：不能再提醒「即将到期」让人又去轮换一次。
func TestRotatedTokenIsNotRemindedOfExpiryPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		var err error
		if f.client, err = New().CreateApp(ctx, model.OpenAPIAppCreateInput{Name: "Rotated app", ContactEmail: "ops@example.com", OpenAPIAppGrant: f.grant()}); err != nil {
			return err
		}
		later := time.Now().AddDate(0, 0, 90).Format(time.RFC3339)
		if f.token, _, err = New().CreateAppToken(ctx, model.OpenAPITokenCreateInput{AppId: f.client, Name: "Old", ExpiresAt: later}); err != nil {
			return err
		}
		if _, err = New().RotateAppToken(ctx, model.OpenAPITokenRotateInput{Id: f.token, Grace: "30d", ExpiresAt: later}); err != nil {
			return err
		}
		for _, at := range []time.Time{time.Now().Add(time.Minute), time.Now().AddDate(0, 0, 25)} {
			if due, err := expiringTokensTx(ctx, tx, f.tenant, at); err != nil || len(due) != 0 {
				return fmt.Errorf("the replaced token was reported as expiring at %s: %+v (err=%v)", at.Format(time.DateOnly), due, err)
			}
		}
		return nil
	})
}
