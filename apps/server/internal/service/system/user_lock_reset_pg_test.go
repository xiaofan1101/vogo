package system

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemauth "vogo/internal/service/system/auth"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 只有“锁定账号”权限时只能延长锁定：把仍有效的锁定改短等于提前解锁，需要“解除锁定”权限。
func TestManualLockCanOnlyBeShortenedWithUnlockPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:lock"}); err != nil {
			return err
		}
		if err := systemuser.Default().Lock(ctx, f.User, gtime.Now().Add(2*time.Hour)); err != nil {
			return fmt.Errorf("locking an account must be allowed, got %v", err)
		}
		if err := systemuser.Default().Lock(ctx, f.User, gtime.Now().Add(time.Minute)); err == nil || !strings.Contains(err.Error(), "解除锁定") {
			return fmt.Errorf("shortening an active lock without the unlock permission must be rejected, got %v", err)
		}
		if err := systemuser.Default().Lock(ctx, f.User, gtime.Now().Add(3*time.Hour)); err != nil {
			return fmt.Errorf("extending an active lock must be allowed, got %v", err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:lock", "system:user:unlock"}); err != nil {
			return err
		}
		if err := systemuser.Default().Lock(ctx, f.User, gtime.Now().Add(time.Minute)); err != nil {
			return fmt.Errorf("an operator who may unlock may also shorten a lock, got %v", err)
		}
		return nil
	})
}

// 失败计数的重置点只由解除锁定或重置密码写入：已经过期的手动锁定截止时间不能清空之前的登录失败。
func TestExpiredManualLockDoesNotResetLoginFailuresPostgres(t *testing.T) {
	// 这里只验证失败锁定；同一 IP 失败多次后要求的图形验证码由 auth_captcha_pg_test 覆盖。
	skipLoginCaptcha(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		id := snowflake.GenID()
		ip := fmt.Sprintf("198.51.%d.%d", id%250, id/250%250)
		attempts := systemconfig.New().RuntimeIntForTenantTx(ctx, tx, tenant, "security.login.maxFailedAttempts", 5)
		if attempts <= 0 {
			return nil
		}
		failedAt := gtime.Now().Add(-10 * time.Minute)
		for range attempts {
			if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: snowflake.GenID(), TenantId: tenant, Username: f.Username, Ip: ip, Status: 2, Msg: systemauditlog.LoginCredentialFailureKey, LoginTime: failedAt}).Insert(); err != nil {
				return err
			}
		}
		// 锁定被改到“刚刚过期”：以前会被当作解除时间，把十分钟前的失败一笔勾销。
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Data(do.AdminUser{LockedUntil: gtime.Now().Add(-time.Minute)}).Update(); err != nil {
			return err
		}
		login := bizctx.WithValues(ctx, bizctx.Values{ClientIP: ip})
		if _, err := systemauth.New().Login(login, model.LoginInput{TenantID: tenant, Username: f.Username, Password: "Wrong-Guess-9274!"}); err == nil || !strings.Contains(err.Error(), "登录失败次数过多") {
			return fmt.Errorf("an expired manual lock must not reset the failure count, got %v", err)
		}
		if err := systemuser.Default().Unlock(ctx, f.User); err != nil {
			return err
		}
		if _, err := systemauth.New().Login(login, model.LoginInput{TenantID: tenant, Username: f.Username, Password: "Wrong-Guess-9274!"}); !hasLoginFailureKey(err, systemauditlog.LoginCredentialFailureKey) {
			return fmt.Errorf("unlocking must restart the failure count, got %v", err)
		}
		return nil
	})
}

// busyPasswordSlots 换上一个名额已被占满的池，测试结束后恢复。
func busyPasswordSlots(t *testing.T, pool **systemcredential.PasswordVerifySlots) {
	t.Helper()
	busy := systemcredential.NewPasswordVerifySlots(1, 10*time.Millisecond)
	release, err := busy.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	previous := *pool
	*pool = busy
	t.Cleanup(func() {
		*pool = previous
		release()
	})
}

