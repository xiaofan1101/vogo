package system

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

// 发起企业登录时还不知道是谁，只能按 IP 限流；按身份源共用一个计数会让少量请求封住整个租户的企业登录。
func TestIdentityRedirectRateIsPerIPNotPerSourcePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	source := utility.GenID()
	prefix := utility.GenID() % 200
	for attempt := 0; attempt <= identityLoginAccountLimit+5; attempt++ {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, ClientIP: fmt.Sprintf("10.%d.%d.%d", prefix, attempt/250, attempt%250)})
		if err := identityRedirectRate(ctx, source); err != nil {
			t.Fatalf("attempt %d from a new IP must not be throttled by other people's attempts, got %v", attempt, err)
		}
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, ClientIP: fmt.Sprintf("10.%d.255.1", prefix)})
	var err error
	for attempt := 0; attempt <= identityLoginIPLimit; attempt++ {
		err = identityRedirectRate(ctx, source)
	}
	if err == nil {
		t.Fatal("one IP must still be throttled")
	}
}

// 企业目录密码登录按“账号 + IP”限流：一个 IP 用完次数后，其他 IP 上的同一账号照常登录。
func TestIdentityLoginRateIsPerAccountAndIPPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	source := utility.GenID()
	username := fmt.Sprintf("ldap_rate_%d", utility.GenID())
	prefix := utility.GenID() % 200
	attacker := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, ClientIP: fmt.Sprintf("10.%d.1.1", prefix)})
	var err error
	for attempt := 0; attempt <= identityLoginAccountLimit; attempt++ {
		err = identityLoginRate(attacker, source, username)
	}
	if err == nil {
		t.Fatal("attempts beyond the limit from the same IP must be throttled")
	}
	owner := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, ClientIP: fmt.Sprintf("10.%d.2.1", prefix)})
	if err := identityLoginRate(owner, source, username); err != nil {
		t.Fatalf("another IP must not be throttled by someone else's attempts, got %v", err)
	}
}

// 修改密码时核对旧密码与登录一样限流，持有会话的人不能借此爆破原密码。
func TestChangePasswordIsRateLimitedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("192.0.2.%d", utility.GenID()%250)})
		var err error
		for attempt := 0; attempt < changePasswordAccountLimit; attempt++ {
			if err = User().ChangePassword(ctx, fmt.Sprintf("Wrong-Guess-%d!", attempt), "Changed-Pass-9274!"); err == nil || !strings.Contains(err.Error(), "旧密码不正确") {
				return fmt.Errorf("attempt %d must fail as a wrong old password, got %v", attempt, err)
			}
		}
		if err = User().ChangePassword(ctx, "Wrong-Guess-final!", "Changed-Pass-9274!"); err == nil || !strings.Contains(err.Error(), "频繁") {
			return fmt.Errorf("guesses beyond the limit must be throttled, got %v", err)
		}
		return nil
	})
}

// 管理员手动锁定期间，同一 IP 的密码错误仍然计入失败锁定；手动锁定的截止时间不能把统计起点推到将来。
func TestFailureLockStillCountsWhileManuallyLockedPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	tenantID := consts.DefaultTenantId
	username := fmt.Sprintf("manual_lock_%d", utility.GenID())
	ip := "203.0.113.78"
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, ClientIP: ip})
	rollback := fmt.Errorf("rollback")
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		failedAt := gtime.Now().Add(-10 * time.Minute)
		for i := 0; i < 10; i++ {
			if _, err := dao.SysLoginLog.Ctx(txCtx).TX(tx).Data(do.SysLoginLog{Id: utility.GenID(), TenantId: tenantID, Username: username, Ip: ip, Status: 2, Msg: loginCredentialFailureMessage, LoginTime: failedAt}).Insert(); err != nil {
				return err
			}
		}
		locked, err := loginFailureLockedTx(txCtx, tx, tenantID, username, ip, gtime.Now().Add(7*24*time.Hour))
		if err != nil {
			return err
		}
		if !locked {
			return fmt.Errorf("credential failures during a manual lock must still lock this IP")
		}
		// 已经解除的锁：解除之前的失败不再计入。
		if locked, err = loginFailureLockedTx(txCtx, tx, tenantID, username, ip, gtime.Now().Add(-time.Minute)); err != nil || locked {
			return fmt.Errorf("failures before the unlock time must not count, locked=%v err=%v", locked, err)
		}
		return rollback
	})
	if err != rollback {
		t.Fatal(err)
	}
}
