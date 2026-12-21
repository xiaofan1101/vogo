package member

import (
	"context"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/snowflake"
)

const memberIdentityFields = "id,tenant_id,member_id,provider,identity_namespace,subject,status,last_provider_id,upstream_grant_id,security_version,display_name,credential_cipher,last_authenticated_at"
const memberCredentialFields = "id,tenant_id,user_id,username,nickname,password,local_login_enabled,status,phone,valid_from,valid_until,locked_until"

func memberActiveTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (entity.TenantMember, error) {
	var m entity.TenantMember
	if err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: id}).Fields(memberCredentialFields).LockUpdate().Scan(&m); err != nil && !pgmodel.IsNoRows(err) {
		return m, err
	}
	if !memberAvailable(m, time.Now()) {
		return m, memberAuthError("member_auth.member_unavailable")
	}
	return m, nil
}

// memberLoginMemberTx 登录时锁住并取出会员：本人注销、还在 30 天冷静期内的会员可以登录恢复，restore 为 true，
// 这里还不去掉删除标记，等登录全部完成（开了二次验证的要过第二步）时由 beginMemberLogin、VerifyMfaLogin 恢复；
// 后台删除的会员不能自己恢复，要商家在回收站恢复；不存在、已释放、已清除个人数据或已停用的会员不能登录。
func memberLoginMemberTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (entity.TenantMember, bool, error) {
	var m entity.TenantMember
	if err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: id}).
		Fields(memberCredentialFields + ",deleted_at,deleted_by,released_at,anonymized_at").LockUpdate().Scan(&m); err != nil && !pgmodel.IsNoRows(err) {
		return m, false, err
	}
	if !memberAvailable(m, time.Now()) || (m.DeletedAt != nil && !memberSelfDeletedRestorable(m)) {
		return m, false, memberAuthError("member_auth.member_unavailable")
	}
	return m, m.DeletedAt != nil, nil
}

func memberExternalIdentityTx(ctx context.Context, tx gdb.TX, tenant string, p memberResolvedProvider, subject string) (entity.TenantMemberIdentity, error) {
	var identity entity.TenantMemberIdentity
	// 删除满 30 天的会员释放的第三方账号不再算数：同一个账号可以注册或绑定新会员（uk_member_identity_subject 同口径）。
	err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, Provider: p.Row.Provider, IdentityNamespace: p.Row.IdentityNamespace, Subject: subject}).WhereNot("status", "unlinked").WhereNull("released_at").Fields(memberIdentityFields).Scan(&identity)
	if err != nil && !pgmodel.IsNoRows(err) {
		return identity, err
	}
	if identity.Id > 0 && identity.Status != "active" {
		return identity, memberAuthError("member_auth.identity_unavailable")
	}
	return identity, nil
}

// memberCreatePasswordlessTx 创建第三方或短信注册的会员，同一条插入语句写入会员同意的协议版本和同意时间。
// 第三方登录、扫码登录完成时可能顺带注册：登录接口在租户恢复数据（维护中）时照常，注册在这里拒绝（只在注册时多查一次）。
func memberCreatePasswordlessTx(ctx context.Context, tx gdb.TX, tenant, nickname, phone string, legal memberLegalAcceptance) (entity.TenantMember, error) {
	inMaintenance, err := tenancy.InMaintenanceTx(ctx, tx, tenant)
	if err != nil {
		return entity.TenantMember{}, err
	}
	if inMaintenance {
		return entity.TenantMember{}, tenancy.MaintenanceError()
	}
	id := snowflake.GenID()
	username := "member_" + strconv.FormatInt(id, 10)
	uid, err := insertMemberWithGeneratedUserID(generateMemberUserID, func(uid string) error {
		return insertMemberInNestedTransaction(ctx, tx, do.TenantMember{
			Id: id, TenantId: tenant, UserId: uid, Username: username, Password: gdb.Raw("NULL"), LocalLoginEnabled: false,
			Phone: phone, Nickname: nickname, Status: 1, RegisterAt: gtime.Now(), RegisterIp: registerClientIpFromContext(ctx),
			TermsVersion: legal.TermsVersion, PrivacyVersion: legal.PrivacyVersion, LegalAcceptedAt: legal.AcceptedAt,
		})
	})
	return entity.TenantMember{Id: id, TenantId: tenant, UserId: uid, Username: username, Nickname: nickname, Status: 1, Phone: phone, LocalLoginEnabled: false}, err
}

