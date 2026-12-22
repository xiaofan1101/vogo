package user

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/token"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemauth "vogo/internal/service/system/auth"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestPasswordChangeRequestAffectsNewLoginsOnlyPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.51.%d.%d", snowflake.GenID()%250, snowflake.GenID()/250%250)})
		const current = "NextLogin-5012!"
		ids := []int64{f.User}
		if err := Default().ResetPassword(ctx, ids, current, ""); err != nil {
			return err
		}
		login := func(required bool) (context.Context, error) {
			res, err := systemauth.New().Login(ctx, model.LoginInput{TenantID: consts.DefaultTenantId, Username: f.Username, Password: current})
			if err != nil {
				return nil, err
			}
			if res.MustChangePassword != required || res.PasswordExpired {
				return nil, fmt.Errorf("wrong login requirement: want %v", required)
			}
			claims, err := token.ParseAccessToken(ctx, res.AccessToken)
			if err != nil {
				return nil, err
			}
			return bizctx.WithValues(ctx, bizctx.Values{UserID: f.User, PasswordChangeRequestID: claims.PasswordChangeRequestID}), nil
		}
		check := func(session context.Context, want bool) error {
			info, err := Default().GetUserInfo(session, f.User)
			if err != nil {
				return err
			}
			if info.MustChangePassword != want || info.SessionPasswordChangeRequested != want {
				return fmt.Errorf("wrong session requirement: want %v", want)
			}
			return nil
		}
		old, err := login(false)
		if err != nil {
			return err
		}
		if err = Default().RequirePasswordChange(ctx, ids, true); err != nil {
			return err
		}
		list, err := Default().List(ctx, &model.UserListInput{Username: f.Username, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		found := false
		for _, item := range list.Items {
			if item.Id == f.User {
				found = item.PasswordChangeRequested
			} else if item.PasswordChangeRequested {
				return fmt.Errorf("unselected user marked for password change")
			}
		}
		if !found {
			return fmt.Errorf("admin list did not show the pending request")
		}
		first, err := login(true)
		if err != nil {
			return err
		}
		if err = Default().RequirePasswordChange(ctx, ids, true); err != nil {
			return err
		}
		if changes := f.OperationLog.Changes(); len(changes) != 1 || changes[0].Action != "password-change-request" || changes[0].Id != fmt.Sprint(f.User) {
			return fmt.Errorf("repeat request should be audited as a single change")
		}
		if err = check(old, false); err != nil {
			return err
		}
		if err = check(first, true); err != nil {
			return err
		}
		if err = Default().RequirePasswordChange(ctx, ids, false); err != nil {
			return err
		}
		if f.OperationLog.Action() != "cancel-password-change-request" || len(f.OperationLog.Changes()) != 2 {
			return fmt.Errorf("cancellation should have its own audit action")
		}
		if err = check(first, false); err != nil {
			return err
		}
		if err = Default().RequirePasswordChange(ctx, ids, true); err != nil {
			return err
		}
		if err = check(first, false); err != nil {
			return err
		}
		next, err := login(true)
		if err != nil {
			return err
		}
		if err = check(next, true); err != nil {
			return err
		}
		if err = Default().ChangePassword(next, current, "NextLogin-5013!"); err != nil {
			return err
		}
		return check(next, false)
	})
}

func TestPasswordChangeRequestChecksWholeBatchPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ids, err := createBatchUsers(ctx, f, 2)
		if err != nil {
			return err
		}
		target := do.AdminUser{TenantId: consts.DefaultTenantId, Id: ids[1]}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(target).Data(do.AdminUser{LocalLoginEnabled: false, IdentitySourceId: snowflake.GenID()}).Update(); err != nil {
			return err
		}
		for _, bad := range [][]int64{{ids[0], f.Actor}, {ids[0], snowflake.GenID()}, ids} {
			if err = Default().RequirePasswordChange(ctx, bad, true); err == nil {
				return fmt.Errorf("accepted unmanageable account")
			}
		}
		count := func(want int) error {
			got, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId}).WhereIn("id", ids).WhereGT("password_change_request_id", 0).Count()
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("pending requests: got %d want %d", got, want)
			}
			return nil
		}
		if err = count(0); err != nil {
			return err
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(target).Data(do.AdminUser{LocalLoginEnabled: true, IdentitySourceId: 0, MustChangePassword: true}).Update(); err != nil {
			return err
		}
		if err = Default().RequirePasswordChange(ctx, []int64{ids[1], ids[0], ids[1]}, true); err != nil {
			return err
		}
		if err = count(2); err != nil {
			return err
		}
		if err = Default().RequirePasswordChange(ctx, ids, false); err != nil {
			return err
		}
		if err = count(0); err != nil {
			return err
		}
		info, err := Default().GetUserInfo(ctx, ids[1])
		if err != nil {
			return err
		}
		if !info.MustChangePassword || info.SessionPasswordChangeRequested {
			return fmt.Errorf("cancellation cleared another password rule")
		}
		return nil
	})
}
