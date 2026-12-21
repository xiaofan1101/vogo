package member

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membersessions "vogo/internal/service/member/sessioncache"
	smsservice "vogo/internal/service/sms"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/snowflake"
)

func memberVerifiedSMSTx(ctx context.Context, tx gdb.TX, tenant string, id int64, grant string) (entity.TenantMemberSmsChallenge, memberSMSPrivate, error) {
	c, err := memberSMSChallengeTx(ctx, tx, tenant, id)
	var private memberSMSPrivate
	if err != nil {
		return c, private, err
	}
	if c.Status != "verified" || !memberoauth.ValidChallenge(grant) || !memberoauth.Equal(c.OperationHash, memberoauth.Hash(grant)) {
		return c, private, memberAuthError("member_auth.sms_code_invalid_or_expired")
	}
	cfg, err := memberSMSConfigTx(ctx, tx, tenant)
	if err != nil {
		return c, private, err
	}
	if !cfg.Enabled || cfg.ConfigVersion != c.ConfigVersion {
		return c, private, memberAuthError("member_auth.sms_login_disabled")
	}
	keyVersion, err := memberPhoneKeyVersion(ctx)
	if err != nil {
		return c, private, err
	}
	if c.KeyVersion != keyVersion {
		return c, private, memberAuthError("member_auth.sms_code_invalid_or_expired")
	}
	err = memberOpen(ctx, tenant, c.Id, "sms-phone", c.PhoneCipher, &private)
	return c, private, err
}
func memberFinishSMSTx(ctx context.Context, tx gdb.TX, c entity.TenantMemberSmsChallenge) error {
	return pgmodel.RequireOne(dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: c.TenantId, Id: c.Id, Status: "verified"}).Data(do.TenantMemberSmsChallenge{Status: "completed", OperationHash: "", PhoneCipher: "", CodeMac: ""}).Update())
}

func memberContactConflictTx(ctx context.Context, tx gdb.TX, tenant, phone string, exclude int64) error {
	aliases := []string{phone, strings.TrimPrefix(phone, "+")}
	// Contact forms accept domestic and international notation. Require account proof for either representation.
	if strings.HasPrefix(phone, "+86") {
		aliases = append(aliases, strings.TrimPrefix(phone, "+86"))
	}
	var existing []entity.TenantMember
	// 删除不满 30 天的会员也占用联系电话：冷静期内可以恢复，不能让新会员拿走；满 30 天释放后不再占用（uk_tenant_member_phone 同口径）。
	q := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant}).WhereNot("phone", "").WhereNull("released_at").WhereIn("regexp_replace(phone, '[^+0-9]', '', 'g')", aliases).Fields("id").Limit(2).LockUpdate()
	if exclude > 0 {
		q = q.WhereNot("id", exclude)
	}
	if err := q.Scan(&existing); err != nil {
		return err
	}
	if len(existing) > 0 {
		return memberAuthError("member_auth.existing_account_verification_required")
	}
	return nil
}
func memberAttachPhoneTx(ctx context.Context, tx gdb.TX, tenant string, memberID int64, c entity.TenantMemberSmsChallenge, phone string) (entity.TenantMemberPhoneIdentity, error) {
	id := snowflake.GenID()
	cipher, err := memberSeal(ctx, tenant, id, "login-phone", phone)
	if err != nil {
		return entity.TenantMemberPhoneIdentity{}, err
	}
	row := entity.TenantMemberPhoneIdentity{Id: id, TenantId: tenant, MemberId: memberID, PhoneHash: c.PhoneHash, SecurityVersion: 1, Status: "active", PhoneMasked: smsservice.MaskSMSPhone(phone)}
	err = pgmodel.RequireOne(dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Data(do.TenantMemberPhoneIdentity{Id: id, TenantId: tenant, MemberId: memberID, PhoneCipher: cipher, PhoneHash: c.PhoneHash, HashKeyVersion: c.KeyVersion, PhoneMasked: row.PhoneMasked, Status: "active", VerifiedAt: gtime.Now(), SecurityVersion: 1}).Insert())
	return row, err
}

