package member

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

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	"vogo/internal/service/passwordreset"
	systemconfig "vogo/internal/service/system/config"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestMemberLoginEnforcesSecurityRequirementsPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	skipPortalLoginCaptcha(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("203.0.113.%d", snowflake.GenID()%240)})
	const password = "Member-Gate-Pass-326!"
	first := registerPortalMemberForTest(t, ctx, password)
	set := func(data do.TenantMember) {
		t.Helper()
		if err := tenancy.Service().WithTenantContext(ctx, first.TenantId, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: first.TenantId, Id: first.MemberId}).Data(data).Update()
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	login := func() (*model.MemberPortalLoginOutput, error) {
		return NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: first.TenantId, Username: first.Username, Password: password})
	}
	set(do.TenantMember{PasswordChangeRequestId: snowflake.GenID()})
	const page = "/api/v1/member/checkin"
	if _, _, _, err := NewMemberService().AccessRequirements(ctx, first, page); err != nil {
		t.Fatalf("earlier session affected: %v", err)
	}
	result, err := login()
	if err != nil {
		t.Fatal(err)
	}
	next := portalSessionFromToken(t, ctx, result.AccessToken)
	check := func(a model.MemberPortalAuthenticatedInput, path string, pw, mfa, ok bool) {
		t.Helper()
		_, p, m, e := NewMemberService().AccessRequirements(ctx, a, path)
		if (e == nil) != ok || p != pw || m != mfa {
			t.Fatalf("path %s password=%v mfa=%v error=%v", path, p, m, e)
		}
	}
	check(next, page, true, false, false)
	set(do.TenantMember{MfaRequired: true})
	check(next, "/api/v1/member/profile", true, true, true)
	check(next, "/api/v1/member/mfa/setup", true, true, false)
	check(next, "/api/v1/member/password/change", true, true, true)
	set(do.TenantMember{PasswordChangeRequestId: 0})
	check(next, "/api/v1/member/mfa/setup", false, true, true)
	check(next, page, false, true, false)
	set(do.TenantMember{MfaRequired: false})
	check(next, page, false, false, true)
	devices, err := MemberDevices(ctx, first.TenantId, first.MemberId, "")
	if err != nil || len(devices) != 2 {
		t.Fatalf("device count = %d, error=%v", len(devices), err)
	}
	if _, err = MemberDevices(ctx, first.TenantId, first.MemberId, devices[0].Key); err != nil {
		t.Fatal(err)
	}
	valid := 0
	var remaining model.MemberPortalAuthenticatedInput
	for _, a := range []model.MemberPortalAuthenticatedInput{first, next} {
		if _, _, _, err = NewMemberService().AccessRequirements(ctx, a, page); err == nil {
			valid++
			remaining = a
		}
	}
	if valid != 1 {
		t.Fatalf("%d sessions after ending one device", valid)
	}
	if err := NewMemberAuthService().Logout(ctx, remaining); err != nil {
		t.Fatal(err)
	}
	if count, err := g.Redis().Do(ctx, "ZCARD", membersessions.DeviceIndex(first.TenantId, first.MemberId)); err != nil || count.Int() != 0 {
		t.Fatalf("signed out devices remained indexed, count=%v, err=%v", count, err)
	}
	result, err = login()
	if err != nil {
		t.Fatal(err)
	}
	another := portalSessionFromToken(t, ctx, result.AccessToken)
	membersessions.Cleanup(ctx, first.TenantId, first.MemberId)
	if count, err := g.Redis().Do(ctx, "ZCARD", membersessions.DeviceIndex(first.TenantId, first.MemberId)); err != nil || count.Int() != 0 {
		t.Fatalf("all-device cleanup retained stale devices, count=%v, err=%v", count, err)
	}
	check(another, page, false, false, false)
	set(do.TenantMember{LockedUntil: gtime.New(time.Now().Add(time.Hour))})
	if _, err = login(); err == nil {
		t.Fatal("locked login should be denied")
	}
	set(do.TenantMember{LockedUntil: gtime.Now(), ValidUntil: gtime.New(time.Now().Add(-time.Minute))})
	if _, err = login(); err == nil {
		t.Fatal("expired login should be denied")
	}
}

func TestMemberActivationUsesInvitationOncePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = memberResetContext(ctx)
		const email = "activation@example.com"
		tenant := consts.DefaultTenantId
		id, name, err := createMemberResetFixture(ctx, tx, memberResetFixture{status: 1, localLogin: true, email: email})
		if err != nil {
			return err
		}
		code, err := passwordreset.Issue(ctx, passwordreset.Invitation(tenant, id, email, true), id)
		if err != nil {
			return err
		}
		in := model.MemberPasswordResetInput{TenantID: tenant, Channel: "email", Username: name, Code: code, NewPassword: "Member-Invited-Pass-821!"}
		if NewMemberService().ResetPasswordByCode(ctx, in) == nil {
			t.Fatal("invitation used for ordinary recovery")
		}
		in.Invitation = true
		if err = NewMemberService().ResetPasswordByCode(ctx, in); err != nil {
			return err
		}
		if NewMemberService().ResetPasswordByCode(ctx, in) == nil {
			t.Fatal("invitation reused")
		}
		verified, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: id}).Fields("email_verified_at").Value()
		if err != nil || verified.IsEmpty() {
			t.Fatalf("email not verified: %v", err)
		}
		return nil
	})
}

