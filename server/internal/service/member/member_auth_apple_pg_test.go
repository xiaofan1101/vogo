package member

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// appleTestProviderTx 在默认租户建一个启用的自有 Apple 登录配置。Apple 的团队编号（TeamID）和主应用（PrimaryAppID）跟其他
// 凭据一起封进 credentials_cipher：会话来源复查、上游通知匹配、撤销任务都重新从库里读配置，memberAuthTestProvider 那样只改
// 内存里的配置，这些路径读不到这两项。同一 teamID、primaryAppID 的配置共用一条 Apple 共享授权（platform_member_oauth_grant）。
func appleTestProviderTx(ctx context.Context, tx gdb.TX, teamID, primaryAppID string) (memberResolvedProvider, error) {
	id := snowflake.GenID()
	cfg := memberoauth.Config{Provider: "apple", ClientID: fmt.Sprintf("com.example.member.%d", id), TeamID: teamID, PrimaryAppID: primaryAppID, KeyID: "TESTKEY001",
		CallbackURL: fmt.Sprintf("https://login.member-test.invalid/api/v1/member/oauth/callback/apple/%d", id)}
	cipher, err := memberSeal(ctx, "default", id, "provider", cfg)
	if err != nil {
		return memberResolvedProvider{}, err
	}
	if err = pgmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthProvider{Id: id, TenantId: "default", Provider: "apple", Mode: "custom",
		ClientId: cfg.ClientID, CredentialsCipher: cipher, IdentityNamespace: memberIdentityNamespace(cfg), Status: 1, Version: 1, SecurityVersion: 1,
		AllowRegistration: true, IsPrimary: false, MigrationUntil: memberSafeExpiry(time.Now(), 3600)}).Insert()); err != nil {
		return memberResolvedProvider{}, err
	}
	return memberProviderTx(ctx, tx, "default", id, true, false)
}

// appleTestIdentityTx 建一个免密码会员，用 Apple 账号 subject 登录后绑定在 p 上；返回的身份挂着共享授权。
func appleTestIdentityTx(ctx context.Context, tx gdb.TX, p memberResolvedProvider, subject string) (entity.TenantMemberIdentity, error) {
	m, err := memberCreatePasswordlessTx(ctx, tx, "default", "apple", "", memberLegalAcceptance{})
	if err != nil {
		return entity.TenantMemberIdentity{}, err
	}
	identity, err := memberAttachExternalTx(ctx, tx, "default", m, p, memberoauth.Identity{Subject: subject, RevokeToken: "apple-refresh-token"}, gtime.Now())
	if err != nil {
		return identity, err
	}
	if identity.UpstreamGrantId == 0 {
		return identity, fmt.Errorf("an Apple identity must reference the shared authorization")
	}
	return identity, nil
}

func appleGrantTx(ctx context.Context, tx gdb.TX, id int64) (entity.PlatformMemberOauthGrant, error) {
	var grant entity.PlatformMemberOauthGrant
	err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: id}).
		Fields("id,status,generation,active_reference_count,credential_cipher,subject_hash").Scan(&grant)
	return grant, err
}

func memberIdentityRowTx(ctx context.Context, tx gdb.TX, id int64) (entity.TenantMemberIdentity, error) {
	var identity entity.TenantMemberIdentity
	err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: "default", Id: id}).Fields(memberIdentityFields).Scan(&identity)
	return identity, err
}

// 用 Apple 登录的会员每个请求都复查会话来源：身份挂着的 Apple 共享授权不再是 active（例如按备份恢复写回了已撤销的授权）时，
// 身份本身虽然还在用，会话也立即失效，不能继续凭已被撤销的 Apple 授权访问。
func TestAppleSessionEndsWhenSharedGrantIsNoLongerActivePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		p, err := appleTestProviderTx(ctx, tx, fmt.Sprintf("TEAM%d", f.Actor), "com.example.primary")
		if err != nil {
			return err
		}
		identity, err := appleTestIdentityTx(ctx, tx, p, "apple-session-subject")
		if err != nil {
			return err
		}
		source := memberSessionSource{Method: "social", AuthorizedAt: &identity.LastAuthenticatedAt.Time, IdentityID: identity.Id, IdentityVersion: identity.SecurityVersion, ProviderID: p.Row.Id,
			SourceVersion: p.Row.SecurityVersion, AppVersion: p.App.SecurityVersion}
		if err = validateMemberSourceTx(ctx, tx, "default", identity.MemberId, source); err != nil {
			return fmt.Errorf("a session on an active Apple authorization must stay valid: %w", err)
		}
		if err = pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: identity.UpstreamGrantId}).
			Data(memberRevokedGrantData(identity.UpstreamGrantId)).Update()); err != nil {
			return err
		}
		if err = validateMemberSourceTx(ctx, tx, "default", identity.MemberId, source); !hasErrorKey(err, "member.session_expired") {
			t.Fatalf("a session on a revoked Apple authorization must expire, got %v", err)
		}
		return nil
	})
}

