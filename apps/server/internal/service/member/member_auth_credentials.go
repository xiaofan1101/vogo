package member

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membersessions "vogo/internal/service/member/sessioncache"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/snowflake"
)

func memberOperationAction(action string) bool {
	switch action {
	case "bind", "unbind", "bind_phone", "change_phone", "unbind_phone", "set_password", "change_email", "unbind_email", "delete_account":
		return true
	}
	return false
}
func memberIssueOperationTx(ctx context.Context, tx gdb.TX, auth model.MemberPortalAuthenticatedInput, action, source string, sourceID int64, target string) (string, error) {
	if !memberOperationAction(action) {
		return "", memberAuthError("member_auth.invalid_auth_action")
	}
	proof, err := memberoauth.Random()
	if err != nil {
		return "", err
	}
	err = pgmodel.RequireOne(dao.TenantMemberOperationGrant.Ctx(ctx).TX(tx).Data(do.TenantMemberOperationGrant{Id: snowflake.GenID(), TenantId: auth.TenantId, MemberId: auth.MemberId, SessionVersion: auth.SessionVersion, SessionHash: memberoauth.Hash(auth.SessionId), ProofHash: memberoauth.Hash(proof), Action: action, SourceKind: source, SourceId: sourceID, TargetHash: target, ExpiresAt: memberSafeExpiry(time.Now(), 300)}).Insert())
	return proof, err
}

// memberConsumeOperationTx 核对并消费一次性操作许可。
func memberConsumeOperationTx(ctx context.Context, tx gdb.TX, auth model.MemberPortalAuthenticatedInput, proof, action string) (entity.TenantMemberOperationGrant, error) {
	grant, err := memberCheckOperationTx(ctx, tx, auth, proof, action)
	if err != nil {
		return grant, err
	}
	return grant, memberMarkOperationConsumedTx(ctx, tx, auth.TenantId, grant.Id)
}

// memberMarkOperationConsumedTx 把已由 memberCheckOperationTx 核对并锁住的许可记为已使用。
func memberMarkOperationConsumedTx(ctx context.Context, tx gdb.TX, tenant string, grantID int64) error {
	return pgmodel.RequireOne(dao.TenantMemberOperationGrant.Ctx(ctx).TX(tx).Where(do.TenantMemberOperationGrant{TenantId: tenant, Id: grantID}).WhereNull("consumed_at").Data(do.TenantMemberOperationGrant{ConsumedAt: gtime.Now()}).Update())
}

