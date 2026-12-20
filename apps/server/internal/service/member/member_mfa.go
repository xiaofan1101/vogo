package member

import (
	"context"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/accountmfa"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membersessions "vogo/internal/service/member/sessioncache"
	"vogo/internal/service/notification/inbox"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
)

// 会员管理二次验证的动态码尝试次数：同一会员每 5 分钟最多 5 次（开启、关闭、换恢复码共用），与后台核对当前密码的限额相同。
const (
	memberMfaManageLimit         = 5
	memberMfaManageWindowSeconds = 300
)

// memberMfaSubject 返回会员的二次验证主体：密文绑定加了前缀的租户和会员 ID，不能与后台账号的密文互换。
func memberMfaSubject(member entity.TenantMember) systemcredential.MfaSubject {
	return systemcredential.MfaSubject{
		AADTenant:        systemcredential.MemberMfaTenant(member.TenantId),
		Id:               member.Id,
		MfaSecret:        member.MfaSecret,
		MfaEnabledAt:     member.MfaEnabledAt,
		MfaLastUsedStep:  member.MfaLastUsedStep,
		MfaRecoveryCodes: member.MfaRecoveryCodes,
	}
}

func updateMemberMfaTx(ctx context.Context, tx gdb.TX, tenant string, memberID int64, data g.Map) error {
	return pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: memberID}).Data(data).Update())
}

// withPortalMemberMfa 在租户事务里锁住当前会员并执行 fn；会话失效时返回会话过期。
func withPortalMemberMfa(ctx context.Context, auth model.MemberPortalAuthenticatedInput, fn func(context.Context, gdb.TX, entity.TenantMember) error) error {
	return tenancy.Service().WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, auth, true)
		if err != nil {
			return err
		}
		return fn(ctx, tx, member)
	})
}

// TenantMfaRequiredTx 即使已有单账号要求，也要单独返回租户策略，避免把租户策略误显示成个人开关。
func TenantMfaRequiredTx(ctx context.Context, tx gdb.TX, tenant string) bool {
	return configSvc.RuntimeBoolForTenantTx(ctx, tx, tenant, systemconfig.MemberMfaRequiredKey, false)
}

// MfaStatus 返回当前会员的二次验证状态和剩余恢复码个数。
func (s *MemberAuthService) MfaStatus(ctx context.Context, auth model.MemberPortalAuthenticatedInput) (*model.MemberMfaStatus, error) {
	var out model.MemberMfaStatus
	err := withPortalMemberMfa(ctx, auth, func(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
		subject := memberMfaSubject(member)
		out = model.MemberMfaStatus{Required: member.MfaRequired || TenantMfaRequiredTx(ctx, tx, member.TenantId), Enabled: subject.Enabled(), RecoveryCodesLeft: len(subject.RecoveryHashes())}
		return nil
	})
	return &out, err
}

