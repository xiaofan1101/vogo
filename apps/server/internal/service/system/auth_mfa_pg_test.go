package system

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/accountmfa"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemauth "vogo/internal/service/system/auth"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

var recoveryCodePattern = regexp.MustCompile(`^[23456789ABCDEFGHJKMNPQRSTUVWXYZ]{4}-[23456789ABCDEFGHJKMNPQRSTUVWXYZ]{4}$`)

func requirePostgres(t *testing.T) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
}

func requireErrorCode(t *testing.T, err error, code int, step string) {
	t.Helper()
	if err == nil || gerror.Code(err).Code() != code {
		t.Fatalf("%s: want error code %d, got %v", step, code, err)
	}
}

// mfaTestAccount 是一个已提交的本地登录账号，以及它自己登录后的请求上下文。
type mfaTestAccount struct {
	tenantID, username, password string
	userID                       int64
	session                      context.Context
}

func newMfaTestAccount(t *testing.T, password string) mfaTestAccount {
	t.Helper()
	tenantID := consts.DefaultTenantId
	username := createLoginTestUser(t, password, do.AdminUser{Status: consts.StatusEnabled, LocalLoginEnabled: true})
	var userID int64
	if err := tenancy.Service().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		value, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantID, Username: username}).Fields("id").Value()
		userID = value.Int64()
		return err
	}); err != nil || userID == 0 {
		t.Fatalf("load test user id: %v", err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.auth_session_version WHERE tenant_id=$1 AND principal_type=$2 AND principal_id=$3", tenantID, systemsession.SessionPrincipalAdmin, userID); err != nil {
			t.Errorf("cleanup session version: %v", err)
		}
	})
	session := bizctx.WithValues(bizfixture.LoginContextFromIP(tenantID), bizctx.Values{UserID: userID, Username: username})
	return mfaTestAccount{tenantID: tenantID, username: username, password: password, userID: userID, session: session}
}

func (a mfaTestAccount) login(t *testing.T, client context.Context) *model.LoginOutput {
	t.Helper()
	out, err := systemauth.New().Login(client, model.LoginInput{TenantID: a.tenantID, Username: a.username, Password: a.password})
	if err != nil {
		t.Fatalf("password step: %v", err)
	}
	return out
}