// memberCheckOperationTx 锁住并核对一次性操作许可：属于当前会话、用途一致、未过期未消费，且再验证所用的方式仍然可用。不消费。
func memberCheckOperationTx(ctx context.Context, tx gdb.TX, auth model.MemberPortalAuthenticatedInput, proof, action string) (entity.TenantMemberOperationGrant, error) {
	var grant entity.TenantMemberOperationGrant
	if !memberOperationAction(action) || !memberoauth.ValidChallenge(proof) {
		return grant, memberAuthError("member_auth.reauthentication_required")
	}
	err := dao.TenantMemberOperationGrant.Ctx(ctx).TX(tx).Where(do.TenantMemberOperationGrant{TenantId: auth.TenantId, MemberId: auth.MemberId, ProofHash: memberoauth.Hash(proof), Action: action, SessionVersion: auth.SessionVersion, SessionHash: memberoauth.Hash(auth.SessionId)}).WhereNull("consumed_at").WhereGT("expires_at", gtime.Now()).Fields("id,source_kind,source_id,target_hash").LockUpdate().Scan(&grant)
	if err != nil && !pgmodel.IsNoRows(err) {
		return grant, err
	}
	if grant.Id == 0 {
		return grant, memberAuthError("member_auth.reauthentication_required")
	}
	if grant.SourceKind == "password" {
		m, err := memberActiveTx(ctx, tx, auth.TenantId, auth.MemberId)
		if err != nil {
			return grant, err
		}
		if !m.LocalLoginEnabled || m.Password == "" {
			return grant, memberAuthError("member_auth.reauthentication_required")
		}
	} else if grant.SourceKind == "sms" {
		var phone entity.TenantMemberPhoneIdentity
		if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: auth.TenantId, MemberId: auth.MemberId, Id: grant.SourceId, Status: "active"}).Fields("id").LockUpdate().Scan(&phone); err != nil && !pgmodel.IsNoRows(err) {
			return grant, err
		}
		cfg, err := memberSMSConfigTx(ctx, tx, auth.TenantId)
		if err != nil {
			return grant, err
		}
		if phone.Id == 0 || !cfg.Enabled {
			return grant, memberAuthError("member_auth.reauthentication_required")
		}
	} else if grant.SourceKind == "social" {
		var identity entity.TenantMemberIdentity
		if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: auth.TenantId, MemberId: auth.MemberId, Id: grant.SourceId, Status: "active"}).Fields("id,last_provider_id").LockUpdate().Scan(&identity); err != nil && !pgmodel.IsNoRows(err) {
			return grant, err
		}
		if identity.Id == 0 {
			return grant, memberAuthError("member_auth.reauthentication_required")
		}
		if _, err := memberProviderTx(ctx, tx, auth.TenantId, identity.LastProviderId, true, false); err != nil {
			return grant, err
		}
	} else {
		return grant, memberAuthError("member_auth.reauthentication_required")
	}
	return grant, nil
}
func (s *MemberAuthService) ReauthenticatePassword(ctx context.Context, in model.MemberCredentialInput) (string, error) {
	a := in.Auth
	if !s.memberSvc.matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
		return "", memberSessionExpiredError()
	}
	if err := memberAuthRate(ctx, a.TenantId, "reauth-password", a.SessionId, 5, 300); err != nil {
		return "", err
	}
	var grant string
	err := withMemberAuthTenant(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		m, err := validatePortalMemberTx(ctx, tx, a, true)
		if err != nil {
			return err
		}
		if !m.LocalLoginEnabled || bcrypt.CompareHashAndPassword([]byte(m.Password), []byte(in.Password)) != nil {
			return memberAuthError("member_auth.reauthentication_failed")
		}
		grant, err = memberIssueOperationTx(ctx, tx, a, in.Action, "password", 0, "")
		return err
	})
	return grant, err
}
func (s *MemberAuthService) Security(ctx context.Context, auth model.MemberPortalAuthenticatedInput) (*model.MemberSecurityInfo, error) {
	if !s.memberSvc.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	out := &model.MemberSecurityInfo{Identities: []model.MemberIdentityItem{}}
	err := withMemberAuthTenant(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		m, err := validatePortalMemberTx(ctx, tx, auth, false)
		if err != nil {
			return err
		}
		out.HasLocalPassword = m.LocalLoginEnabled && m.Password != ""
		var phone entity.TenantMemberPhoneIdentity
		if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: auth.TenantId, MemberId: auth.MemberId, Status: "active"}).Fields("id,phone_masked").Scan(&phone); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		out.PhoneID = phone.Id
		out.Phone = phone.PhoneMasked
		var rows []entity.TenantMemberIdentity
		if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: auth.TenantId, MemberId: auth.MemberId}).WhereNot("status", "unlinked").Fields(memberIdentityFields).Order("provider,id").Limit(50).Scan(&rows); err != nil {
			return err
		}
		for _, r := range rows {
			_, err := memberProviderTx(ctx, tx, auth.TenantId, r.LastProviderId, true, false)
			out.Identities = append(out.Identities, model.MemberIdentityItem{ID: r.Id, Provider: r.Provider, ProviderID: r.LastProviderId, Name: r.DisplayName, Status: r.Status, Available: r.Status == "active" && err == nil})
		}
		return nil
	})
	return out, err
}

