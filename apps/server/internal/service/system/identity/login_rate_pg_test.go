package identity

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemcredential "vogo/internal/service/system/credential"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 发起企业登录、接收 SAML 断言时还不知道是谁，只能按 IP 限流：其他 IP 不受影响，同一 IP 换身份源也拿不到新的额度（计数键不含身份源）。
// 按身份源共用一个计数会让少量请求封住整个租户的企业登录。
func TestIdentityRedirectRateIsPerIPNotPerSourcePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	prefix := snowflake.GenID() % 200
	for attempt := 0; attempt <= identityLoginAccountLimit+5; attempt++ {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, ClientIP: fmt.Sprintf("10.%d.%d.%d", prefix, attempt/250, attempt%250)})
		if err := identityRedirectRate(ctx); err != nil {
			t.Fatalf("attempt %d from a new IP must not be throttled by other people's attempts, got %v", attempt, err)
		}
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, ClientIP: fmt.Sprintf("10.%d.255.1", prefix)})
	var err error
	for attempt := 0; attempt <= identityLoginIPLimit; attempt++ {
		err = identityRedirectRate(ctx)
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
	source := snowflake.GenID()
	username := fmt.Sprintf("ldap_rate_%d", snowflake.GenID())
	prefix := snowflake.GenID() % 200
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
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("192.0.2.%d", snowflake.GenID()%250)})
		var err error
		for attempt := 0; attempt < systemcredential.CurrentPasswordAccountLimit; attempt++ {
			if err = systemuser.Default().ChangePassword(ctx, fmt.Sprintf("Wrong-Guess-%d!", attempt), "Changed-Pass-9274!"); err == nil || !strings.Contains(err.Error(), "旧密码不正确") {
				return fmt.Errorf("attempt %d must fail as a wrong old password, got %v", attempt, err)
			}
		}
		if err = systemuser.Default().ChangePassword(ctx, "Wrong-Guess-final!", "Changed-Pass-9274!"); err == nil || !strings.Contains(err.Error(), "频繁") {
			return fmt.Errorf("guesses beyond the limit must be throttled, got %v", err)
		}
		return nil
	})
}

// 失败计数重置点不能把统计起点推到将来：重置点在将来时（如时钟偏差）同一 IP 的密码错误仍然计入失败锁定；
// 已经过去的重置点（解除锁定的时间）之前的失败不再计入。
func TestFailureLockResetPointCannotMoveIntoTheFuturePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	tenantID := consts.DefaultTenantId
	username := fmt.Sprintf("manual_lock_%d", snowflake.GenID())
	ip := "203.0.113.78"
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, ClientIP: ip})
	rollback := fmt.Errorf("rollback")
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		failedAt := gtime.Now().Add(-10 * time.Minute)
		for i := 0; i < 10; i++ {
			if _, err := dao.SysLoginLog.Ctx(txCtx).TX(tx).Data(do.SysLoginLog{Id: snowflake.GenID(), TenantId: tenantID, Username: username, Ip: ip, Status: 2, Msg: systemauditlog.LoginCredentialFailureKey, LoginTime: failedAt}).Insert(); err != nil {
				return err
			}
		}
		locked, err := systemauditlog.LoginFailureLockedTx(txCtx, tx, tenantID, username, ip, gtime.Now().Add(7*24*time.Hour))
		if err != nil {
			return err
		}
		if !locked {
			return fmt.Errorf("a reset point in the future must not hide credential failures")
		}
		// 已经解除的锁：解除之前的失败不再计入。
		if locked, err = systemauditlog.LoginFailureLockedTx(txCtx, tx, tenantID, username, ip, gtime.Now().Add(-time.Minute)); err != nil || locked {
			return fmt.Errorf("failures before the unlock time must not count, locked=%v err=%v", locked, err)
		}
		return rollback
	})
	if err != rollback {
		t.Fatal(err)
	}
}

// 登录的 IP 额度不分租户：换一个租户域名不能拿到新的额度。
func TestLoginIPQuotaIsSharedAcrossTenantsPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	id := snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)})
	for attempt := 0; attempt < systemcredential.LocalLoginIPLimit; attempt++ {
		if err := systemcredential.LocalLoginRate(ctx, consts.DefaultTenantId, fmt.Sprintf("ip_quota_%d_%d", id, attempt)); err != nil {
			t.Fatalf("attempt %d within the IP limit must pass, got %v", attempt, err)
		}
	}
	if err := systemcredential.LocalLoginRate(ctx, fmt.Sprintf("tenant_%d", id), fmt.Sprintf("ip_quota_%d_other", id)); err == nil || !strings.Contains(err.Error(), "频繁") {
		t.Fatalf("another tenant from the same IP must share the IP quota, got %v", err)
	}
}