func memberAttachExternalTx(ctx context.Context, tx gdb.TX, tenant string, member entity.TenantMember, p memberResolvedProvider, external memberoauth.Identity) (entity.TenantMemberIdentity, error) {
	id := snowflake.GenID()
	row := entity.TenantMemberIdentity{Id: id, TenantId: tenant, MemberId: member.Id, Provider: p.Row.Provider, IdentityNamespace: p.Row.IdentityNamespace, Subject: external.Subject, Status: "active", LastProviderId: p.Row.Id, SecurityVersion: 1, DisplayName: external.Nickname}
	var cipher string
	if external.RevokeToken != "" {
		var err error
		cipher, err = memberSeal(ctx, tenant, id, "identity-token", external.RevokeToken)
		if err != nil {
			return row, err
		}
	}
	if p.Row.Provider == "apple" {
		grant, err := memberUpstreamGrantTx(ctx, tx, p, external, true)
		if err != nil {
			return row, err
		}
		row.UpstreamGrantId = grant.Id
	}
	err := pgmodel.RequireOne(dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Data(do.TenantMemberIdentity{Id: id, TenantId: tenant, MemberId: member.Id, Provider: p.Row.Provider, IdentityNamespace: p.Row.IdentityNamespace, Subject: external.Subject, UnionSubject: external.UnionID, Status: "active", LastProviderId: p.Row.Id, UpstreamGrantId: row.UpstreamGrantId, SecurityVersion: 1, DisplayName: external.Nickname, CredentialCipher: cipher, LastAuthenticatedAt: gtime.Now()}).Insert())
	if err != nil {
		return row, err
	}
	return row, memberAuthAuditTx(ctx, tx, tenant, member.Id, id, p.Row.Provider, "bind", "success")
}

// memberRevokedGrantData 第三方授权撤销完成时的写入：清除撤销用的令牌，把第三方账号摘要换成按记录编号生成的占位值，
// 不再保留能对应到第三方账号的数据。同一账号再次授权时按摘要查不到这条记录，新建一条授权记录。
func memberRevokedGrantData(grantID int64) do.PlatformMemberOauthGrant {
	return do.PlatformMemberOauthGrant{Status: "revoked", CredentialCipher: "", SubjectHash: "revoked:" + strconv.FormatInt(grantID, 10)}
}

func memberUpstreamGrantTx(ctx context.Context, tx gdb.TX, p memberResolvedProvider, identity memberoauth.Identity, add bool) (entity.PlatformMemberOauthGrant, error) {
	var grant entity.PlatformMemberOauthGrant
	namespace := memberoauth.Hash("apple-authorization:" + p.Config.TeamID + ":" + p.Config.PrimaryAppID)
	hash, err := memberMAC(ctx, memberAppleGrantPurpose, namespace, identity.Subject)
	if err != nil {
		return grant, err
	}
	// The unique key serializes first-use creation across tenant transactions.
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "member-grant:"+namespace+":"+hash); err != nil {
		return grant, err
	}
	if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{AuthorizationNamespace: namespace, SubjectHash: hash}).Fields("id,app_id,status,generation,active_reference_count,credential_cipher").LockUpdate().Scan(&grant); err != nil && !pgmodel.IsNoRows(err) {
		return grant, err
	}
	if grant.Status == "revoking" {
		return grant, memberAuthError("member_auth.authorization_revoking")
	}
	if grant.Id == 0 {
		grant = entity.PlatformMemberOauthGrant{Id: snowflake.GenID(), AppId: p.App.Id, Status: "active", Generation: 1, ActiveReferenceCount: 0}
		if add {
			grant.ActiveReferenceCount = 1
		}
		cipher, err := memberSeal(ctx, "platform", grant.Id, "upstream-token", memberRevokePayload{Config: p.Config, Token: identity.RevokeToken})
		if err != nil {
			return grant, err
		}
		err = pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Data(do.PlatformMemberOauthGrant{Id: grant.Id, AppId: p.App.Id, AuthorizationNamespace: namespace, SubjectHash: hash, Status: "active", Generation: 1, ActiveReferenceCount: grant.ActiveReferenceCount, CredentialCipher: cipher}).Insert())
		return grant, err
	}
	if add {
		grant.ActiveReferenceCount++
	}
	cipher := grant.CredentialCipher
	if identity.RevokeToken != "" {
		cipher, err = memberSeal(ctx, "platform", grant.Id, "upstream-token", memberRevokePayload{Config: p.Config, Token: identity.RevokeToken})
		if err != nil {
			return grant, err
		}
	}
	err = pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: grant.Id}).Data(do.PlatformMemberOauthGrant{Status: grant.Status, Generation: grant.Generation, ActiveReferenceCount: grant.ActiveReferenceCount, CredentialCipher: cipher}).Update())
	return grant, err
}