func (s *MemberAuthService) Bind(ctx context.Context, in model.MemberCredentialInput) error {
	a := in.Auth
	if !s.memberSvc.matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
		return memberSessionExpiredError()
	}
	loc, err := memberGetRoute(ctx, "result", in.NewGrant)
	if err != nil || loc.Tenant != a.TenantId {
		return memberAuthError("member_auth.authorization_expired")
	}
	err = withMemberAuthTenant(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		f, err := memberFlowTx(ctx, tx, a.TenantId, loc.ID, true)
		if err != nil {
			return err
		}
		if !memberoauth.Equal(f.CompletionChallenge, memberoauth.Hash(in.Verifier)) || f.Purpose != "bind" || f.Status != "verified" || f.QrSessionId != 0 || f.MemberId != a.MemberId || f.SessionVersion != a.SessionVersion || !memberoauth.Equal(f.SessionHash, memberoauth.Hash(a.SessionId)) || !memberoauth.Equal(f.ResultHash, memberoauth.Hash(in.NewGrant)) || f.ResultExpiresAt == nil || f.ResultExpiresAt.Before(gtime.Now()) {
			return memberAuthError("member_auth.authorization_expired")
		}
		p, err := memberProviderTx(ctx, tx, a.TenantId, f.ProviderId, true, true)
		if err != nil {
			return err
		}
		if err = memberCheckFlowProvider(f, p); err != nil {
			return err
		}
		m, err := validatePortalMemberTx(ctx, tx, a, true)
		if err != nil {
			return err
		}
		if _, err = memberConsumeOperationTx(ctx, tx, a, in.Grant, "bind"); err != nil {
			return err
		}
		var private memberFlowPrivate
		if err = memberOpen(ctx, a.TenantId, f.Id, "flow", f.PrivateCipher, &private); err != nil {
			return err
		}
		if err = memberCheckEventWatermarkTx(ctx, tx, f, p.Config, private.Identity.Subject); err != nil {
			return err
		}
		identity, err := memberExternalIdentityTx(ctx, tx, a.TenantId, p, private.Identity.Subject)
		if err != nil {
			return err
		}
		if identity.Id > 0 {
			return memberAuthError("member_auth.identity_conflict")
		}
		if _, err = memberAttachExternalTx(ctx, tx, a.TenantId, m, p, private.Identity, f.CreatedAt); err != nil {
			return err
		}
		if err = s.finishFlowTx(ctx, tx, f); err != nil {
			return err
		}
		return systemsession.BumpMemberSessionVersionTx(ctx, tx, a.TenantId, a.MemberId)
	})
	if err == nil {
		membersessions.Cleanup(ctx, a.TenantId, a.MemberId)
	}
	return err
}

func (s *MemberAuthService) SetPassword(ctx context.Context, in model.MemberCredentialInput) error {
	a := in.Auth
	if !s.memberSvc.matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
		return memberSessionExpiredError()
	}
	if err := systemcredential.ValidatePassword(ctx, in.NewPassword); err != nil {
		return err
	}
	// 账号状态和一次性授权核对通过后才哈希新密码；名额在开事务之前领取。
	release, err := systemcredential.AcquireMemberPortalPasswordSlot(ctx)
	if err != nil {
		return err
	}
	defer release()
	err = withMemberAuthTenant(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		m, err := validatePortalMemberTx(ctx, tx, a, true)
		if err != nil {
			return err
		}
		if m.LocalLoginEnabled {
			return memberAuthError("member_auth.local_password_already_set")
		}
		if _, err = memberConsumeOperationTx(ctx, tx, a, in.Grant, "set_password"); err != nil {
			return err
		}
		hash, err := systemcredential.HashPassword(in.NewPassword)
		if err != nil {
			return err
		}
		if err = setMemberPasswordTx(ctx, tx, a.TenantId, do.TenantMember{TenantId: a.TenantId, Id: a.MemberId, LocalLoginEnabled: false}, in.NewPassword, hash, true, do.TenantMember{LocalLoginEnabled: true}); err != nil {
			return err
		}
		return systemsession.BumpMemberSessionVersionTx(ctx, tx, a.TenantId, a.MemberId)
	})
	if err == nil {
		membersessions.Cleanup(ctx, a.TenantId, a.MemberId)
	}
	return err
}

type memberRevokePayload struct {
	Config memberoauth.Config `json:"config"`
	Token  string             `json:"token"`
}

