package member

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/accountmfa"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 延迟送达的撤销通知既要拒绝撤销前的登录票据和会话，又要保留撤销后重新授权的登录。
func TestMemberDelayedRevocationUsesUpstreamAuthorizationTimePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	for _, tc := range []struct {
		name             string
		renewed, pending bool
	}{
		{name: "prior session"},
		{name: "newer authorization", renewed: true},
		{name: "prior ticket alongside newer authorization", pending: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				const tenant = consts.DefaultTenantId
				ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("oauth-delay-%d", f.Actor)})
				p, err := memberAuthTestProvider(ctx, tx, "alipay")
				if err != nil {
					return err
				}
				m, _, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
				if err != nil {
					return err
				}
				defer membersessions.Cleanup(ctx, tenant, m.Id)
				external := memberoauth.Identity{Subject: fmt.Sprint(m.Id)}
				event := memberUpstreamEvent{ID: fmt.Sprint(f.Actor), Subject: external.Subject, Kind: "consent-revoked", At: time.Now().Truncate(time.Second).Add(-time.Minute)}
				previous := event.At.Add(-time.Minute)
				if tc.pending {
					// 已有更新的授权，旧票据必须按它自己的授权时间判断，不能只依赖身份版本。
					previous = event.At.Add(30 * time.Second)
				}
				identity, err := memberAttachExternalTx(ctx, tx, tenant, m, p, external, gtime.New(previous))
				if err != nil {
					return err
				}
				key, err := deleteMemberWithMfaTx(ctx, tx, m.Id)
				if err != nil {
					return err
				}
				started := event.At.Add(-30 * time.Second)
				if tc.renewed {
					started = event.At.Add(30 * time.Second)
				}
				first, err := webLoginWithExternalAtTx(t, ctx, tx, p, external, started)
				if err != nil {
					return err
				}
				before, err := memberIdentityRowTx(ctx, tx, identity.Id)
				if err != nil || before.LastAuthenticatedAt == nil || before.LastAuthenticatedAt.Unix() != previous.Unix() {
					return fmt.Errorf("first step changed the authenticated time: %v", err)
				}
				if tc.pending {
					if first.Status != "mfa_required" || first.MfaTicket == "" {
						return fmt.Errorf("missing second-factor challenge")
					}
					defer func() { _, _ = g.Redis().Del(ctx, memberMfaTicketKey(tenant, first.MfaTicket)) }()
					if err := NewMemberAuthService().applyUpstreamEvent(ctx, p.Config, tenant, event); err != nil {
						return err
					}
					if _, err := NewMemberAuthService().VerifyMfaLogin(ctx, model.MemberMfaVerifyInput{Ticket: first.MfaTicket, Code: accountmfa.CodeAt(key, accountmfa.StepAt(time.Now()))}); !hasErrorKey(err, "member_auth.mfa_ticket_invalid") {
						return fmt.Errorf("revocation must invalidate the old ticket: %v", err)
					}
					checkRestoreState(t, ctx, tx, m.Id, false, 0)
					return nil
				}
				result := completeRestoringMfa(t, ctx, tx, m.Id, first, key, 0)
				auth := portalSessionFromToken(t, ctx, result.AccessToken)
				if err := NewMemberAuthService().applyUpstreamEvent(ctx, p.Config, tenant, event); err != nil {
					return err
				}
				after, err := memberIdentityRowTx(ctx, tx, identity.Id)
				if err != nil {
					return err
				}
				wantVersion := identity.SecurityVersion
				if !tc.renewed {
					wantVersion++
				}
				if after.SecurityVersion != wantVersion {
					t.Errorf("identity version %d, want %d", after.SecurityVersion, wantVersion)
				}
				if got := NewMemberService().matchPortalMemberSession(ctx, tenant, m.Id, auth.SessionId, auth.SessionVersion); got != tc.renewed {
					t.Errorf("session usable=%t, want %t", got, tc.renewed)
				}
				return nil
			})
		})
	}
}

