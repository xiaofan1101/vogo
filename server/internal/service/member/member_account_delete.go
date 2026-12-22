package member

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membersessions "vogo/internal/service/member/sessioncache"
	systemsession "vogo/internal/service/system/session"
)

// DeleteAccount 会员自助注销，立即生效：核对并消费注销许可后只给会员打删除标记（删除人留空，表示本人注销），
// 作废进行中的验证、让全部会话失效。资料、积分、头像、登录方式和各类记录都不动：30 天冷静期内本人用原来的登录方式
// 重新登录即恢复；满 30 天由每日任务释放账号名、手机号和第三方账号，之后只能由商家在回收站恢复；满保留年数后由后台任务
// 清除个人数据。余额未结清时拒绝。
func (s *MemberAuthService) DeleteAccount(ctx context.Context, in model.MemberAccountDeleteInput) error {
	a := in.Auth
	if !s.memberSvc.matchPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId, a.SessionVersion) {
		return memberSessionExpiredError()
	}
	err := withMemberAuthTenant(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, a, true)
		if err != nil {
			return err
		}
		if normalizeMemberIdentity(in.Username) != normalizeMemberIdentity(member.Username) {
			return inputerror.Invalid("member.delete_account_mismatch")
		}
		grant, err := memberCheckOperationTx(ctx, tx, a, in.Grant, "delete_account")
		if err != nil {
			return err
		}
		// 许可核对通过后，在已加锁的会员行上复核余额：有余额时拒绝，许可不消费，结清后可以直接再提交。
		if member.Balance > 0 {
			return inputerror.Invalid("member.delete_balance_outstanding")
		}
		if err := memberMarkOperationConsumedTx(ctx, tx, a.TenantId, grant.Id); err != nil {
			return err
		}
		if err := softDeleteMemberTx(ctx, tx, a.TenantId, member.Id, 0); err != nil {
			return err
		}
		if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, a.TenantId, member.Id); err != nil {
			return err
		}
		return memberAuthAuditTx(ctx, tx, a.TenantId, member.Id, 0, "", "account_deleted", "self_service")
	})
	if err != nil {
		return err
	}
	membersessions.Cleanup(ctx, a.TenantId, a.MemberId)
	return nil
}

// softDeleteMemberTx 删除会员只打删除标记：作废进行中的验证和未用的许可，资料、积分、登录方式都不动，保留期内可以恢复
// （满 30 天释放账号名和登录方式后，原值没被别人用上才能恢复，见 reclaimReleasedMemberTx）。
// deletedBy 为 0 表示本人注销，deleted_by 留空；否则是删除会员的管理员。调用方已锁住会员行，并在同一事务里推进会话版本。
//
// 后台删除前检查引用：还有未删除的数据以强关系引用这个会员时不删（积分、余额流水、签到、登录日志、收件记录是历史引用，不拦）。
// 本人注销不做这项检查：注销是会员本人的权利，不能因为商家后台的数据被拦下，提示里也不能让会员看到后台有哪些数据；
// 注销只打删除标记，引用它的记录照样保留，本人在 30 天冷静期内登录即恢复。
func softDeleteMemberTx(ctx context.Context, tx gdb.TX, tenant string, memberID, deletedBy int64) error {
	if deletedBy > 0 {
		if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "tenant_member", memberID); err != nil {
			return err
		}
	}
	if err := voidMemberPendingAuthTx(ctx, tx, tenant, memberID); err != nil {
		return err
	}
	where := do.TenantMember{TenantId: tenant, Id: memberID}
	if deletedBy > 0 {
		if err := pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(where).Data(do.TenantMember{DeletedBy: deletedBy}).Update()); err != nil {
			return err
		}
	}
	return pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(where).Delete())
}

// memberSelfDeletedRestorable 判断已删除的会员能否由本人登录恢复：本人注销（删除人为空）、还在 30 天冷静期内（没释放）。
// 释放后原账号名、手机号可能已经给了别人，本人登录不再恢复，要商家在回收站恢复；后台删除的会员也要商家在回收站恢复，
// 本人登录不能撤销管理员的删除。已清除个人数据的一定已经释放过或资料已清空，同样不能恢复。
func memberSelfDeletedRestorable(member entity.TenantMember) bool {
	return member.DeletedAt != nil && member.DeletedBy == 0 && member.ReleasedAt == nil && member.AnonymizedAt == nil
}

// restoreSelfDeletedMemberTx 恢复本人注销的会员：去掉删除标记，资料、积分、登录方式都还在，恢复后照常使用。
func restoreSelfDeletedMemberTx(ctx context.Context, tx gdb.TX, tenant string, memberID int64) error {
	if err := pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: memberID}).
		WhereNotNull("deleted_at").WhereNull("deleted_by").WhereNull("released_at").WhereNull("anonymized_at").
		Data(struct {
			DeletedAt any `orm:"deleted_at"`
		}{}).Update()); err != nil {
		return err
	}
	return memberAuthAuditTx(ctx, tx, tenant, memberID, 0, "", "account_restored", "self_service")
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