type memberCompletion struct {
	Result  *model.MemberAuthResult
	Member  entity.TenantMember
	Version int64
	Source  memberSessionSource
	// Restored 表示这次登录恢复了本人注销的账号。
	Restored bool
}

func (s *MemberAuthService) Complete(ctx context.Context, in model.MemberAuthCompleteInput) (*model.MemberAuthResult, error) {
	loc, err := memberGetRoute(ctx, "result", in.Ticket)
	if err != nil {
		return nil, err
	}
	tenant, err := memberPublicTenant(ctx)
	if err != nil || tenant != loc.Tenant {
		return nil, memberAuthError("member_auth.invalid_member_origin")
	}
	if err = memberValidateOrigin(ctx, in.Origin, tenant); err != nil {
		return nil, err
	}
	var output memberCompletion
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		f, err := memberFlowTx(ctx, tx, tenant, loc.ID, true)
		if err != nil {
			return err
		}
		if f.QrSessionId != 0 || f.Origin != in.Origin || !memberoauth.ValidChallenge(in.Verifier) || !memberoauth.Equal(f.CompletionChallenge, memberoauth.Hash(in.Verifier)) || !memberoauth.Equal(f.ResultHash, memberoauth.Hash(in.Ticket)) || f.ResultExpiresAt == nil || f.ResultExpiresAt.Before(gtime.Now()) {
			return memberAuthError("member_auth.authorization_expired")
		}
		output, err = s.completeExternalTx(ctx, tx, f, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	if output.Result != nil {
		if output.Result.Grant != "" && output.Result.Status != "reauthenticated" {
			if err = memberPutRoute(ctx, "result", output.Result.Grant, tenant, loc.ID, 60); err != nil {
				return nil, err
			}
		}
		return output.Result, nil
	}
	return beginMemberLogin(ctx, tenant, output.Member, output.Version, output.Source, output.Restored)
}

func (s *MemberAuthService) completeExternalTx(ctx context.Context, tx gdb.TX, f entity.TenantMemberOauthFlow, in model.MemberAuthCompleteInput) (memberCompletion, error) {
	var out memberCompletion
	if f.Status != "verified" && f.Status != "awaiting_registration_confirmation" {
		return out, memberAuthError("member_auth.authorization_expired")
	}
	p, err := memberProviderTx(ctx, tx, f.TenantId, f.ProviderId, true, true)
	if err != nil {
		return out, err
	}
	if err = memberCheckFlowProvider(f, p); err != nil {
		return out, err
	}
	var private memberFlowPrivate
	if err = memberOpen(ctx, f.TenantId, f.Id, "flow", f.PrivateCipher, &private); err != nil {
		return out, err
	}
	if err = memberCheckEventWatermarkTx(ctx, tx, f, p.Config, private.Identity.Subject); err != nil {
		return out, err
	}
	if f.Purpose == "bind" {
		if in.Auth.MemberId != f.MemberId || in.Auth.TenantId != f.TenantId || in.Auth.SessionVersion != f.SessionVersion || !memberoauth.Equal(f.SessionHash, memberoauth.Hash(in.Auth.SessionId)) {
			return out, memberSessionExpiredError()
		}
		if _, err = validatePortalMemberTx(ctx, tx, in.Auth, true); err != nil {
			return out, err
		}
		// The verified external identity remains bound to this flow until an independently reauthenticated bind confirmation.
		out.Result = &model.MemberAuthResult{Status: "binding_required", Grant: in.Ticket, FlowID: f.Id}
		return out, nil
	}
	identity, err := memberExternalIdentityTx(ctx, tx, f.TenantId, p, private.Identity.Subject)
	if err != nil {
		return out, err
	}
	if f.Purpose == "reauth" {
		if identity.Id == 0 || identity.MemberId != f.MemberId || in.Auth.MemberId != f.MemberId || in.Auth.TenantId != f.TenantId || in.Auth.SessionVersion != f.SessionVersion || !memberoauth.Equal(f.SessionHash, memberoauth.Hash(in.Auth.SessionId)) {
			return out, memberSessionExpiredError()
		}
		if _, err = validatePortalMemberTx(ctx, tx, in.Auth, true); err != nil {
			return out, err
		}
		grant, err := memberIssueOperationTx(ctx, tx, in.Auth, private.Action, "social", identity.Id, "")
		if err != nil {
			return out, err
		}
		out.Result = &model.MemberAuthResult{Status: "reauthenticated", Grant: grant}
		return out, s.finishFlowTx(ctx, tx, f)
	}
	if f.Purpose != "login" {
		return out, memberAuthError("member_auth.invalid_auth_request")
	}
	if identity.Id == 0 {
		if !p.Row.AllowRegistration {
			return out, memberAuthError("member_auth.registration_disabled")
		}
		if !in.Confirm {
			grant, err := memberoauth.Random()
			if err != nil {
				return out, err
			}
			if err = pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: f.TenantId, Id: f.Id, Status: f.Status}).Data(do.TenantMemberOauthFlow{Status: "awaiting_registration_confirmation", ResultHash: memberoauth.Hash(grant), ResultExpiresAt: memberSafeExpiry(time.Now(), 60)}).Update()); err != nil {
				return out, err
			}
			out.Result = &model.MemberAuthResult{Status: "registration_required", Grant: grant, FlowID: f.Id}
			return out, nil
		}
		if f.Status != "awaiting_registration_confirmation" {
			return out, memberAuthError("member_auth.registration_confirmation_required")
		}
		var legal memberLegalAcceptance
		legal, err = memberLegalAcceptanceTx(ctx, tx, f.TenantId, memberLegalConsent{Agreed: in.Confirm, TermsVersion: in.TermsVersion, PrivacyVersion: in.PrivacyVersion})
		if err != nil {
			return out, err
		}
		out.Member, err = memberCreatePasswordlessTx(ctx, tx, f.TenantId, private.Identity.Nickname, "", legal)
		if err != nil {
			return out, err
		}
		identity, err = memberAttachExternalTx(ctx, tx, f.TenantId, out.Member, p, private.Identity)
		if err != nil {
			return out, err
		}
	} else {
		out.Member, out.Restored, err = memberLoginMemberTx(ctx, tx, f.TenantId, identity.MemberId)
		if err != nil {
			return out, err
		}
	}
	out.Version, err = systemsession.EnsureMemberSessionVersionTx(ctx, tx, f.TenantId, out.Member.Id)
	if err != nil {
		return out, err
	}
	out.Source = memberSessionSource{Method: "social", IdentityID: identity.Id, ProviderID: p.Row.Id, IdentityVersion: identity.SecurityVersion, SourceVersion: p.Row.SecurityVersion, AppVersion: p.App.SecurityVersion, Scene: f.Scene}
	if identity.UpstreamGrantId > 0 {
		if _, err = memberUpstreamGrantTx(ctx, tx, p, private.Identity, false); err != nil {
			return out, err
		}
	}
	if err = pgmodel.RequireOne(dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: f.TenantId, Id: identity.Id, Status: "active"}).Data(do.TenantMemberIdentity{LastAuthenticatedAt: gtime.Now(), LastProviderId: p.Row.Id}).Update()); err != nil {
		return out, err
	}
	if err = pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: f.TenantId, Id: out.Member.Id}).Data(do.TenantMember{LastLoginAt: gtime.Now()}).Update()); err != nil {
		return out, err
	}
	if err = memberAuthAuditTx(ctx, tx, f.TenantId, out.Member.Id, identity.Id, p.Row.Provider, "login", "success"); err != nil {
		return out, err
	}
	return out, s.finishFlowTx(ctx, tx, f)
}
func (s *MemberAuthService) finishFlowTx(ctx context.Context, tx gdb.TX, f entity.TenantMemberOauthFlow) error {
	return pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: f.TenantId, Id: f.Id, Status: f.Status}).Data(do.TenantMemberOauthFlow{Status: "completed", PrivateCipher: "", ResultHash: ""}).Update())
}
