package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/library/token"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 租户在维护中时会员门户只能看、不能改：改资料、注册（含第三方、扫码登录完成时顺带的注册）按 tenancy.tenant_in_maintenance
// 拒绝，登录、读资料照常，会员中心读到维护状态显示提示条；别的租户不受影响。写请求由中间件按路由在业务上下文里标出。
func TestMemberPortalIsReadOnlyWhileTheTenantIsInMaintenancePostgres(t *testing.T) {
	tenantID, otherTenant := pgtest.NewTenant(t), pgtest.NewTenant(t)
	t.Cleanup(func() {
		for _, query := range []string{"DELETE FROM shared.tenant_member_login_log WHERE tenant_id=$1", "DELETE FROM shared.tenant_member WHERE tenant_id=$1",
			"DELETE FROM public.tenant_maintenance WHERE tenant_id=$1"} {
			for _, tenant := range []string{tenantID, otherTenant} {
				if _, err := g.DB().Exec(context.Background(), query, tenant); err != nil {
					t.Errorf("cleanup: %v", err)
				}
			}
		}
	})
	read := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.18.%d.%d", snowflake.GenID()%250, snowflake.GenID()/7%250)})
	write := bizctx.WithValues(read, bizctx.Values{WriteRequest: true})
	password := "Tenant-Restore-9274!"
	sessions := map[string]model.MemberPortalAuthenticatedInput{}
	for _, tenant := range []string{tenantID, otherTenant} {
		username := fmt.Sprintf("restoring_%d", snowflake.GenID())
		admin := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: snowflake.GenID()})
		if err := NewMemberService().Create(admin, &model.MemberCreateInput{Username: username, Password: password, Status: consts.StatusEnabled}); err != nil {
			t.Fatal(err)
		}
		session, err := NewMemberService().PortalLogin(read, &model.MemberPortalLoginInput{TenantId: tenant, Username: username, Password: password})
		if err != nil {
			t.Fatal(err)
		}
		claims, err := token.ParseMemberAccessToken(read, session.AccessToken)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = g.Redis().Del(context.Background(), membersessions.Key(claims.TenantId, claims.MemberId, claims.SessionId))
		})
		sessions[tenant] = model.MemberPortalAuthenticatedInput{TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username,
			SessionId: claims.SessionId, SessionVersion: claims.SessionVersion}
	}
	// 本人注销的账号再次登录会写回会员资料，不能走普通登录在维护期间的只读例外。
	deletedName := fmt.Sprintf("deleted_%d", snowflake.GenID())
	admin := bizctx.WithValues(write, bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := NewMemberService().Create(admin, &model.MemberCreateInput{Username: deletedName, Password: password, Status: consts.StatusEnabled}); err != nil {
		t.Fatal(err)
	}
	deleted := do.TenantMember{TenantId: tenantID, Username: deletedName}
	if err := tenancy.WithTenantContext(write, tenantID, func(ctx context.Context, tx gdb.TX) error {
		id, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(deleted).Value("id")
		if err != nil {
			return err
		}
		return softDeleteMemberTx(ctx, tx, tenantID, id.Int64(), 0)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(read, `INSERT INTO public.tenant_maintenance (tenant_id, started_by_name) VALUES ($1, 'admin')`, tenantID); err != nil {
		t.Fatal(err)
	}
	expectRestoring := func(name string, err error) {
		t.Helper()
		if message, _ := inputerror.Message(err); message.Key != "tenancy.tenant_in_maintenance" {
			t.Fatalf("%s must be rejected while the tenant is in maintenance, got %v", name, err)
		}
	}
	auth := sessions[tenantID]
	_, err := NewMemberService().PortalLogin(read, &model.MemberPortalLoginInput{TenantId: tenantID, Username: deletedName, Password: password})
	expectRestoring("restoring a self-deleted account", err)
	if err := tenancy.WithTenantContext(read, tenantID, func(ctx context.Context, tx gdb.TX) error {
		count, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(deleted).WhereNotNull("deleted_at").Count()
		if err == nil && count != 1 {
			t.Error("the member must remain deleted")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	expectRestoring("updating the profile", NewMemberService().PortalUpdateProfile(write, &model.MemberPortalUpdateProfileInput{MemberPortalAuthenticatedInput: auth, Nickname: "恢复中"}))
	expectRestoring("registering", NewMemberService().PortalRegister(write, agreedPortalRegisterInput(t, read, model.MemberPortalRegisterInput{TenantId: tenantID,
		Username: fmt.Sprintf("restoring_new_%d", snowflake.GenID()), Password: password})))
	expectRestoring("a registration finished by a third-party or QR login", tenancy.WithTenantContext(read, tenantID, func(ctx context.Context, tx gdb.TX) error {
		_, err := memberCreatePasswordlessTx(ctx, tx, tenantID, "第三方注册", "", memberLegalAcceptance{})
		return err
	}))
	profile, err := NewMemberService().PortalProfile(read, &model.MemberPortalProfileInput{TenantId: auth.TenantId, MemberId: auth.MemberId, Username: auth.Username,
		SessionId: auth.SessionId, SessionVersion: auth.SessionVersion})
	if err != nil || !profile.TenantInMaintenance {
		t.Fatalf("a logged-in member must still read the profile and see the maintenance, got %+v err=%v", profile, err)
	}
	if _, err := NewMemberService().PortalLogin(read, &model.MemberPortalLoginInput{TenantId: tenantID, Username: auth.Username, Password: password}); err != nil {
		t.Fatalf("logging in must go on while the tenant is in maintenance: %v", err)
	}
	other := sessions[otherTenant]
	if err := NewMemberService().PortalUpdateProfile(write, &model.MemberPortalUpdateProfileInput{MemberPortalAuthenticatedInput: other, Nickname: "别的租户"}); err != nil {
		t.Fatalf("another tenant's members must not be affected: %v", err)
	}
}
