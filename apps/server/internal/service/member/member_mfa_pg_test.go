package member

import (
	"context"
	"encoding/base32"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/accountmfa"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/tenancy"
	"vogo/internal/library/token"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// memberTotpAt 用绑定时返回的密钥算出第 offset 个时间步之后的动态码（防重放要求每次用更新的时间步）。
func memberTotpAt(t *testing.T, secret string, offset int64) string {
	t.Helper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return accountmfa.CodeAt(raw, accountmfa.StepAt(time.Now())+offset)
}

// 会员开启二次验证后，密码登录不再直接签发令牌，而是返回第二步票据；错误的动态码不能完成登录，
// 恢复码可以完成登录且只能用一次；关闭二次验证要提交动态码，关闭后密码登录照常签发令牌。
func TestMemberMfaGuardsPasswordLoginPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	skipPortalLoginCaptcha(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("198.51.%d.%d", snowflake.GenID()%250, snowflake.GenID()/250%250)})
	const password = "Member-Mfa-Pass-1!"
	auth := registerPortalMemberForTest(t, ctx, password)

	setup, err := NewMemberAuthService().MfaSetup(ctx, auth)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewMemberAuthService().MfaEnable(ctx, auth, "000000"); err == nil || !hasErrorKey(err, "member_auth.mfa_code_invalid") {
		t.Fatalf("a wrong code must not turn the second factor on, got %v", err)
	}
	recovery, err := NewMemberAuthService().MfaEnable(ctx, auth, memberTotpAt(t, setup.Secret, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(recovery) != 10 {
		t.Fatalf("enabling must return 10 recovery codes, got %d", len(recovery))
	}
	login := func() (*model.MemberPortalLoginOutput, error) {
		return NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: consts.DefaultTenantId, Username: auth.Username, Password: password})
	}
	first, err := login()
	if err != nil {
		t.Fatal(err)
	}
	if !first.MfaRequired || first.MfaTicket == "" || first.AccessToken != "" {
		t.Fatalf("a member with the second factor on must get a ticket instead of a token, got %+v", first)
	}
	// 别的租户即使拿到合法票据和恢复码也不能登录，更不能消耗本人的验证次数。
	foreign := pgtest.NewTenant(t)
	host := strings.ReplaceAll(foreign, "_", "-") + ".member.example.test"
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET domain = $1 WHERE id = $2", host, foreign); err != nil {
		t.Fatal(err)
	}
	foreignCtx := bizctx.WithValues(ctx, bizctx.Values{Host: host})
	for range memberMfaMaxAttempts {
		if _, err := NewMemberAuthService().VerifyMfaLogin(foreignCtx, model.MemberMfaVerifyInput{Ticket: first.MfaTicket, Code: recovery[0]}); !hasErrorKey(err, "member_auth.mfa_ticket_invalid") {
			t.Fatalf("a ticket must be confined to its issuing tenant, got %v", err)
		}
	}
	verify := func(ticket, code string) (*model.MemberAuthResult, error) {
		return NewMemberAuthService().VerifyMfaLogin(ctx, model.MemberMfaVerifyInput{Ticket: ticket, Code: code})
	}
	if _, err := verify(first.MfaTicket, "123456"); err == nil || !hasErrorKey(err, "member_auth.mfa_code_invalid") {
		t.Fatalf("a wrong code must not complete the login, got %v", err)
	}
	done, err := verify(first.MfaTicket, recovery[0])
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "authenticated" || done.AccessToken == "" {
		t.Fatalf("a recovery code must complete the login, got %+v", done)
	}
	if _, err := verify(first.MfaTicket, recovery[1]); err == nil || !hasErrorKey(err, "member_auth.mfa_ticket_invalid") {
		t.Fatalf("a used ticket must not be accepted again, got %v", err)
	}
	second, err := login()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verify(second.MfaTicket, recovery[0]); err == nil || !hasErrorKey(err, "member_auth.mfa_code_invalid") {
		t.Fatalf("a used recovery code must not work twice, got %v", err)
	}
	session := portalSessionFromToken(t, ctx, done.AccessToken)
	if err := NewMemberAuthService().MfaDisable(ctx, session, memberTotpAt(t, setup.Secret, 1)); err != nil {
		t.Fatal(err)
	}
	third, err := login()
	if err != nil {
		t.Fatal(err)
	}
	if third.MfaRequired || third.AccessToken == "" {
		t.Fatalf("after turning the second factor off the password must sign in directly, got %+v", third)
	}
}

