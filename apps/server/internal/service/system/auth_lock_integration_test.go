package system

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/nosql/redis/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/base/bizctx"
	"vogo/internal/base/tenancy"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemauth "vogo/internal/service/system/auth"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 登录失败锁定按“账号 + IP”生效：同一 IP 失败达到阈值后只暂停这个 IP 登录该账号，其他 IP 仍可正常登录，
// 匿名请求锁不住别人的账号；管理员手动锁定仍作用于整个账号，解锁后重新开始统计失败次数。
func TestAdminLoginLockLifecyclePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL lock tests")
	}
	// 这里只验证失败锁定；同一 IP 失败多次后要求的图形验证码由 auth_captcha_pg_test 覆盖。
	skipLoginCaptcha(t)

	tenantID := consts.DefaultTenantId
	userID := snowflake.GenID()
	username := fmt.Sprintf("lock_lifecycle_%d", userID)
	password := "Lock-Lifecycle-9274!"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{
		TenantID: tenantID,
		UserID:   1,
		Username: "admin",
	})
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		_, err := dao.AdminUser.Ctx(txCtx).TX(tx).Data(do.AdminUser{
			Id:       userID,
			TenantId: tenantID,
			Username: username,
			Password: string(hash),
			RealName: "Lock lifecycle test",
			Status:   consts.StatusEnabled,
		}).Insert()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		systemsession.CleanupAdminSessionCache(cleanupCtx, tenantID, userID)
		if err := bizfixture.DeleteLoginAlertNotices(cleanupCtx, tenantID, userID); err != nil {
			t.Errorf("cleanup login alerts: %v", err)
		}
		if _, err := g.DB().Exec(cleanupCtx, "DELETE FROM shared.sys_login_log WHERE tenant_id=$1 AND username=$2", tenantID, username); err != nil {
			t.Errorf("cleanup login logs: %v", err)
		}
		if _, err := g.DB().Exec(cleanupCtx, "DELETE FROM shared.auth_session_version WHERE tenant_id=$1 AND principal_type=$2 AND principal_id=$3", tenantID, systemsession.SessionPrincipalAdmin, userID); err != nil {
			t.Errorf("cleanup session version: %v", err)
		}
		if _, err := g.DB().Exec(cleanupCtx, "DELETE FROM shared.admin_user WHERE tenant_id=$1 AND id=$2", tenantID, userID); err != nil {
			t.Errorf("cleanup admin user: %v", err)
		}
	})

	maxAttempts := systemconfig.Config().RuntimeIntForTenant(ctx, tenantID, "security.login.maxFailedAttempts", 5)
	if maxAttempts < 2 || maxAttempts+3 > systemcredential.LocalLoginAccountLimit {
		t.Fatalf("integration test requires 2 <= security.login.maxFailedAttempts <= %d, got %d", systemcredential.LocalLoginAccountLimit-3, maxAttempts)
	}
	attacker := bizfixture.LoginContextFromIP(tenantID)
	owner := bizfixture.LoginContextFromIP(tenantID)
	login := func(ctx context.Context, password string) error {
		_, err := systemauth.Auth().Login(ctx, model.LoginInput{Username: username, Password: password, TenantID: tenantID})
		return err
	}

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := login(attacker, "wrong"); err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
			t.Fatalf("failure %d must be reported as a wrong password, got %v", attempt, err)
		}
	}
	if err := login(attacker, password); err == nil || !strings.Contains(err.Error(), "登录失败次数过多") {
		t.Fatalf("the IP that reached the failure limit must be paused even with the right password, got %v", err)
	}
	if lockedUntil := loadAdminUserLockedUntil(t, ctx, tenantID, userID); systemauditlog.AdminUserLockedAt(time.Now(), lockedUntil) {
		t.Fatalf("failed logins from one IP must not lock the whole account, locked_until=%v", lockedUntil)
	}
	if err := login(owner, password); err != nil {
		t.Fatalf("the account owner on another IP must still sign in, got %v", err)
	}

	manualLockUntil := gtime.Now().Add(time.Hour)
	if err := systemuser.User().Lock(ctx, userID, manualLockUntil); err != nil {
		t.Fatal(err)
	}
	if version := loadAdminSessionVersion(t, ctx, tenantID, userID); version < 2 {
		t.Fatalf("manual lock must advance the authoritative session version, got %d", version)
	}
	if err := login(owner, password); err == nil || !strings.Contains(err.Error(), "账号已被锁定") {
		t.Fatalf("a manual lock must stop every IP, got %v", err)
	}
	if err := systemuser.User().Unlock(ctx, userID); err != nil {
		t.Fatal(err)
	}
	if err := login(attacker, password); err != nil {
		t.Fatalf("a manual unlock must restart failure counting for every IP, got %v", err)
	}
}

// 不存在的账号同样在失败达到阈值后提示失败次数过多，提示语不能用来判断账号是否存在。
func TestLoginFailureLockTreatsUnknownUsernamesTheSamePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL lock tests")
	}
	skipLoginCaptcha(t)
	tenantID := consts.DefaultTenantId
	username := fmt.Sprintf("lock_unknown_%d", snowflake.GenID())
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_login_log WHERE tenant_id=$1 AND username=$2", tenantID, username); err != nil {
			t.Errorf("cleanup login logs: %v", err)
		}
	})
	ctx := bizfixture.LoginContextFromIP(tenantID)
	maxAttempts := systemconfig.Config().RuntimeIntForTenant(ctx, tenantID, "security.login.maxFailedAttempts", 5)
	for range maxAttempts {
		if _, err := systemauth.Auth().Login(ctx, model.LoginInput{Username: username, Password: "wrong", TenantID: tenantID}); err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
			t.Fatalf("an unknown username must fail as a wrong password, got %v", err)
		}
	}
	if _, err := systemauth.Auth().Login(ctx, model.LoginInput{Username: username, Password: "wrong", TenantID: tenantID}); err == nil || !strings.Contains(err.Error(), "登录失败次数过多") {
		t.Fatalf("an unknown username must be paused like an existing one, got %v", err)
	}
}

func loadAdminSessionVersion(t *testing.T, ctx context.Context, tenantID string, userID int64) int64 {
	t.Helper()
	var version int64
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var err error
		version, err = systemsession.CurrentSessionVersionTx(txCtx, tx, tenantID, systemsession.SessionPrincipalAdmin, userID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return version
}

func loadAdminUserLockedUntil(t *testing.T, ctx context.Context, tenantID string, userID int64) *gtime.Time {
	t.Helper()
	var row struct {
		LockedUntil *gtime.Time `json:"locked_until"`
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		return dao.AdminUser.Ctx(txCtx).TX(tx).
			Fields("locked_until").
			Where(do.AdminUser{TenantId: tenantID, Id: userID}).
			Scan(&row)
	}); err != nil {
		t.Fatal(err)
	}
	return row.LockedUntil
}
