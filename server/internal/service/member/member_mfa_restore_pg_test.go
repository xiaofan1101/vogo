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
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 测试用会员已经开启验证器并本人注销。清空上次登录时间，便于观察新登录真正完成的时机。
func deleteMemberWithMfaTx(ctx context.Context, tx gdb.TX, id int64) ([]byte, error) {
	tenant := bizctx.TenantIDOrDefault(ctx)
	key, sealed, err := systemcredential.NewMfaSecret(ctx, systemcredential.MemberMfaTenant(tenant), id)
	if err != nil {
		return nil, err
	}
	member := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: id})
	if err := pgmodel.RequireOne(member.Data(do.TenantMember{MfaSecret: sealed, MfaEnabledAt: gtime.Now()}).Update()); err != nil {
		return nil, err
	}
	if err := pgmodel.RequireOne(member.Data("last_login_at", gdb.Raw("NULL")).Update()); err != nil {
		return nil, err
	}
	if err := softDeleteMemberTx(ctx, tx, tenant, id, 0); err != nil {
		return nil, err
	}
	return key, systemsession.BumpMemberSessionVersionTx(ctx, tx, tenant, id)
}

// 检查恢复标记、最近登录时间和身份事件的一致性。仅通过第一步、凭据失效或发放会话失败都不算登录成功。
func checkRestoreState(t *testing.T, ctx context.Context, tx gdb.TX, id int64, restored bool, logins int) {
	t.Helper()
	tenant := bizctx.TenantIDOrDefault(ctx)
	row, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: id}).Fields("deleted_at,last_login_at,mfa_last_used_step").One()
	if err != nil || len(row) == 0 || row["deleted_at"].IsNil() != restored || row["last_login_at"].IsNil() == restored || (row["mfa_last_used_step"].Int64() > 0) != restored {
		t.Fatalf("restore, completed login and consumed code must agree, expected restored=%t, row=%v, err=%v", restored, row, err)
	}
	for action, count := range map[string]int{"account_restored": 0, "login": logins} {
		if restored {
			count++
		}
		got, err := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: tenant, MemberId: id, Action: action}).Count()
		if err != nil || got != count {
			t.Fatalf("expected %d %s events, got %d (%v)", count, action, got, err)
		}
	}
}

func completeRestoringMfa(t *testing.T, ctx context.Context, tx gdb.TX, id int64, first *model.MemberAuthResult, key []byte, previousLogins int) *model.MemberAuthResult {
	t.Helper()
	if first.Status != "mfa_required" || first.MfaTicket == "" || first.AccessToken != "" || first.Restored {
		t.Fatal("first step must only issue the second-factor ticket")
	}
	checkRestoreState(t, ctx, tx, id, false, previousLogins)
	verified, err := NewMemberAuthService().VerifyMfaLogin(ctx, model.MemberMfaVerifyInput{Ticket: first.MfaTicket, Code: accountmfa.CodeAt(key, accountmfa.StepAt(time.Now()))})
	if err != nil || verified.Status != "authenticated" || !verified.Restored || verified.MemberID != id || verified.AccessToken == "" {
		t.Fatalf("second step must restore and authenticate the original member: %v", err)
	}
	checkRestoreState(t, ctx, tx, id, true, previousLogins)
	return verified
}

// webLoginWithExternalTx 模拟上游已经核验第三方身份，从网页完成登录入口继续。
func webLoginWithExternalTx(t *testing.T, ctx context.Context, tx gdb.TX, p memberResolvedProvider, external memberoauth.Identity) (*model.MemberAuthResult, error) {
	t.Helper()
	return webLoginWithExternalAtTx(t, ctx, tx, p, external, time.Now())
}

func webLoginWithExternalAtTx(t *testing.T, ctx context.Context, tx gdb.TX, p memberResolvedProvider, external memberoauth.Identity, started time.Time) (*model.MemberAuthResult, error) {
	t.Helper()
	tenant := p.Row.TenantId
	fx, err := insertMemberFlowTx(ctx, tx, p, "verified", memberFlowPrivate{Identity: external}, 0)
	if err != nil {
		return nil, err
	}
	ticket, _ := memberoauth.Random()
	forgetMemberRoutes(t, "result", &ticket)
	if err = pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: tenant, Id: fx.id}).
		Data(do.TenantMemberOauthFlow{CreatedAt: gtime.New(started), ResultHash: memberoauth.Hash(ticket), ResultExpiresAt: memberSafeExpiry(time.Now(), 60)}).Update()); err != nil {
		return nil, err
	}
	if err = memberPutRoute(ctx, "result", ticket, tenant, fx.id, 60); err != nil {
		return nil, err
	}
	return NewMemberAuthService().Complete(ctx, model.MemberAuthCompleteInput{Origin: fx.origin, Ticket: ticket, Verifier: fx.verifier})
}