// IPv6 按 /64 计数：同一终端可以随意更换 /64 内的地址，按单个地址计数挡不住。
func TestLoginIPQuotaAggregatesIPv6By64Postgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	id := snowflake.GenID()
	a, b := id%0xfff0, id/0xfff0%0xfff0
	for attempt := 0; attempt < systemcredential.LocalLoginIPLimit; attempt++ {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("2001:db8:%x:%x::%x", a, b, attempt+1)})
		if err := systemcredential.LocalLoginRate(ctx, consts.DefaultTenantId, fmt.Sprintf("v6_quota_%d_%d", id, attempt)); err != nil {
			t.Fatalf("attempt %d within the IP limit must pass, got %v", attempt, err)
		}
	}
	sameNetwork := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("2001:db8:%x:%x:ffff:ffff:ffff:fffe", a, b)})
	if err := systemcredential.LocalLoginRate(sameNetwork, consts.DefaultTenantId, fmt.Sprintf("v6_quota_%d_final", id)); err == nil || !strings.Contains(err.Error(), "频繁") {
		t.Fatalf("another address in the same /64 must share the IP quota, got %v", err)
	}
	otherNetwork := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("2001:db8:%x:%x::1", a, b+1)})
	if err := systemcredential.LocalLoginRate(otherNetwork, consts.DefaultTenantId, fmt.Sprintf("v6_quota_%d_other", id)); err != nil {
		t.Fatalf("a different /64 must keep its own quota, got %v", err)
	}
}

// 账号计数里的 IP 同样按 /64 聚合，IPv4 保持原样。
func TestAccountAtClientIPAggregatesIPv6By64(t *testing.T) {
	at := func(ip string) string {
		return systemcredential.AccountAtClientIP(bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: ip}), "alice")
	}
	if at("2001:db8:1:2::1") != at("2001:db8:1:2:ffff::9") {
		t.Fatal("addresses in the same /64 must share the account counter")
	}
	if at("2001:db8:1:2::1") == at("2001:db8:1:3::1") {
		t.Fatal("different /64 networks must not share the account counter")
	}
	if got := at("203.0.113.5"); got != "alice@203.0.113.5" {
		t.Fatalf("IPv4 must stay unchanged, got %q", got)
	}
}

// 失败锁定按“账号 + IP”统计时，IPv6 同样按 /64 聚合；登录日志里无法解析的 IP 不影响查询。
func TestFailureLockAggregatesIPv6By64Postgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	tenantID := consts.DefaultTenantId
	username := fmt.Sprintf("v6_lock_%d", snowflake.GenID())
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	rollback := fmt.Errorf("rollback")
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		ips := []string{"", "unknown", "2001:db8:5:6::1", "2001:db8:5:6::2", "2001:db8:5:6::3", "2001:db8:5:6:ffff::4", "2001:db8:5:6::5",
			"203.0.113.9", "203.0.113.9", "203.0.113.9", "203.0.113.9", "203.0.113.9"}
		for _, ip := range ips {
			if _, err := dao.SysLoginLog.Ctx(txCtx).TX(tx).Data(do.SysLoginLog{Id: snowflake.GenID(), TenantId: tenantID, Username: username, Ip: ip, Status: 2, Msg: systemauditlog.LoginCredentialFailureKey, LoginTime: gtime.Now()}).Insert(); err != nil {
				return err
			}
		}
		for ip, want := range map[string]bool{"2001:db8:5:6::99": true, "2001:db8:5:7::1": false, "203.0.113.9": true, "203.0.113.10": false} {
			locked, err := systemauditlog.LoginFailureLockedTx(txCtx, tx, tenantID, username, ip, nil)
			if err != nil {
				return err
			}
			if locked != want {
				return fmt.Errorf("failure lock for %s: want locked=%v, got %v", ip, want, locked)
			}
		}
		return rollback
	})
	if err != rollback {
		t.Fatal(err)
	}
}