func (s *MemberAuthService) SMSRegister(ctx context.Context, in model.MemberSMSConfirmInput) (*model.MemberAuthResult, error) {
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return nil, err
	}
	if !memberoauth.ValidChallenge(in.Verifier) {
		return nil, memberAuthError("member_auth.registration_confirmation_required")
	}
	consent := memberLegalConsent{Agreed: in.Confirm, TermsVersion: in.TermsVersion, PrivacyVersion: in.PrivacyVersion}
	if !consent.given() {
		return nil, memberAuthError("member_auth.legal_consent_required")
	}
	var member entity.TenantMember
	var restore bool
	var version int64
	var source memberSessionSource
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		cfg, err := memberSMSConfigTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if !cfg.Enabled || !cfg.AllowRegistration {
			return memberAuthError("member_auth.registration_disabled")
		}
		c, private, err := memberVerifiedSMSTx(ctx, tx, tenant, in.ChallengeID, in.Grant)
		if err != nil {
			return err
		}
		if c.Purpose != "login" || !memberoauth.Equal(c.BrowserChallenge, memberoauth.Hash(in.Verifier)) {
			return memberAuthError("member_auth.sms_code_invalid_or_expired")
		}
		var identity entity.TenantMemberPhoneIdentity
		if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, PhoneHash: c.PhoneHash}).WhereNot("status", "unlinked").WhereNull("released_at").Fields("id,member_id,status,security_version").Scan(&identity); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if identity.Id > 0 {
			if identity.Status != "active" {
				return memberAuthError("member_auth.identity_unavailable")
			}
			member, restore, err = memberLoginMemberTx(ctx, tx, tenant, identity.MemberId)
			if err != nil {
				return err
			}
		} else {
			if err := memberContactConflictTx(ctx, tx, tenant, private.Phone, 0); err != nil {
				return err
			}
			var legal memberLegalAcceptance
			legal, err = memberLegalAcceptanceTx(ctx, tx, tenant, consent)
			if err != nil {
				return err
			}
			member, err = memberCreatePasswordlessTx(ctx, tx, tenant, "", private.Phone, legal)
			if err != nil {
				return err
			}
			identity, err = memberAttachPhoneTx(ctx, tx, tenant, member.Id, c, private.Phone)
			if err != nil {
				return err
			}
			if err = memberAuthAuditTx(ctx, tx, tenant, member.Id, identity.Id, "sms", "register", "success"); err != nil {
				return err
			}
		}
		version, err = systemsession.EnsureMemberSessionVersionTx(ctx, tx, tenant, member.Id)
		if err != nil {
			return err
		}
		source = memberSessionSource{Method: "sms", IdentityID: identity.Id, IdentityVersion: identity.SecurityVersion, SourceVersion: cfg.SecurityVersion, Scene: "web"}
		return memberFinishSMSTx(ctx, tx, c)
	})
	if err != nil {
		return nil, err
	}
	return beginMemberLogin(ctx, tenant, member, version, source, restore)
}

func (s *MemberAuthService) PhoneChange(ctx context.Context, in model.MemberCredentialInput) error {
	a := in.Auth
	if !s.memberSvc.matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
		return memberSessionExpiredError()
	}
	if in.Action != "bind_phone" && in.Action != "change_phone" && in.Action != "unbind_phone" {
		return memberAuthError("member_auth.invalid_auth_action")
	}
	err := withMemberAuthTenant(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		// Shared ordering with SMS send/verification: configuration, challenge, member, identity.
		if _, err := memberSMSConfigTx(ctx, tx, a.TenantId); err != nil {
			return err
		}
		var challenge entity.TenantMemberSmsChallenge
		var private memberSMSPrivate
		if in.Action != "unbind_phone" {
			var err error
			challenge, private, err = memberVerifiedSMSTx(ctx, tx, a.TenantId, in.PhoneChallengeID, in.NewGrant)
			if err != nil {
				return err
			}
			if challenge.Purpose != in.Action || challenge.MemberId != a.MemberId || challenge.SessionVersion != a.SessionVersion || !memberoauth.Equal(challenge.SessionHash, memberoauth.Hash(a.SessionId)) {
				return memberAuthError("member_auth.sms_code_invalid_or_expired")
			}
		}
		if _, err := validatePortalMemberTx(ctx, tx, a, true); err != nil {
			return err
		}
		grant, err := memberConsumeOperationTx(ctx, tx, a, in.Grant, in.Action)
		if err != nil {
			return err
		}
		var old entity.TenantMemberPhoneIdentity
		if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: a.TenantId, MemberId: a.MemberId, Status: "active"}).Fields("id,security_version,phone_hash").LockUpdate().Scan(&old); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if in.Action == "bind_phone" && old.Id > 0 {
			return memberAuthError("member_auth.phone_already_bound")
		}
		if in.Action != "bind_phone" && old.Id == 0 {
			return memberAuthError("member_auth.phone_not_bound")
		}
		if in.Action == "unbind_phone" && grant.SourceKind == "sms" && grant.SourceId == old.Id {
			return memberAuthError("member_auth.last_login_method")
		}
		if in.Action != "unbind_phone" {
			if old.Id > 0 && old.PhoneHash == challenge.PhoneHash {
				return memberAuthError("member_auth.phone_already_bound")
			}
			if err := memberContactConflictTx(ctx, tx, a.TenantId, private.Phone, a.MemberId); err != nil {
				return err
			}
		}
		if old.Id > 0 {
			if err := pgmodel.RequireOne(dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: a.TenantId, Id: old.Id, Status: "active"}).Data(do.TenantMemberPhoneIdentity{Status: "unlinked", SecurityVersion: old.SecurityVersion + 1}).Update()); err != nil {
				return err
			}
		}
		if in.Action != "unbind_phone" {
			if _, err := memberAttachPhoneTx(ctx, tx, a.TenantId, a.MemberId, challenge, private.Phone); err != nil {
				return err
			}
			if err := memberFinishSMSTx(ctx, tx, challenge); err != nil {
				return err
			}
		}
		if err := memberAuthAuditTx(ctx, tx, a.TenantId, a.MemberId, old.Id, "sms", in.Action, "success"); err != nil {
			return err
		}
		return systemsession.BumpMemberSessionVersionTx(ctx, tx, a.TenantId, a.MemberId)
	})
	if err == nil {
		membersessions.Cleanup(ctx, a.TenantId, a.MemberId)
	}
	return err
}

func memberSMSExpiry(expiry *gtime.Time) int {
	if expiry == nil {
		return 0
	}
	return max(0, int(time.Until(expiry.Time).Seconds()))
}