// 直接走网页第三方完成接口。第一步后撤销绑定，正确动态码也不能恢复账号或写入成功事件。
func TestMemberRestoreRequiresTheSameSocialIdentityPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("restore-social-%d", f.Actor)})
		const tenant = consts.DefaultTenantId
		p, err := memberAuthTestProvider(ctx, tx, "github")
		if err != nil {
			return err
		}
		m, _, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		external := memberoauth.Identity{Subject: fmt.Sprintf("restore-%d", m.Id)}
		identity, err := memberAttachExternalTx(ctx, tx, tenant, m, p, external, gtime.Now())
		if err != nil {
			return err
		}
		key, err := deleteMemberWithMfaTx(ctx, tx, m.Id)
		if err != nil {
			return err
		}
		first, err := webLoginWithExternalTx(t, ctx, tx, p, external)
		if err != nil {
			return err
		}
		if first.Status != "mfa_required" || first.Restored {
			t.Fatal("social sign-in must await the member's second factor")
		}
		checkRestoreState(t, ctx, tx, m.Id, false, 0)
		if err := pgmodel.RequireOne(dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, Id: identity.Id}).
			Data(do.TenantMemberIdentity{Status: "unlinked"}).Update()); err != nil {
			return err
		}
		if _, err := NewMemberAuthService().VerifyMfaLogin(ctx, model.MemberMfaVerifyInput{Ticket: first.MfaTicket, Code: accountmfa.CodeAt(key, accountmfa.StepAt(time.Now()))}); !hasErrorKey(err, "member_auth.mfa_ticket_invalid") {
			t.Fatalf("identity revoked after step one must invalidate the ticket, got %v", err)
		}
		checkRestoreState(t, ctx, tx, m.Id, false, 0)
		return nil
	})
}

// 让会话设备索引发生类型错误，模拟最后一步保存会话失败。会员恢复、动态码消费及审计都应回滚。
func TestMemberRestoreRollsBackWhenSessionStorageFailsPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	skipPortalLoginCaptcha(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("restore-rollback-%d", snowflake.GenID())})
	const tenant = consts.DefaultTenantId
	const password = "Member-Restore-Rollback-45!"
	auth := registerPortalMemberForTest(t, ctx, password)
	defer membersessions.Cleanup(ctx, tenant, auth.MemberId)
	var key []byte
	if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		key, err = deleteMemberWithMfaTx(ctx, tx, auth.MemberId)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	first, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: tenant, Username: auth.Username, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	if !first.MfaRequired || first.Restored {
		t.Fatal("password must only begin verification")
	}
	index := membersessions.DeviceIndex(tenant, auth.MemberId)
	if _, err = g.Redis().Do(ctx, "SET", index, "wrong-type", "EX", 60); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = g.Redis().Del(ctx, index) }()
	if _, err := NewMemberAuthService().VerifyMfaLogin(ctx, model.MemberMfaVerifyInput{Ticket: first.MfaTicket, Code: accountmfa.CodeAt(key, accountmfa.StepAt(time.Now()))}); !hasErrorKey(err, "member_auth.member_auth_unavailable") {
		t.Fatalf("session write failure must prevent sign-in: %v", err)
	}
	if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		checkRestoreState(t, ctx, tx, auth.MemberId, false, 0)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// 正确的动态码不能让过期票据、过期身份或已释放的账户重新生效。
func TestMemberRestoreRechecksEligibilityBeforeUsingTheCodePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	for _, change := range []string{"expired ticket", "admin deletion", "released", "session version", "account expired"} {
		t.Run(change, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("restore-eligibility-%d", f.Actor)})
				const tenant = consts.DefaultTenantId
				m, _, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
				if err != nil {
					return err
				}
				key, err := deleteMemberWithMfaTx(ctx, tx, m.Id)
				if err != nil {
					return err
				}
				first, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: tenant, Username: m.Username, Password: memberAccountPassword})
				if err != nil {
					return err
				}
				if !first.MfaRequired || first.Restored {
					t.Fatal("login must await the second factor")
				}
				ticketKey := memberMfaTicketKey(tenant, first.MfaTicket)
				defer func() { _, _ = g.Redis().Del(ctx, ticketKey) }()
				switch change {
				case "expired ticket":
					_, err = g.Redis().Do(ctx, "EXPIRE", ticketKey, 0)
				case "admin deletion":
					err = pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: m.Id}).Data(do.TenantMember{DeletedBy: f.Actor}).Update())
				case "released":
					if err = backdateMemberDeletion(ctx, tx, m.Id, 1); err != nil {
						return err
					}
					err = releaseDeletedMembers(ctx, tenant, memberDeletedReleaseCutoff())
				case "session version":
					err = systemsession.BumpMemberSessionVersionTx(ctx, tx, tenant, m.Id)
				case "account expired":
					err = pgmodel.RequireOne(tx.ExecContext(ctx, "UPDATE tenant_member SET valid_until=NOW()-INTERVAL '1 minute' WHERE tenant_id=$1 AND id=$2", tenant, m.Id))
				}
				if err != nil {
					return err
				}
				if _, err = NewMemberAuthService().VerifyMfaLogin(ctx, model.MemberMfaVerifyInput{Ticket: first.MfaTicket, Code: accountmfa.CodeAt(key, accountmfa.StepAt(time.Now()))}); !hasErrorKey(err, "member_auth.mfa_ticket_invalid") {
					t.Fatalf("stale ticket was not rejected: %v", err)
				}
				checkRestoreState(t, ctx, tx, m.Id, false, 0)
				return nil
			})
		})
	}
}