// 开了二次验证的会员本人注销后，只过第一步（密码）不能把账号恢复回来：第二步动态码错误时账号仍是注销状态，
// 第二步通过后才恢复并签发会话。
func TestSelfDeletedMemberWithMfaIsRestoredOnlyAfterTheSecondStepPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	skipPortalLoginCaptcha(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("198.51.%d.%d", snowflake.GenID()%250, snowflake.GenID()/250%250)})
	const password = "Member-Mfa-Restore-1!"
	auth := registerPortalMemberForTest(t, ctx, password)
	setup, err := NewMemberAuthService().MfaSetup(ctx, auth)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := NewMemberAuthService().MfaEnable(ctx, auth, memberTotpAt(t, setup.Secret, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		return deleteOwnAccount(ctx, tx, memberDeletionFixture{auth: auth, member: entity.TenantMember{Id: auth.MemberId, Username: auth.Username}})
	}); err != nil {
		t.Fatal(err)
	}
	assertDeleted := func(want bool) {
		t.Helper()
		if err := tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
			count, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: auth.TenantId, Id: auth.MemberId}).WhereNotNull("deleted_at").Count()
			if err != nil {
				return err
			}
			if (count == 1) != want {
				return fmt.Errorf("expected deleted=%t, got %d deleted rows", want, count)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	// 两个浏览器都过第一步，再持不同有效恢复码同时完成。只能有一个恢复会话。
	var tickets [2]string
	for i := range tickets {
		first, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: auth.TenantId, Username: auth.Username, Password: password})
		if err != nil {
			t.Fatal(err)
		}
		if !first.MfaRequired || first.Restored || first.AccessToken != "" {
			t.Fatal("the first step must not restore the account or create a session")
		}
		tickets[i] = first.MfaTicket
		assertDeleted(true)
	}
	if _, err := NewMemberAuthService().VerifyMfaLogin(ctx, model.MemberMfaVerifyInput{Ticket: tickets[0], Code: "invalid"}); !hasErrorKey(err, "member_auth.mfa_code_invalid") {
		t.Fatalf("wrong code accepted: %v", err)
	}
	assertDeleted(true)
	type attempt struct {
		result *model.MemberAuthResult
		err    error
	}
	start := make(chan struct{})
	results := make(chan attempt, len(tickets))
	for i, ticket := range tickets {
		go func() {
			<-start
			result, err := NewMemberAuthService().VerifyMfaLogin(ctx, model.MemberMfaVerifyInput{Ticket: ticket, Code: recovery[i]})
			results <- attempt{result, err}
		}()
	}
	close(start)
	winners := 0
	for range tickets {
		done := <-results
		if done.err == nil {
			if done.result.Status != "authenticated" || !done.result.Restored || done.result.MemberID != auth.MemberId {
				t.Error("the winning ticket must restore the original member")
			}
			winners++
			if err := NewMemberAuthService().Logout(ctx, portalSessionFromToken(t, ctx, done.result.AccessToken)); err != nil {
				t.Error(err)
			}
		} else if !hasErrorKey(done.err, "member_auth.mfa_ticket_invalid") {
			t.Errorf("expected stale restoration ticket, got %v", done.err)
		}
	}
	if winners != 1 {
		t.Fatalf("expected one restoration, got %d", winners)
	}
	assertDeleted(false)
}

func portalSessionFromToken(t *testing.T, ctx context.Context, accessToken string) model.MemberPortalAuthenticatedInput {
	t.Helper()
	claims, err := token.ParseMemberAccessToken(ctx, accessToken)
	if err != nil {
		t.Fatal(err)
	}
	return model.MemberPortalAuthenticatedInput{TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username, SessionId: claims.SessionId, SessionVersion: claims.SessionVersion}
}

// 短信、第三方、扫码登录确认身份后同样经过二次验证；商家重置会员二次验证后不再要求。
func TestMemberMfaGuardsOtherLoginMethodsAndCanBeResetPostgres(t *testing.T) {
	available := envelope.UseProbeKeyForTest(t)
	bizfixture.WithMfaOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("198.51.%d.%d", snowflake.GenID()%250, snowflake.GenID()/250%250)})
		username := fmt.Sprintf("mfa_sms_%d", snowflake.GenID())
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: "Member-Mfa-Sms-2!", Status: consts.StatusEnabled}); err != nil {
			return err
		}
		var member entity.TenantMember
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Scan(&member); err != nil {
			return err
		}
		_, sealed, err := systemcredential.NewMfaSecret(ctx, systemcredential.MemberMfaTenant(consts.DefaultTenantId), member.Id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE tenant_member SET mfa_secret=$1, mfa_enabled_at=now() WHERE tenant_id=$2 AND id=$3`, sealed, consts.DefaultTenantId, member.Id); err != nil {
			return err
		}
		if err := enableTestMemberSMSTx(ctx, tx, true); err != nil {
			return err
		}
		phone, _, err := attachTestLoginPhoneTx(ctx, tx, member.Id)
		if err != nil {
			return err
		}
		begin := func() (*model.MemberAuthResult, error) {
			version, err := systemsession.EnsureMemberSessionVersionTx(ctx, tx, consts.DefaultTenantId, member.Id)
			if err != nil {
				return nil, err
			}
			return beginMemberLogin(ctx, consts.DefaultTenantId, member, version, memberSessionSource{Method: "sms", IdentityID: phone.Id, IdentityVersion: phone.SecurityVersion, SourceVersion: 1}, false)
		}
		pending, err := begin()
		if err != nil {
			return err
		}
		if pending.Status != "mfa_required" || pending.MfaTicket == "" || pending.AccessToken != "" {
			return fmt.Errorf("an SMS login must stop at the second factor, got %+v", pending)
		}
		available(false)
		if err := NewMemberService().ResetMfa(ctx, member.Id, f.OperatorCode); err == nil {
			return fmt.Errorf("unavailable master key allowed member MFA reset")
		}
		if pending, err := begin(); err != nil || pending.Status != "mfa_required" {
			return fmt.Errorf("failed reset lost factor: %v", err)
		}
		available(true)
		if err := NewMemberService().ResetMfa(ctx, member.Id, f.OperatorCode); err != nil {
			return err
		}
		direct, err := begin()
		if err != nil {
			return err
		}
		if direct.Status != "authenticated" || direct.AccessToken == "" {
			return fmt.Errorf("after a reset the member must sign in without the second factor, got %+v", direct)
		}
		message, err := tx.GetValue(`SELECT message FROM tenant_member_login_log WHERE tenant_id=$1 AND member_id=$2 ORDER BY created_at DESC, id DESC LIMIT 1`, consts.DefaultTenantId, member.Id)
		if err != nil || message.String() != "member.login_succeeded_sms" {
			return fmt.Errorf("the SMS login must be recorded, got %q %v", message.String(), err)
		}
		return nil
	})
}