func (a mfaTestAccount) state(t *testing.T) systemcredential.AccountMfaState {
	t.Helper()
	var state systemcredential.AccountMfaState
	if err := tenancy.Service().WithTenantContext(context.Background(), a.tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		state, err = systemcredential.LoadAccountMfaStateTx(ctx, tx, a.tenantID, a.userID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return state
}

func decodeMfaSecret(t *testing.T, encoded string) []byte {
	t.Helper()
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(encoded)
	if err != nil || len(secret) != 20 {
		t.Fatalf("setup must return a 20-byte base32 secret, got %d bytes, err=%v", len(secret), err)
	}
	return secret
}

// enableAccountMfa 走个人中心的绑定流程开启二次验证，返回密钥、恢复码和确认时用掉的时间步。
func enableAccountMfa(t *testing.T, account mfaTestAccount) ([]byte, []string, int64) {
	t.Helper()
	setup, err := systemuser.NewAccountMfaService().Setup(account.session)
	if err != nil {
		t.Fatal(err)
	}
	secret := decodeMfaSecret(t, setup.Secret)
	step := accountmfa.StepAt(time.Now())
	codes, err := systemuser.NewAccountMfaService().Enable(account.session, accountmfa.CodeAt(secret, step))
	if err != nil {
		t.Fatal(err)
	}
	return secret, codes, step
}

func loginLogCount(t *testing.T, tenantID, username, msg string) int {
	t.Helper()
	var count int
	if err := tenancy.Service().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		count, err = dao.SysLoginLog.Ctx(ctx).TX(tx).Where(do.SysLoginLog{TenantId: tenantID, Username: username, Msg: msg}).Count()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return count
}

// 绑定流程：先生成密钥、确认一次动态码才开启；恢复码只返回一次、库里只存哈希；关闭要密码加动态码或恢复码。
func TestAccountMfaEnableRequiresConfirmedCodePostgres(t *testing.T) {
	requirePostgres(t)
	account := newMfaTestAccount(t, "Mfa-Enable-5821!")
	status, err := systemuser.NewAccountMfaService().Status(account.session)
	if err != nil || status.Enabled || !status.Available {
		t.Fatalf("a new local account must be able to bind MFA, status=%+v err=%v", status, err)
	}

	setup, err := systemuser.NewAccountMfaService().Setup(account.session)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(setup.OtpauthURI, "otpauth://totp/") || !strings.Contains(setup.OtpauthURI, "secret="+setup.Secret) ||
		setup.Account != account.username+"@"+account.tenantID || setup.Issuer == "" {
		t.Fatalf("unexpected setup payload: issuer=%q account=%q", setup.Issuer, setup.Account)
	}
	secret := decodeMfaSecret(t, setup.Secret)
	pending := account.state(t)
	if pending.MfaSecret == "" || strings.Contains(pending.MfaSecret, setup.Secret) || pending.MfaEnabledAt != nil {
		t.Fatal("setup must store only the sealed secret and keep MFA off until a code is confirmed")
	}
	if out := account.login(t, bizfixture.LoginContextFromIP(account.tenantID)); out.MfaRequired || out.AccessToken == "" {
		t.Fatalf("an unconfirmed binding must not change sign-in, got %+v", out)
	}

	step := accountmfa.StepAt(time.Now())
	if _, err := systemuser.NewAccountMfaService().Enable(account.session, accountmfa.CodeAt(secret, step-5)); err == nil {
		t.Fatal("a code outside the time window must not enable MFA")
	}
	if account.state(t).Enabled() {
		t.Fatal("a rejected code must leave MFA off")
	}
	codes, err := systemuser.NewAccountMfaService().Enable(account.session, accountmfa.CodeAt(secret, step))
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != accountmfa.RecoveryCodeCount {
		t.Fatalf("want %d recovery codes, got %d", accountmfa.RecoveryCodeCount, len(codes))
	}
	stored := account.state(t).RecoveryHashes()
	for _, code := range codes {
		if !recoveryCodePattern.MatchString(code) {
			t.Fatalf("recovery code %q must be xxxx-xxxx without confusable characters", code)
		}
		for _, hash := range stored {
			if strings.Contains(hash, code) || strings.Contains(hash, strings.ReplaceAll(code, "-", "")) {
				t.Fatal("recovery codes must be stored only as hashes")
			}
		}
	}
	status, err = systemuser.NewAccountMfaService().Status(account.session)
	if err != nil || !status.Enabled || status.EnabledAt == nil || status.RecoveryCodesRemaining != len(codes) {
		t.Fatalf("status after enabling: %+v err=%v", status, err)
	}
	if _, err := systemuser.NewAccountMfaService().Setup(account.session); err == nil {
		t.Fatal("an enabled account must disable MFA before binding a new authenticator")
	}

	if _, err := systemuser.NewAccountMfaService().RegenerateRecoveryCodes(account.session, accountmfa.CodeAt(secret, step)); err == nil {
		t.Fatal("the code already used to enable MFA must not be accepted again")
	}
	renewed, err := systemuser.NewAccountMfaService().RegenerateRecoveryCodes(account.session, accountmfa.CodeAt(secret, step+1))
	if err != nil || len(renewed) != accountmfa.RecoveryCodeCount {
		t.Fatalf("regenerate recovery codes: %d codes, err=%v", len(renewed), err)
	}
	if err := systemuser.NewAccountMfaService().Disable(account.session, model.AccountMfaDisableInput{Password: "Wrong-Password-1!", Code: renewed[0]}); err == nil {
		t.Fatal("disabling MFA must require the current password")
	}
	if err := systemuser.NewAccountMfaService().Disable(account.session, model.AccountMfaDisableInput{Password: account.password, Code: codes[0]}); err == nil {
		t.Fatal("recovery codes replaced by regeneration must stop working")
	}
	if err := systemuser.NewAccountMfaService().Disable(account.session, model.AccountMfaDisableInput{Password: account.password, Code: renewed[0]}); err != nil {
		t.Fatalf("password plus a recovery code must disable MFA, got %v", err)
	}
	if cleared := account.state(t); cleared.MfaSecret != "" || cleared.MfaEnabledAt != nil || cleared.MfaLastUsedStep != 0 || len(cleared.RecoveryHashes()) != 0 {
		t.Fatal("disabling MFA must clear the secret, recovery codes and replay step")
	}
}

// 两步登录：密码正确只换到票据；没有票据、伪造票据被拒绝；动态码防重放；票据成功一次后作废；恢复码只能用一次。
func TestAdminLoginWithMfaTwoStepsPostgres(t *testing.T) {
	requirePostgres(t)
	account := newMfaTestAccount(t, "Mfa-Login-7140!")
	secret, codes, step := enableAccountMfa(t, account)

	client := bizfixture.LoginContextFromIP(account.tenantID)
	first := account.login(t, client)
	if !first.MfaRequired || first.MfaTicket == "" || first.AccessToken != "" {
		t.Fatalf("the password step must return only an MFA ticket, got %+v", first)
	}
	key := systemauth.LoginMfaTicketKey(first.MfaTicket)
	if strings.Contains(key, first.MfaTicket) {
		t.Fatal("the ticket must be stored under its hash")
	}
	stored, err := g.Redis().Do(client, "HGETALL", key)
	if err != nil || stored.IsNil() || strings.Contains(stored.String(), first.MfaTicket) {
		t.Fatalf("the ticket hash must be stored without the ticket itself, err=%v", err)
	}
	if ttl, err := g.Redis().Do(client, "TTL", key); err != nil || ttl.Int() <= 0 || ttl.Int() > int(systemauth.LoginMfaTicketTTL/time.Second) {
		t.Fatalf("the ticket must expire within %s, ttl=%v err=%v", systemauth.LoginMfaTicketTTL, ttl, err)
	}
	if loginLogCount(t, account.tenantID, account.username, systemauditlog.LoginMfaPendingKey) != 1 {
		t.Fatal("the password step must be recorded as pending MFA")
	}

	verify := func(ctx context.Context, ticket, code string) (*model.LoginOutput, error) {
		return systemauth.New().VerifyLoginMfa(ctx, model.LoginMfaInput{Ticket: ticket, Code: code})
	}
	_, err = verify(client, "", accountmfa.CodeAt(secret, step+1))
	requireErrorCode(t, err, consts.CodeMfaTicketInvalid, "missing ticket")
	forged := make([]byte, systemauth.LoginMfaTicketBytes)
	if _, err := rand.Read(forged); err != nil {
		t.Fatal(err)
	}
	_, err = verify(client, base64.RawURLEncoding.EncodeToString(forged), accountmfa.CodeAt(secret, step+1))
	requireErrorCode(t, err, consts.CodeMfaTicketInvalid, "forged ticket")
	_, err = verify(client, first.MfaTicket, accountmfa.CodeAt(secret, step))
	requireErrorCode(t, err, consts.CodePasswordWrong, "replayed enable code")
	out, err := verify(client, first.MfaTicket, accountmfa.CodeAt(secret, step+1))
	if err != nil || out.AccessToken == "" || out.MfaRequired {
		t.Fatalf("a fresh code must issue the token, out=%+v err=%v", out, err)
	}
	err = protection.VerifyOperatorCode(account.session, accountmfa.CodeAt(secret, step+1))
	requireErrorCode(t, err, consts.CodeParamInvalid, "operator cannot reuse login code")
	_, err = verify(client, first.MfaTicket, accountmfa.CodeAt(secret, step+1))
	requireErrorCode(t, err, consts.CodeMfaTicketInvalid, "reused ticket")

	second := account.login(t, bizfixture.LoginContextFromIP(account.tenantID))
	_, err = verify(client, second.MfaTicket, accountmfa.CodeAt(secret, step+1))
	requireErrorCode(t, err, consts.CodePasswordWrong, "replayed login code")
	if out, err := verify(client, second.MfaTicket, codes[0]); err != nil || out.AccessToken == "" {
		t.Fatalf("a recovery code must complete sign-in, err=%v", err)
	}
	if loginLogCount(t, account.tenantID, account.username, systemauth.LoginMfaRecoveryKey) != 1 {
		t.Fatal("signing in with a recovery code must be audited")
	}
	if remaining := len(account.state(t).RecoveryHashes()); remaining != len(codes)-1 {
		t.Fatalf("a used recovery code must be removed, %d left", remaining)
	}

	third := account.login(t, bizfixture.LoginContextFromIP(account.tenantID))
	_, err = verify(client, third.MfaTicket, codes[0])
	requireErrorCode(t, err, consts.CodePasswordWrong, "reused recovery code")
	typed := strings.ToLower(strings.ReplaceAll(codes[1], "-", ""))
	if _, err := verify(client, third.MfaTicket, typed); err != nil {
		t.Fatalf("recovery codes must ignore case and the hyphen, got %v", err)
	}
}

// 票据 5 分钟过期；同一张票据最多试 5 次，用完立即作废；第二步的错误计入账号 + IP 的登录失败锁定。
func TestAdminLoginMfaTicketExpiresAndLimitsAttemptsPostgres(t *testing.T) {
	requirePostgres(t)
	account := newMfaTestAccount(t, "Mfa-Limit-3967!")
	secret, _, step := enableAccountMfa(t, account)
	good := accountmfa.CodeAt(secret, step+1)
	wrong := accountmfa.CodeAt(secret, step-5)

	expiring := account.login(t, bizfixture.LoginContextFromIP(account.tenantID))
	if _, err := g.Redis().Do(context.Background(), "PEXPIRE", systemauth.LoginMfaTicketKey(expiring.MfaTicket), 1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	_, err := systemauth.New().VerifyLoginMfa(bizfixture.LoginContextFromIP(account.tenantID), model.LoginMfaInput{Ticket: expiring.MfaTicket, Code: good})
	requireErrorCode(t, err, consts.CodeMfaTicketInvalid, "expired ticket")

	maxFailures := systemconfig.New().RuntimeIntForTenant(context.Background(), account.tenantID, "security.login.maxFailedAttempts", 5)
	if maxFailures < 1 || maxFailures > systemauth.LoginMfaMaxAttempts {
		t.Fatalf("test requires 1 <= security.login.maxFailedAttempts <= %d, got %d", systemauth.LoginMfaMaxAttempts, maxFailures)
	}
	attacker := bizfixture.LoginContextFromIP(account.tenantID)
	ticket := account.login(t, attacker).MfaTicket
	for attempt := 1; attempt < systemauth.LoginMfaMaxAttempts; attempt++ {
		_, err := systemauth.New().VerifyLoginMfa(attacker, model.LoginMfaInput{Ticket: ticket, Code: wrong})
		if attempt < maxFailures {
			requireErrorCode(t, err, consts.CodePasswordWrong, fmt.Sprintf("wrong code %d", attempt))
		} else if err == nil {
			t.Fatalf("wrong code %d must be rejected", attempt)
		}
	}
	_, err = systemauth.New().VerifyLoginMfa(attacker, model.LoginMfaInput{Ticket: ticket, Code: wrong})
	if err == nil {
		t.Fatal("the last attempt with a wrong code must be rejected")
	}
	_, err = systemauth.New().VerifyLoginMfa(attacker, model.LoginMfaInput{Ticket: ticket, Code: good})
	requireErrorCode(t, err, consts.CodeMfaTicketInvalid, "ticket after the attempt limit")
	if count := loginLogCount(t, account.tenantID, account.username, systemauditlog.LoginMfaFailureKey); count < maxFailures {
		t.Fatalf("every wrong code must be logged as a failure, got %d", count)
	}
	if _, err := systemauth.New().Login(attacker, model.LoginInput{TenantID: account.tenantID, Username: account.username, Password: account.password}); err == nil || !strings.Contains(err.Error(), "登录失败次数过多") {
		t.Fatalf("wrong second-step codes must count toward the account + IP lock, got %v", err)
	}
	if out := account.login(t, bizfixture.LoginContextFromIP(account.tenantID)); !out.MfaRequired {
		t.Fatal("another IP must still reach the second step")
	}
}

// seedAccountMfaTx 直接写入一份已开启的二次验证（与绑定流程相同的加密和哈希），用于回滚事务里的测试。
func seedAccountMfaTx(ctx context.Context, tx gdb.TX, tenantID string, userID int64) error {
	_, sealed, err := systemcredential.NewMfaSecret(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	_, hashes, err := systemcredential.HashRecoveryCodes(ctx, systemcredential.AccountMfaState{Id: userID, TenantId: tenantID})
	if err != nil {
		return err
	}
	columns := dao.AdminUser.Columns()
	_, err = dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{TenantId: tenantID, Id: userID}).Data(g.Map{
		columns.MfaSecret: sealed, columns.MfaEnabledAt: gtime.Now(), columns.MfaLastUsedStep: 7, columns.MfaRecoveryCodes: systemcredential.RecoveryCodesJSON(hashes),
	}).Update()
	return err
}

func requireAdminMfaTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	return systemconfig.New().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{
		TenantId: tenantID, Key: systemconfig.AdminMfaRequiredKey, Value: "true", Name: "要求后台账号开启二次验证", Group: "security", Type: "boolean",
	})
}