func memberRevokeIdentityTx(ctx context.Context, tx gdb.TX, tenant string, identity entity.TenantMemberIdentity, p memberResolvedProvider, status string) error {
	if err := pgmodel.RequireOne(dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, Id: identity.Id, Status: "active"}).Data(do.TenantMemberIdentity{Status: status, SecurityVersion: identity.SecurityVersion + 1, CredentialCipher: ""}).Update()); err != nil {
		return err
	}
	if identity.Provider == "apple" {
		var token string
		revokeConfig := p.Config
		generation := int64(1)
		if identity.UpstreamGrantId > 0 {
			var grant entity.PlatformMemberOauthGrant
			if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: identity.UpstreamGrantId, Status: "active"}).Fields("id,active_reference_count,generation,credential_cipher").LockUpdate().Scan(&grant); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if grant.Id == 0 || grant.ActiveReferenceCount < 1 {
				return memberAuthError("member_auth.grant_reference_conflict")
			}
			remaining := grant.ActiveReferenceCount - 1
			grantStatus := "active"
			if remaining == 0 {
				grantStatus = "revoking"
			}
			if err := pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: grant.Id, Status: "active", ActiveReferenceCount: grant.ActiveReferenceCount}).Data(do.PlatformMemberOauthGrant{ActiveReferenceCount: remaining, Status: grantStatus}).Update()); err != nil {
				return err
			}
			if remaining > 0 {
				return memberAuthAuditTx(ctx, tx, tenant, identity.MemberId, identity.Id, identity.Provider, "unbind", status)
			}
			generation = grant.Generation
			var payload memberRevokePayload
			if err := memberOpen(ctx, "platform", grant.Id, "upstream-token", grant.CredentialCipher, &payload); err != nil {
				return err
			}
			token = payload.Token
			revokeConfig = payload.Config
		} else if identity.CredentialCipher != "" {
			if err := memberOpen(ctx, tenant, identity.Id, "identity-token", identity.CredentialCipher, &token); err != nil {
				return err
			}
		}
		if token != "" {
			id := snowflake.GenID()
			cipher, err := memberSeal(ctx, tenant, id, "revoke", memberRevokePayload{Config: revokeConfig, Token: token})
			if err != nil {
				return err
			}
			if err = pgmodel.RequireOne(dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthRevokeTask{Id: id, TenantId: tenant, IdentityId: identity.Id, GrantId: identity.UpstreamGrantId, ProviderId: p.Row.Id, Generation: generation, IdempotencyKey: memberoauth.Hash(fmt.Sprintf("%s:%d:%d:%d", tenant, identity.Id, identity.SecurityVersion, generation)), CredentialCipher: cipher, Status: "pending"}).Insert()); err != nil {
				return err
			}
		}
	}
	return memberAuthAuditTx(ctx, tx, tenant, identity.MemberId, identity.Id, identity.Provider, "unbind", status)
}

func (s *MemberAuthService) Unbind(ctx context.Context, in model.MemberCredentialInput) error {
	a := in.Auth
	if !s.memberSvc.matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
		return memberSessionExpiredError()
	}
	err := withMemberAuthTenant(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := validatePortalMemberTx(ctx, tx, a, true); err != nil {
			return err
		}
		grant, err := memberConsumeOperationTx(ctx, tx, a, in.Grant, "unbind")
		if err != nil {
			return err
		}
		if grant.SourceKind == "social" && grant.SourceId == in.IdentityID {
			return memberAuthError("member_auth.last_login_method")
		}
		var identity entity.TenantMemberIdentity
		if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: a.TenantId, MemberId: a.MemberId, Id: in.IdentityID, Status: "active"}).Fields(memberIdentityFields).LockUpdate().Scan(&identity); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if identity.Id == 0 {
			return memberAuthError("member_auth.identity_unavailable")
		}
		p, err := memberProviderTx(ctx, tx, a.TenantId, identity.LastProviderId, false, true)
		if err != nil {
			return err
		}
		if err = memberRevokeIdentityTx(ctx, tx, a.TenantId, identity, p, "unlinked"); err != nil {
			return err
		}
		return systemsession.BumpMemberSessionVersionTx(ctx, tx, a.TenantId, a.MemberId)
	})
	if err == nil {
		membersessions.Cleanup(ctx, a.TenantId, a.MemberId)
	}
	return err
}
