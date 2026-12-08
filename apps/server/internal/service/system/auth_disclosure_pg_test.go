package system

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/base/bizctx"
	"vogo/internal/base/inputerror"
	"vogo/internal/base/tenancy"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/directory"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemauth "vogo/internal/service/system/auth"
	systemcredential "vogo/internal/service/system/credential"
	systemidentity "vogo/internal/service/system/identity"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// createLoginTestUser 建一个已提交的后台账号，测试结束后清理账号和它的登录日志。
func createLoginTestUser(t *testing.T, password string, row do.AdminUser) string {
	t.Helper()
	tenantID := consts.DefaultTenantId
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	userID := snowflake.GenID()
	username := fmt.Sprintf("disclosure_%d", userID)
	row.Id, row.TenantId, row.Username, row.Password, row.RealName = userID, tenantID, username, string(hash), "登录提示测试"
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: 1, Username: "admin"})
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		_, err := dao.AdminUser.Ctx(txCtx).TX(tx).Data(row).Insert()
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
		for _, statement := range []string{
			"DELETE FROM shared.sys_login_log WHERE tenant_id=$1 AND username=$2",
			"DELETE FROM shared.admin_user WHERE tenant_id=$1 AND username=$2",
		} {
			if _, err := g.DB().Exec(cleanupCtx, statement, tenantID, username); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	return username
}

// 账号停用、锁定、只能企业登录等状态只在密码正确后提示；密码错误时统一提示，不能用来判断账号是否存在。
func TestLocalLoginRevealsAccountStateOnlyAfterThePasswordPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	const password = "Disclosure-Check-8261!"
	cases := []struct {
		name  string
		row   do.AdminUser
		state string
	}{
		{"disabled", do.AdminUser{Status: consts.StatusDisabled, LocalLoginEnabled: true}, "禁用"},
		{"locked", do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true, LockedUntil: gtime.New(time.Now().Add(time.Hour))}, "账号已被锁定"},
		{"enterprise only", do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: false}, "企业身份源"},
	}
	for _, tc := range cases {
		username := createLoginTestUser(t, password, tc.row)
		_, err := systemauth.Auth().Login(bizfixture.LoginContextFromIP(consts.DefaultTenantId), model.LoginInput{TenantID: consts.DefaultTenantId, Username: username, Password: "Wrong-Password-1!"})
		if err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
			t.Fatalf("%s: a wrong password must get the generic message, got %v", tc.name, err)
		}
		_, err = systemauth.Auth().Login(bizfixture.LoginContextFromIP(consts.DefaultTenantId), model.LoginInput{TenantID: consts.DefaultTenantId, Username: username, Password: password})
		if err == nil || !strings.Contains(err.Error(), tc.state) {
			t.Fatalf("%s: the correct password must explain the account state, got %v", tc.name, err)
		}
	}
}

// 只有凭据错误计入失败锁定；锁定期间被拒绝的尝试、账号状态或服务故障不计入，锁不会被一直续上。
func TestFailureLockCountsOnlyCredentialFailuresPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	tenantID := consts.DefaultTenantId
	username := fmt.Sprintf("lock_count_%d", snowflake.GenID())
	ip := "203.0.113.77"
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, ClientIP: ip})
	insert := func(txCtx context.Context, tx gdb.TX, message string, count int) error {
		for i := 0; i < count; i++ {
			if _, err := dao.SysLoginLog.Ctx(txCtx).TX(tx).Data(do.SysLoginLog{Id: snowflake.GenID(), TenantId: tenantID, Username: username, Ip: ip, Status: 2, Msg: message, LoginTime: gtime.Now()}).Insert(); err != nil {
				return err
			}
		}
		return nil
	}
	rollback := fmt.Errorf("rollback")
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		if err := insert(txCtx, tx, "auth.too_many_failures", 10); err != nil {
			return err
		}
		if err := insert(txCtx, tx, "auth.login_failed", 10); err != nil {
			return err
		}
		locked, err := systemauditlog.LoginFailureLockedTx(txCtx, tx, tenantID, username, ip, nil)
		if err != nil {
			return err
		}
		if locked {
			return fmt.Errorf("non-credential failures must not lock the account")
		}
		if err := insert(txCtx, tx, systemauditlog.LoginCredentialFailureKey, 10); err != nil {
			return err
		}
		if locked, err = systemauditlog.LoginFailureLockedTx(txCtx, tx, tenantID, username, ip, nil); err != nil || !locked {
			return fmt.Errorf("credential failures must lock, locked=%v err=%v", locked, err)
		}
		return rollback
	})
	if err != rollback {
		t.Fatal(err)
	}
}

// 企业 LDAP 登录先检查失败锁定再校验密码，锁定期间不能借响应判断密码对错；用户名大小写不同视为同一账号。
func TestEnterprisePasswordLoginChecksTheFailureLockFirstPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	tenantID := consts.DefaultTenantId
	username := fmt.Sprintf("ldap_lock_%d", snowflake.GenID())
	ctx := bizfixture.LoginContextFromIP(tenantID)
	ip := bizctx.ClientIP(ctx)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_login_log WHERE tenant_id=$1 AND username=$2", tenantID, username); err != nil {
			t.Errorf("cleanup login logs: %v", err)
		}
	})
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		for i := 0; i < 5; i++ {
			if _, err := dao.SysLoginLog.Ctx(txCtx).TX(tx).Data(do.SysLoginLog{Id: snowflake.GenID(), TenantId: tenantID, Username: username, Ip: ip, Status: 2, Msg: systemauditlog.IdentityLoginFailureKey, LoginTime: gtime.Now()}).Insert(); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	normalized, err := systemidentity.IdentityPasswordLoginGate(ctx, snowflake.GenID(), "  "+strings.ToUpper(username)+" ")
	if err == nil || !strings.Contains(err.Error(), "登录失败次数过多") {
		t.Fatalf("a locked enterprise account must be rejected before the directory is asked, got %v", err)
	}
	if normalized != username {
		t.Fatalf("enterprise usernames must be compared case-insensitively, got %q", normalized)
	}
}

// 企业身份登录的错误要告诉用户原因，不能变成“系统内部错误”。
func TestEnterpriseLoginErrorsAreClientErrors(t *testing.T) {
	for _, err := range []error{directory.ErrCredentials, directory.ErrUnavailable, directory.ErrIncomplete} {
		if _, message, ok := inputerror.ClientText(context.Background(), err); !ok || message != err.Error() {
			t.Fatalf("%v must be shown to the client, got %q %v", err, message, ok)
		}
	}
}

// bcrypt 只接受 72 字节以内的密码，超出时在校验阶段给出提示。
func TestPasswordPolicyRejectsPasswordsLongerThanBcryptAccepts(t *testing.T) {
	long := strings.Repeat("密", 24) + "Aa1!"
	if err := systemcredential.ValidatePasswordPolicy(long, systemcredential.PasswordPolicy{MinLength: 8}); err == nil {
		t.Fatal("a password longer than 72 bytes must be rejected by the policy")
	}
	if err := systemcredential.ValidatePasswordPolicy(strings.Repeat("a", 68)+"Aa1!", systemcredential.PasswordPolicy{MinLength: 8}); err != nil {
		t.Fatalf("a 72-byte password must be accepted, got %v", err)
	}
}
