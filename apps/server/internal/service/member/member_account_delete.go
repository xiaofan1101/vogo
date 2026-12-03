package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/safelog"
	membersessions "vogo/internal/service/member/sessioncache"
	systemservice "vogo/internal/service/system"
	"vogo/utility"
)

// memberDeletedUsernamePrefix 注销后的账号名前缀：账号名改为 deleted_<用户ID>，原账号名可以重新注册。
const memberDeletedUsernamePrefix = "deleted_"

// memberPurgeAvatar 注销提交后永久删除会员头像附件；测试替换。
var memberPurgeAvatar = func(ctx context.Context, tenantId string, attachmentID int64) error {
	return systemservice.Attachment().PurgeUnreferencedForTenant(ctx, tenantId, attachmentID)
}

// DeleteAccount 会员自助注销，立即生效：核对并消费注销许可后，在一个事务里释放登录方式、作废进行中的验证、
// 删除登录记录、签到和收件记录，清零积分并匿名化、软删除会员；积分和资金流水保留。余额未结清时拒绝。
func (s *sMemberAuth) DeleteAccount(ctx context.Context, in model.MemberAccountDeleteInput) error {
	a := in.Auth
	if !Member().matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId) {
		return memberSessionExpiredError()
	}
	var avatarID int64
	err := withMemberAuthTenant(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, a, true)
		if err != nil {
			return err
		}
		if normalizeMemberIdentity(in.Username) != normalizeMemberIdentity(member.Username) {
			return inputerror.Invalid("输入的账号与当前登录的账号不一致")
		}
		grant, err := memberCheckOperationTx(ctx, tx, a, in.Grant, "delete_account")
		if err != nil {
			return err
		}
		// 许可核对通过后，在已加锁的会员行上复核余额：有余额时拒绝，许可不消费，结清后可以直接再提交。
		if member.Balance > 0 {
			return inputerror.Invalid("账户还有余额未结清，不能注销。请先联系商家结清余额后再注销账号")
		}
		if err := memberMarkOperationConsumedTx(ctx, tx, a.TenantId, grant.Id); err != nil {
			return err
		}
		avatarID = member.AvatarAttachmentId
		return deleteMemberAccountTx(ctx, tx, member)
	})
	if err != nil {
		return err
	}
	membersessions.Cleanup(ctx, a.TenantId, a.MemberId)
	if avatarID > 0 {
		// 头像删除失败不影响注销结果，只记录日志，由管理员在文件管理中处理。
		if err := memberPurgeAvatar(ctx, a.TenantId, avatarID); err != nil {
			g.Log().Warningf(ctx, "会员注销后删除头像失败 tenant=%s attachment_id=%d: %s", a.TenantId, avatarID, safelog.DiagnosticError(err))
		}
	}
	return nil
}

// deleteMemberAccountTx 执行注销的全部写入；调用方已锁住会员行并在会员认证锁内。
func deleteMemberAccountTx(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
	tenant, memberID := member.TenantId, member.Id
	if err := clearMemberPointsForDeletionTx(ctx, tx, member); err != nil {
		return err
	}
	if err := releaseMemberLoginMethodsTx(ctx, tx, tenant, memberID); err != nil {
		return err
	}
	if err := voidMemberPendingAuthTx(ctx, tx, tenant, memberID); err != nil {
		return err
	}
	if err := deleteMemberActivityTx(ctx, tx, tenant, memberID); err != nil {
		return err
	}
	if err := systemservice.BumpMemberSessionVersionTx(ctx, tx, tenant, memberID); err != nil {
		return err
	}
	return anonymizeDeletedMemberTx(ctx, tx, member)
}

// clearMemberPointsForDeletionTx 积分不为零时写一条清零流水；会员行的积分在匿名化时清零。
func clearMemberPointsForDeletionTx(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
	if member.Points <= 0 {
		return nil
	}
	return dbmodel.RequireOne(dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Data(do.TenantMemberPointsLog{Id: utility.GenID(), TenantId: member.TenantId, MemberId: member.Id,
		ChangeType: "account_deleted", Points: -member.Points, Balance: 0, Reason: "注销账号清零积分"}).Insert())
}