func TestAccessRequirementsLogsSessionReadFailurePostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	a := model.MemberPortalAuthenticatedInput{TenantId: consts.DefaultTenantId, MemberId: snowflake.GenID(), Username: "session-read", SessionId: "private-session-id", SessionVersion: 1}
	logs := captureLogs(t)
	checkExpired := func() {
		t.Helper()
		checked, _, _, err := NewMemberService().AccessRequirements(ctx, a, "/api/v1/member/profile")
		if !hasErrorKey(err, "member.session_expired") || checked.Value(portalSessionKey{}) != nil {
			t.Fatalf("expected an expired session without a cached check, got %v", err)
		}
		if NewMemberService().matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
			t.Fatal("session match accepted an unreadable session")
		}
	}
	checkExpired()
	if strings.Contains(strings.Join(logs(), "\n"), "读取会员会话失败") {
		t.Fatal("a missing session should not log a Redis error")
	}

	// 用错误类型的键让 Redis GET 返回 WRONGTYPE，和正常过期区分开。
	key := membersessions.Key(a.TenantId, a.MemberId, a.SessionId)
	if _, err := g.Redis().Do(ctx, "LPUSH", key, "invalid"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.Redis().Do(ctx, "DEL", key); err != nil {
			t.Error(err)
		}
	})
	checkExpired()
	logged := strings.Join(logs(), "\n")
	if strings.Count(logged, "读取会员会话失败") != 2 || !strings.Contains(logged, "WRONGTYPE") {
		t.Fatal("both session checks must log the Redis failure with its cause")
	}
	if strings.Contains(logged, a.SessionId) {
		t.Fatal("session ID leaked into the warning")
	}
}

func TestRequestSessionReusePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis")
	}
	skipPortalLoginCaptcha(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("203.0.113.%d", snowflake.GenID()%240)})
	a := registerPortalMemberForTest(t, ctx, "Member-Reuse-123!")
	const path = "/api/v1/member/profile"
	req, _, _, err := NewMemberService().AccessRequirements(ctx, a, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := membersessions.Remove(ctx, a.TenantId, a.MemberId, a.SessionId); err != nil {
		t.Fatal(err)
	}
	if !NewMemberService().matchPortalMemberSession(req, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
		t.Fatal("same request did not reuse the validated session")
	}
	if NewMemberService().matchPortalMemberSession(req, a.TenantId, a.MemberId, a.SessionId+"x", a.SessionVersion) ||
		NewMemberService().matchPortalMemberSession(req, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion+1) ||
		NewMemberService().matchPortalMemberSession(req, a.TenantId, a.MemberId+1, a.SessionId, a.SessionVersion) ||
		NewMemberService().matchPortalMemberSession(req, "other", a.MemberId, a.SessionId, a.SessionVersion) {
		t.Fatal("reused a different session")
	}
	if _, _, _, err = NewMemberService().AccessRequirements(ctx, a, path); err == nil {
		t.Fatal("revoked session accepted on next request")
	}
	b := registerPortalMemberForTest(t, ctx, "Member-Reuse-123!")
	if err = tenancy.Service().WithTenantContext(ctx, b.TenantId, func(ctx context.Context, tx gdb.TX) error {
		return systemsession.BumpMemberSessionVersionTx(ctx, tx, b.TenantId, b.MemberId)
	}); err != nil {
		t.Fatal(err)
	}
	denied, _, _, err := NewMemberService().AccessRequirements(ctx, b, path)
	if err == nil || denied.Value(portalSessionKey{}) != nil {
		t.Fatal("revoked session version was accepted or cached")
	}
}

func TestAccessPolicyMatchesRuntimeConfigPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		id, name, err := createMemberResetFixture(ctx, tx, memberResetFixture{status: 1, localLogin: true})
		if err != nil {
			return err
		}
		version, err := systemsession.EnsureMemberSessionVersionTx(ctx, tx, tenant, id)
		if err != nil {
			return err
		}
		a := model.MemberPortalAuthenticatedInput{TenantId: tenant, MemberId: id, Username: name, SessionId: "policy-test", SessionVersion: version}
		const key = systemconfig.MemberMfaRequiredKey
		for _, status := range []int{-1, 0, 1} {
			if _, err := dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{TenantId: tenant, Key: key}).Delete(); err != nil {
				return err
			}
			if status >= 0 {
				if _, err := dao.SysConfig.Ctx(ctx).TX(tx).Data(do.SysConfig{Id: snowflake.GenID(), TenantId: tenant, Key: key, Name: key, Value: "on", Status: status}).Insert(); err != nil {
					return err
				}
			}
			got, err := portalAccessTx(ctx, tx, a)
			if err != nil {
				return err
			}
			value, _, err := systemconfig.New().RuntimeValueForTenantTx(ctx, tx, tenant, key)
			if err != nil {
				return err
			}
			if got.tenantRequiresMfa() != systemconfig.ParseRuntimeBool(value, false) || got.tenantRequiresMfa() != (status == 1) {
				return fmt.Errorf("MFA mismatch for status %d", status)
			}
		}
		return nil
	})
}