// Apple 账户删除通知：同一 Apple 账号在本租户绑过的身份都被封停（security_version 加 1、清掉撤销令牌），共享授权的引用逐个减掉，
// 减到最后一个时授权改成 revoked、清掉令牌和账号摘要；另一个 Apple 账号的身份和授权不受影响。
func TestAppleAccountDeletedBlocksIdentitiesAndRevokesSharedGrantPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		team := fmt.Sprintf("TEAM%d", f.Actor)
		// 同一团队、同一主应用下的两个登录配置（例如网页和 App）共用一条授权，同一 Apple 账号在两处各绑一个会员。
		first, err := appleTestProviderTx(ctx, tx, team, "com.example.primary")
		if err != nil {
			return err
		}
		second, err := appleTestProviderTx(ctx, tx, team, "com.example.primary")
		if err != nil {
			return err
		}
		const deleted = "apple-deleted-subject"
		var identities []entity.TenantMemberIdentity
		for _, p := range []memberResolvedProvider{first, second} {
			identity, err := appleTestIdentityTx(ctx, tx, p, deleted)
			if err != nil {
				return err
			}
			identities = append(identities, identity)
		}
		if identities[0].UpstreamGrantId != identities[1].UpstreamGrantId {
			t.Fatal("identities of one Apple account under one primary app must share the authorization")
		}
		bystander, err := appleTestIdentityTx(ctx, tx, first, "apple-other-subject")
		if err != nil {
			return err
		}
		grant, err := appleGrantTx(ctx, tx, identities[0].UpstreamGrantId)
		if err != nil {
			return err
		}
		if grant.ActiveReferenceCount != 2 {
			t.Fatalf("shared authorization references: got %d want 2", grant.ActiveReferenceCount)
		}

		event := memberUpstreamEvent{ID: fmt.Sprintf("apple-event-%d", f.Actor), Subject: deleted, Kind: "account-deleted", At: time.Now()}
		if err = NewMemberAuthService().applyUpstreamEvent(ctx, first.Config, "default", event); err != nil {
			return err
		}

		for _, identity := range identities {
			row, err := memberIdentityRowTx(ctx, tx, identity.Id)
			if err != nil {
				return err
			}
			if row.Status != "blocked" || row.SecurityVersion != identity.SecurityVersion+1 || row.CredentialCipher != "" {
				t.Fatalf("identity %d after account deletion: status=%s version=%d credential kept=%v", identity.Id, row.Status, row.SecurityVersion, row.CredentialCipher != "")
			}
		}
		grant, err = appleGrantTx(ctx, tx, identities[0].UpstreamGrantId)
		if err != nil {
			return err
		}
		if grant.Status != "revoked" || grant.ActiveReferenceCount != 0 || grant.CredentialCipher != "" || grant.SubjectHash != fmt.Sprintf("revoked:%d", grant.Id) {
			t.Fatalf("the last released reference must revoke the shared authorization, got %+v", grant)
		}
		row, err := memberIdentityRowTx(ctx, tx, bystander.Id)
		if err != nil {
			return err
		}
		other, err := appleGrantTx(ctx, tx, bystander.UpstreamGrantId)
		if err != nil {
			return err
		}
		if row.Status != "active" || row.SecurityVersion != bystander.SecurityVersion || other.Status != "active" || other.ActiveReferenceCount != 1 {
			t.Fatal("deleting one Apple account touched another account's identity or authorization")
		}
		return nil
	})
}

// 撤销任务排队后共享授权的状态变了（又被引用、不再是撤销中，或已不存在，例如按备份恢复写回了旧任务）时，worker 不能拿旧令牌
// 去 Apple 撤销仍在使用的授权：任务直接结束，记 obsolete_generation 并清掉令牌，授权保持原样。
func TestRevokeWorkerDropsTaskWhoseSharedGrantIsStillInUsePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		p, err := appleTestProviderTx(ctx, tx, fmt.Sprintf("TEAM%d", f.Actor), "com.example.primary")
		if err != nil {
			return err
		}
		identity, err := appleTestIdentityTx(ctx, tx, p, "apple-reused-subject")
		if err != nil {
			return err
		}
		// 一个任务指向仍被引用的授权，一个指向已不存在的授权；排在最前面，worker 先领到它们。
		tasks := map[int64]int64{snowflake.GenID(): identity.UpstreamGrantId, snowflake.GenID(): snowflake.GenID()}
		age := 48 * time.Hour
		for id, grantID := range tasks {
			cipher, err := memberSeal(ctx, "default", id, "revoke", memberRevokePayload{Config: p.Config, Token: "stale-refresh-token"})
			if err != nil {
				return err
			}
			if err = pgmodel.RequireOne(dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthRevokeTask{Id: id, TenantId: "default", IdentityId: identity.Id,
				GrantId: grantID, ProviderId: p.Row.Id, Generation: 1, IdempotencyKey: fmt.Sprint(id), CredentialCipher: cipher, Status: "pending",
				NextAttemptAt: gtime.New(time.Now().Add(-age))}).Insert()); err != nil {
				return err
			}
			age += time.Hour
		}
		for range tasks {
			if _, err = NewMemberAuthService().processRevoke(ctx, "default", func(context.Context, memberoauth.Config, string) error {
				t.Fatal("an obsolete revocation reached Apple")
				return nil
			}); err != nil {
				return err
			}
		}
		for id := range tasks {
			var task entity.TenantMemberOauthRevokeTask
			if err = dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: "default", Id: id}).Fields("status,last_error_code,credential_cipher").Scan(&task); err != nil {
				return err
			}
			if task.Status != "done" || task.LastErrorCode != "obsolete_generation" || task.CredentialCipher != "" {
				t.Fatalf("obsolete task %d: status=%s code=%s credential kept=%v", id, task.Status, task.LastErrorCode, task.CredentialCipher != "")
			}
		}
		grant, err := appleGrantTx(ctx, tx, identity.UpstreamGrantId)
		if err != nil {
			return err
		}
		if grant.Status != "active" || grant.ActiveReferenceCount != 1 || grant.CredentialCipher == "" {
			t.Fatalf("an authorization still in use must stay active with its token, got %+v", grant)
		}
		return nil
	})
}