// releaseMemberLoginMethodsTx 释放第三方账号和登录手机号：在用的第三方账号按解绑处理（保留 Apple 撤销授权），
// 之后会员名下全部身份记录改为已解绑并清除外部账号标识、昵称、号码等个人数据，同一手机号和第三方账号可以注册新会员。
func releaseMemberLoginMethodsTx(ctx context.Context, tx gdb.TX, tenant string, memberID int64) error {
	var identities []entity.TenantMemberIdentity
	if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, MemberId: memberID, Status: "active"}).Fields(memberIdentityFields).Order("id").LockUpdate().Scan(&identities); err != nil {
		return err
	}
	for _, identity := range identities {
		p, err := memberProviderTx(ctx, tx, tenant, identity.LastProviderId, false, true)
		if err != nil {
			return err
		}
		if err = memberRevokeIdentityTx(ctx, tx, tenant, identity, p, "unlinked"); err != nil {
			return err
		}
	}
	if _, err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, MemberId: memberID}).Data(do.TenantMemberIdentity{
		Status: "unlinked", Subject: "", UnionSubject: "", DisplayName: "", CredentialCipher: "", SecurityVersion: gdb.Raw("security_version+1")}).Update(); err != nil {
		return err
	}
	_, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: memberID}).Data(do.TenantMemberPhoneIdentity{
		Status: "unlinked", PhoneCipher: "", PhoneHash: "", PhoneMasked: "", SecurityVersion: gdb.Raw("security_version+1")}).Update()
	return err
}

// voidMemberPendingAuthTx 作废进行中的短信验证、第三方授权和未用的操作许可，并清除其中的号码密文和授权私有状态。
func voidMemberPendingAuthTx(ctx context.Context, tx gdb.TX, tenant string, memberID int64) error {
	challenges := func() *gdb.Model {
		return dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, MemberId: memberID})
	}
	if _, err := challenges().WhereIn("status", []string{"active", "verified"}).Data(do.TenantMemberSmsChallenge{Status: "expired"}).Update(); err != nil {
		return err
	}
	if _, err := challenges().Data(do.TenantMemberSmsChallenge{PhoneCipher: "", CodeMac: "", OperationHash: ""}).Update(); err != nil {
		return err
	}
	flows := func() *gdb.Model {
		return dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: tenant, MemberId: memberID})
	}
	if _, err := flows().WhereNotIn("status", []string{"completed", "failed", "expired"}).Data(do.TenantMemberOauthFlow{Status: "expired"}).Update(); err != nil {
		return err
	}
	if _, err := flows().Data(do.TenantMemberOauthFlow{PrivateCipher: "", ResultHash: ""}).Update(); err != nil {
		return err
	}
	_, err := dao.TenantMemberOperationGrant.Ctx(ctx).TX(tx).Where(do.TenantMemberOperationGrant{TenantId: tenant, MemberId: memberID}).WhereNull("consumed_at").
		Data(do.TenantMemberOperationGrant{ConsumedAt: gtime.Now()}).Update()
	return err
}

// deleteMemberActivityTx 删除登录记录、签到、收件记录和认证审计，再记一条不含个人数据的注销记录。积分、资金流水保留。
func deleteMemberActivityTx(ctx context.Context, tx gdb.TX, tenant string, memberID int64) error {
	if _, err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Where(do.TenantMemberLoginLog{TenantId: tenant, MemberId: memberID}).Delete(); err != nil {
		return err
	}
	if _, err := dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Where(do.TenantMemberCheckin{TenantId: tenant, MemberId: memberID}).Delete(); err != nil {
		return err
	}
	if _, err := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMemberNoticeRecipient{TenantId: tenant, MemberId: memberID}).Delete(); err != nil {
		return err
	}
	if _, err := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: tenant, MemberId: memberID}).Delete(); err != nil {
		return err
	}
	return memberAuthAuditTx(ctx, tx, tenant, memberID, 0, "", "account_deleted", "self_service")
}

// anonymizeDeletedMemberTx 先软删除再匿名化：账号名唯一索引只约束未删除的会员，软删除后改名不会与在用账号冲突。
// 删除人留空：注销由会员本人操作，deleted_by 只记录后台管理员。
func anonymizeDeletedMemberTx(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
	where := do.TenantMember{TenantId: member.TenantId, Id: member.Id}
	if err := dbmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(where).Delete()); err != nil {
		return err
	}
	// do 对象的时间字段不能写入 NULL，沿用匿名结构体写法；邮箱验证时间要先于或与邮箱同时清空。
	if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(where).Data(struct {
		EmailVerifiedAt any `orm:"email_verified_at"`
		Birthday        any `orm:"birthday"`
	}{}).Update(); err != nil {
		return err
	}
	return dbmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(where).Data(do.TenantMember{
		Username:           memberDeletedUsernamePrefix + strings.ToLower(member.UserId),
		Phone:              "",
		Email:              "",
		Password:           gdb.Raw("NULL"),
		LocalLoginEnabled:  false,
		Nickname:           "",
		RealName:           "",
		Gender:             0,
		AvatarAttachmentId: gdb.Raw("NULL"),
		RegisterIp:         "",
		Remark:             "",
		Points:             0,
		DeletedBy:          gdb.Raw("NULL"),
	}).Update())
}