// MfaSetup 生成新的 TOTP 密钥并保存为待确认的绑定，返回验证器扫码用的链接和可手动输入的密钥。
// 用一次动态码确认（MfaEnable）后才真正开启；已开启时要先关闭才能换绑。
func (s *MemberAuthService) MfaSetup(ctx context.Context, auth model.MemberPortalAuthenticatedInput) (*model.MemberMfaSetup, error) {
	var out model.MemberMfaSetup
	err := withPortalMemberMfa(ctx, auth, func(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
		if memberMfaSubject(member).Enabled() {
			return memberAuthError("member_auth.mfa_already_enabled")
		}
		secret, sealed, err := systemcredential.NewMfaSecret(ctx, systemcredential.MemberMfaTenant(member.TenantId), member.Id)
		if err != nil {
			return err
		}
		data := systemcredential.ClearedMfaColumns()
		data[dao.TenantMember.Columns().MfaSecret] = sealed
		if err := updateMemberMfaTx(ctx, tx, member.TenantId, member.Id, data); err != nil {
			return err
		}
		issuer := strings.TrimSpace(s.configSvc.RuntimeStringForTenantTx(ctx, tx, member.TenantId, systemconfig.BrandSystemNameKey, "Vogo"))
		if issuer == "" {
			issuer = "Vogo"
		}
		account := member.Username
		out = model.MemberMfaSetup{OtpauthURI: accountmfa.KeyURI(issuer, account, secret), Secret: accountmfa.EncodeSecret(secret), Issuer: issuer, Account: account}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// MfaEnable 用一次动态码确认待绑定的密钥并开启二次验证，返回 10 个恢复码（只显示这一次，服务端只存哈希）。
func (s *MemberAuthService) MfaEnable(ctx context.Context, auth model.MemberPortalAuthenticatedInput, code string) ([]string, error) {
	if err := memberAuthRate(ctx, auth.TenantId, "mfa-manage", strconv.FormatInt(auth.MemberId, 10), memberMfaManageLimit, memberMfaManageWindowSeconds); err != nil {
		return nil, err
	}
	var codes []string
	err := withPortalMemberMfa(ctx, auth, func(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
		subject := memberMfaSubject(member)
		if subject.Enabled() {
			return memberAuthError("member_auth.mfa_already_enabled")
		}
		if subject.MfaSecret == "" {
			return memberAuthError("member_auth.mfa_setup_required")
		}
		data, ok, err := systemcredential.MatchMfaTotp(ctx, subject, strings.TrimSpace(code))
		if err != nil {
			return err
		}
		if !ok {
			return memberAuthError("member_auth.mfa_code_invalid")
		}
		plain, hashes, err := systemcredential.NewMfaRecoveryCodes(ctx, subject.AADTenant, member.Id)
		if err != nil {
			return err
		}
		columns := dao.TenantMember.Columns()
		data[columns.MfaEnabledAt] = gtime.Now()
		data[columns.MfaRecoveryCodes] = hashes
		if err := updateMemberMfaTx(ctx, tx, member.TenantId, member.Id, data); err != nil {
			return err
		}
		codes = plain
		return memberAuthAuditTx(ctx, tx, member.TenantId, member.Id, 0, "", "mfa_enabled", "self_service")
	})
	return codes, err
}

// MfaDisable 关闭二次验证：要提交一个动态码或恢复码，证明验证器（或恢复码）还在本人手里。关闭后让其他会话失效。
func (s *MemberAuthService) MfaDisable(ctx context.Context, auth model.MemberPortalAuthenticatedInput, code string) error {
	if err := memberAuthRate(ctx, auth.TenantId, "mfa-manage", strconv.FormatInt(auth.MemberId, 10), memberMfaManageLimit, memberMfaManageWindowSeconds); err != nil {
		return err
	}
	err := withPortalMemberMfa(ctx, auth, func(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
		if member.MfaRequired || TenantMfaRequiredTx(ctx, tx, member.TenantId) {
			return memberAuthError("access.mfa_setup_required")
		}
		subject := memberMfaSubject(member)
		if !subject.Enabled() {
			return memberAuthError("member_auth.mfa_not_enabled")
		}
		_, _, ok, err := systemcredential.MatchMfaCode(ctx, subject, code, true)
		if err != nil {
			return err
		}
		if !ok {
			return memberAuthError("member_auth.mfa_code_invalid")
		}
		if err := updateMemberMfaTx(ctx, tx, member.TenantId, member.Id, systemcredential.ClearedMfaColumns()); err != nil {
			return err
		}
		if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, member.TenantId, member.Id); err != nil {
			return err
		}
		return memberAuthAuditTx(ctx, tx, member.TenantId, member.Id, 0, "", "mfa_disabled", "self_service")
	})
	if err == nil {
		membersessions.Cleanup(ctx, auth.TenantId, auth.MemberId)
	}
	return err
}

// MfaRegenerateRecoveryCodes 用动态码确认后作废全部旧恢复码，返回新的 10 个（只显示这一次）。
func (s *MemberAuthService) MfaRegenerateRecoveryCodes(ctx context.Context, auth model.MemberPortalAuthenticatedInput, code string) ([]string, error) {
	if err := memberAuthRate(ctx, auth.TenantId, "mfa-manage", strconv.FormatInt(auth.MemberId, 10), memberMfaManageLimit, memberMfaManageWindowSeconds); err != nil {
		return nil, err
	}
	var codes []string
	err := withPortalMemberMfa(ctx, auth, func(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
		subject := memberMfaSubject(member)
		if !subject.Enabled() {
			return memberAuthError("member_auth.mfa_not_enabled")
		}
		data, ok, err := systemcredential.MatchMfaTotp(ctx, subject, strings.TrimSpace(code))
		if err != nil {
			return err
		}
		if !ok {
			return memberAuthError("member_auth.mfa_code_invalid")
		}
		plain, hashes, err := systemcredential.NewMfaRecoveryCodes(ctx, subject.AADTenant, member.Id)
		if err != nil {
			return err
		}
		data[dao.TenantMember.Columns().MfaRecoveryCodes] = hashes
		if err := updateMemberMfaTx(ctx, tx, member.TenantId, member.Id, data); err != nil {
			return err
		}
		codes = plain
		return memberAuthAuditTx(ctx, tx, member.TenantId, member.Id, 0, "", "mfa_recovery_codes_regenerated", "self_service")
	})
	return codes, err
}

// ResetMfa 是商家后台「会员管理」的「重置二次验证」：会员丢了验证器又没有恢复码时使用。与重置会员密码相同的数据范围检查；
// 清空后让该会员的全部会话失效，并给会员发一条站内消息。会员没有二次验证时什么也不做。
func (s *MemberService) ResetMfa(ctx context.Context, id int64, operatorCode string) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	if id <= 0 {
		return inputerror.Invalid("member.member_required")
	}
	// 在读事务外探测。管理员复核成功后重新加锁和检查范围，不能误删并发创建的绑定。
	read := func(ctx context.Context, tx gdb.TX, lock bool) (bool, error) {
		if err := checkMemberDataScopeTx(ctx, tx, id); err != nil {
			return false, err
		}
		var member entity.TenantMember
		m := dao.TenantMember.Ctx(ctx).TX(tx).Fields("id,mfa_secret,mfa_enabled_at,mfa_recovery_codes").Where(do.TenantMember{TenantId: tenantId, Id: id})
		if lock {
			m = m.LockUpdate()
		}
		if err := m.Scan(&member); err != nil && !pgmodel.IsNoRows(err) {
			return false, err
		}
		if member.Id == 0 {
			return false, inputerror.Invalid("member.not_found")
		}
		return memberMfaSubject(member).HasMfaData(), nil
	}
	var checked bool
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		checked, err = read(ctx, tx, false)
		return err
	})
	if err != nil {
		return err
	}
	if checked {
		if err = systemconfig.CheckMfaRequirement(ctx); err != nil {
			return err
		}
	}
	if err = protection.VerifyOperatorCode(ctx, operatorCode); err != nil {
		return err
	}
	cleared := false
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		hasData, err := read(ctx, tx, true)
		if err != nil || !hasData {
			return err
		}
		if !checked {
			return inputerror.Invalid("auth.mfa_not_supported")
		}
		if err := updateMemberMfaTx(ctx, tx, tenantId, id, systemcredential.ClearedMfaColumns()); err != nil {
			return err
		}
		if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, tenantId, id); err != nil {
			return err
		}
		if err := memberAuthAuditTx(ctx, tx, tenantId, id, 0, "", "mfa_reset", "admin"); err != nil {
			return err
		}
		cleared = true
		return recordMemberSecurityNoticeTx(ctx, tx, tenantId, id, inbox.SystemText{TitleKey: "inbox.member_mfa_reset_title", ContentKey: "inbox.member_mfa_reset_content"})
	})
	if err == nil && cleared {
		membersessions.Cleanup(ctx, tenantId, id)
	}
	return err
}
