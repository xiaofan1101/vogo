package member

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 会员密码登录与后台相同的失败锁定（security.login.maxFailedAttempts，默认 5 次；security.login.lockMinutes，默认 30 分钟）：
// 同一 IP 对同一账号输错 5 次后，密码正确也暂停这个 IP 登录这个账号；换一个 IP 不受影响；管理员重置密码后重新计数。
func TestPortalLoginLocksTheSourceAfterRepeatedFailuresPostgres(t *testing.T) {
	skipPortalLoginCaptcha(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		clientFor := func() context.Context {
			id := snowflake.GenID()
			return bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)})
		}
		attacker := clientFor()
		username, password := fmt.Sprintf("lock_member_%d", snowflake.GenID()), "Lock-Member-5148!"
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: password, Status: consts.StatusEnabled}); err != nil {
			return err
		}
		login := func(ctx context.Context, password string) error {
			_, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: consts.DefaultTenantId, Username: username, Password: password})
			return err
		}
		locked := func(err error) bool { return err != nil && strings.Contains(err.Error(), "登录失败次数过多") }

		for attempt := 1; attempt <= 5; attempt++ {
			if err := login(attacker, "Wrong-Password-1!"); err == nil || gerror.Code(err).Code() != consts.CodePasswordWrong {
				return fmt.Errorf("failure %d must report a wrong password, got %v", attempt, err)
			}
		}
		if err := login(attacker, password); !locked(err) {
			return fmt.Errorf("the right password must be refused after 5 failures from the same IP, got %v", err)
		}
		if err := login(clientFor(), password); err != nil {
			return fmt.Errorf("another IP must still sign in, got %v", err)
		}
		memberID, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Value("id")
		if err != nil {
			return err
		}
		newPassword := "Lock-Member-Reset-7261!"
		if err := NewMemberService().ResetPassword(ctx, memberID.Int64(), newPassword); err != nil {
			return err
		}
		if err := login(attacker, newPassword); err != nil {
			return fmt.Errorf("a password reset must clear the failures counted before it, got %v", err)
		}
		return nil
	})
}