// 同一身份并行授权，较早开始的流程晚完成。最新授权不能倒退，也不能让更早的会话跨过撤销时间。
func TestMemberOutOfOrderSocialLoginsPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		const tenant = consts.DefaultTenantId
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("oauth-order-%d", f.Actor)})
		p, err := appleTestProviderTx(ctx, tx, fmt.Sprintf("TEAM%d", f.Actor), "com.example.ordered")
		if err != nil {
			return err
		}
		m, _, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		defer membersessions.Cleanup(ctx, tenant, m.Id)
		external := memberoauth.Identity{Subject: fmt.Sprint(m.Id), RevokeToken: "apple-fixture"}
		event := memberUpstreamEvent{ID: fmt.Sprint(f.Actor), Subject: external.Subject, Kind: "consent-revoked", At: time.Now().Truncate(time.Second).Add(-time.Minute)}
		identity, err := memberAttachExternalTx(ctx, tx, tenant, m, p, external, gtime.New(event.At.Add(-time.Minute)))
		if err != nil {
			return err
		}
		recent := event.At.Add(30 * time.Second)
		var sessions []model.MemberPortalAuthenticatedInput
		for _, started := range []time.Time{recent, event.At.Add(-30 * time.Second)} {
			result, err := webLoginWithExternalAtTx(t, ctx, tx, p, external, started)
			if err != nil {
				return err
			}
			sessions = append(sessions, portalSessionFromToken(t, ctx, result.AccessToken))
		}
		if err := NewMemberAuthService().applyUpstreamEvent(ctx, p.Config, tenant, event); err != nil {
			return err
		}
		after, err := memberIdentityRowTx(ctx, tx, identity.Id)
		if err != nil {
			return err
		}
		if after.LastAuthenticatedAt == nil || after.LastAuthenticatedAt.Unix() != recent.Unix() || after.SecurityVersion != identity.SecurityVersion {
			t.Error("older completion or delayed revocation changed the newer authorization")
		}
		for i, auth := range sessions {
			if got := NewMemberService().matchPortalMemberSession(ctx, tenant, m.Id, auth.SessionId, auth.SessionVersion); got != (i == 0) {
				t.Errorf("session %d usable=%t, only the newer authorization must survive", i, got)
			}
		}
		return nil
	})
}

// 平台与普通租户使用不同的认证锁。平台停用公共应用的事务尚未提交时，普通租户的恢复请求必须等待并复查停用结果。
func TestMemberRestoreWaitsForSharedAppDisablePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	tenant := pgtest.NewTenant(t)
	host := fmt.Sprintf("shared-%d.example.test", snowflake.GenID())
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, Host: host, ClientIP: host})
	platform := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1})
	svc := NewMemberAuthService()
	app := model.MemberAuthConfigCreateInput{Provider: "github", Name: "shared github", ClientID: host, ClientSecret: "fixture-secret", Status: 1}
	appID, err := svc.ConfigCreate(platform, app, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pgmodel.RequireOne(pgmodel.Public(platform, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: appID}).Delete()); err != nil {
			t.Error(err)
		}
	})
	if err := svc.GrantApp(platform, appID, tenant, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pgmodel.RequireOne(pgmodel.Public(platform, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{TenantId: tenant, AppId: appID}).Delete()); err != nil {
			t.Error(err)
		}
	})
	var memberID int64
	var key []byte
	var first *model.MemberAuthResult
	if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenant}).Data(do.Tenant{Domain: host}).Update()); err != nil {
			return err
		}
		providerID := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthProvider{
			Id: providerID, TenantId: tenant, Provider: app.Provider, Mode: "platform", PlatformAppId: appID, ClientId: app.ClientID,
			Status: 1, Version: 1, SecurityVersion: 1, IsPrimary: true,
		}).Insert()); err != nil {
			return err
		}
		p, err := memberProviderTx(ctx, tx, tenant, providerID, true, false)
		if err != nil {
			return err
		}
		m, err := memberCreatePasswordlessTx(ctx, tx, tenant, "shared", "", memberLegalAcceptance{})
		if err != nil {
			return err
		}
		memberID = m.Id
		external := memberoauth.Identity{Subject: fmt.Sprint(m.Id)}
		if _, err = memberAttachExternalTx(ctx, tx, tenant, m, p, external, gtime.Now()); err != nil {
			return err
		}
		if key, err = deleteMemberWithMfaTx(ctx, tx, m.Id); err != nil {
			return err
		}
		first, err = webLoginWithExternalTx(t, ctx, tx, p, external)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	defer membersessions.Cleanup(ctx, tenant, memberID)
	if first.Status != "mfa_required" || first.Restored {
		t.Fatal("first step must wait for MFA")
	}
	input := model.MemberMfaVerifyInput{Ticket: first.MfaTicket, Code: accountmfa.CodeAt(key, accountmfa.StepAt(time.Now()))}
	defer func() { _, _ = g.Redis().Del(ctx, memberMfaTicketKey(tenant, input.Ticket)) }()
	restoreErr, err := pgtest.ContendWithHeldLocks(platform, func(ctx context.Context, tx gdb.TX) error {
		app.Version, app.Status = 1, 2
		_, err := svc.ConfigUpdate(ctx, model.MemberAuthConfigUpdateInput{ID: appID, MemberAuthConfigCreateInput: app}, true)
		return err
	}, func() error {
		_, err := svc.VerifyMfaLogin(ctx, input)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasErrorKey(restoreErr, "member_auth.mfa_ticket_invalid") {
		t.Errorf("restoration must reject the disabled app, got %v", restoreErr)
	}
	if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		checkRestoreState(t, ctx, tx, memberID, false, 0)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