// 管理员为他人设置密码（重置密码、新建账号）用单独的名额池：登录名额占满时照常进行，管理名额占满时不再哈希，
// 管理操作再多也不会占用登录的名额。
func TestManagedPasswordHashingUsesItsOwnSlotsPostgres(t *testing.T) {
	busyPasswordSlots(t, &systemcredential.LoginPasswordSlots)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := systemuser.Default().ResetPassword(ctx, []int64{f.User}, "Managed-Slot-9274!", ""); err != nil {
			return fmt.Errorf("busy login slots must not block an administrator's password reset, got %v", err)
		}
		return nil
	})
	useManagedPasswordSlots(t, 1, 1)
	occupyManagedPasswordSlots(t, consts.DefaultTenantId)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := systemuser.Default().ResetPassword(ctx, []int64{f.User}, "Managed-Slot-9274!", ""); err == nil || !strings.Contains(err.Error(), "请求较多") {
			return fmt.Errorf("a password reset must wait for a managed password slot, got %v", err)
		}
		create := &model.UserCreateInput{Username: fmt.Sprintf("managed_slot_%d", snowflake.GenID()), Password: "Managed-Slot-9274!", Status: consts.StatusEnabled}
		if err := systemuser.Default().Create(ctx, create); err == nil || !strings.Contains(err.Error(), "请求较多") {
			return fmt.Errorf("creating an account must wait for a managed password slot, got %v", err)
		}
		return nil
	})
}

// useManagedPasswordSlots 换上一个容量确定、等待很短的管理密码名额池，测试结束后恢复。
func useManagedPasswordSlots(t *testing.T, total, perTenant int) {
	t.Helper()
	previous := systemcredential.ManagedPasswordSlots
	systemcredential.ManagedPasswordSlots = systemcredential.NewTenantPasswordSlots(total, perTenant, 20*time.Millisecond)
	t.Cleanup(func() { systemcredential.ManagedPasswordSlots = previous })
}

// occupyManagedPasswordSlots 以指定租户的身份领取管理密码名额，直到被拒绝为止，测试结束后归还。
func occupyManagedPasswordSlots(t *testing.T, tenant string) {
	t.Helper()
	var releases []func()
	for {
		release, err := systemcredential.ManagedPasswordSlots.Acquire(context.Background(), tenant)
		if err != nil {
			break
		}
		releases = append(releases, release)
	}
	t.Cleanup(func() {
		for _, release := range releases {
			release()
		}
	})
}

// 一个租户占满了自己能用的管理密码名额时，其他租户仍能重置密码和新建账号。
func TestManagedPasswordSlotsAreLimitedPerTenantPostgres(t *testing.T) {
	useManagedPasswordSlots(t, 2, 1)
	occupyManagedPasswordSlots(t, fmt.Sprintf("slot_hog_%d", snowflake.GenID()))
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := systemuser.Default().ResetPassword(ctx, []int64{f.User}, "Managed-Slot-9274!", ""); err != nil {
			return fmt.Errorf("another tenant filling its password slots must not block this tenant's reset, got %v", err)
		}
		create := &model.UserCreateInput{Username: fmt.Sprintf("managed_slot_%d", snowflake.GenID()), Password: "Managed-Slot-9274!", Status: consts.StatusEnabled}
		if err := systemuser.Default().Create(ctx, create); err != nil {
			return fmt.Errorf("another tenant filling its password slots must not block account creation, got %v", err)
		}
		return nil
	})
}

// 目标检查在领取名额之前完成：本租户名额被占满时，不能重置的目标仍直接报告目标错误，而不是排队等名额。
func TestResetPasswordChecksTargetsBeforeTakingASlotPostgres(t *testing.T) {
	useManagedPasswordSlots(t, 2, 1)
	occupyManagedPasswordSlots(t, consts.DefaultTenantId)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Data(do.AdminUser{LocalLoginEnabled: false}).Update(); err != nil {
			return err
		}
		if err := systemuser.Default().ResetPassword(ctx, []int64{f.User}, "Managed-Slot-9274!", ""); err == nil || !strings.Contains(err.Error(), "身份源") {
			return fmt.Errorf("a target that cannot be reset must fail its check without waiting for a slot, got %v", err)
		}
		return nil
	})
}

// 重置密码不能用在自己身上：不核对原密码就换掉自己的密码，持有会话的人就能接管账号。
func TestResetPasswordRejectsTheOperatorsOwnAccountPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := systemuser.Default().ResetPassword(ctx, []int64{f.User, f.Actor}, "Self-Reset-9274!", ""); err == nil || !strings.Contains(err.Error(), "修改密码") {
			return fmt.Errorf("resetting the operator's own password must be rejected, got %v", err)
		}
		return nil
	})
}

// hasLoginFailureKey 判断报错是否是按指定编码创建的。
func hasLoginFailureKey(err error, key string) bool {
	message, ok := inputerror.Message(err)
	return ok && message.Key == key
}
