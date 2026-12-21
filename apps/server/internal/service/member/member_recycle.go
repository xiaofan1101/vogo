package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	recycleservice "vogo/internal/service/system/recycle"
)

func init() {
	recycleservice.RegisterDeletedRestoreHook("tenant_member", checkDeletedMemberRestorableTx)
}

// lockDeletedMemberTx 锁住回收站里的会员行；回收站已确认记录存在且已删除。会员不能彻底删除（user_id 永久保留），
// 回收站对会员只有恢复。
func lockDeletedMemberTx(ctx context.Context, tx gdb.TX, row gdb.Record) (entity.TenantMember, error) {
	var member entity.TenantMember
	err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: bizctx.TenantID(ctx), Id: row["id"].Int64()}).
		WhereNotNull("deleted_at").LockUpdate().Scan(&member)
	if err != nil && !pgmodel.IsNoRows(err) {
		return member, err
	}
	if member.Id == 0 {
		return member, inputerror.Invalid("member.record_changed")
	}
	return member, nil
}

// checkDeletedMemberRestorableTx 回收站恢复会员前检查：删除满保留年数、已清除个人数据的会员只剩匿名记录，不能恢复。
// 保留期内的会员资料和登录方式都在，恢复后照常使用；删除满 30 天、已释放的会员要先重新占用原来的账号名和登录方式。
func checkDeletedMemberRestorableTx(ctx context.Context, tx gdb.TX, row gdb.Record) error {
	member, err := lockDeletedMemberTx(ctx, tx, row)
	if err != nil {
		return err
	}
	if member.AnonymizedAt != nil {
		return inputerror.Invalid("member.restore_anonymized")
	}
	if member.ReleasedAt == nil {
		return nil
	}
	return reclaimReleasedMemberTx(ctx, tx, member)
}

// reclaimReleasedMemberTx 恢复已释放的会员前让它重新占用原来的账号名、联系电话、登录手机号和第三方账号（去掉释放时间）。
// 其中任何一项现在被别的会员用上就拒绝恢复，提示是哪一项，不自动改名、不解绑别人（2026-12-21 定）。检查之后被别人抢先
// 用上时由唯一索引拦下，提示相同。调用方已锁住会员行。
func reclaimReleasedMemberTx(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
	if err := releasedMemberValuesTakenTx(ctx, tx, member); err != nil {
		return err
	}
	tenant, id := member.TenantId, member.Id
	// do 对象的时间字段不能写入 NULL，沿用匿名结构体写法。
	unreleased := struct {
		ReleasedAt any `orm:"released_at"`
	}{}
	if err := pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: id}).
		WhereNotNull("released_at").Data(unreleased).Update()); err != nil {
		return releasedMemberTakenError(err)
	}
	if _, err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, MemberId: id}).
		WhereNotNull("released_at").Data(unreleased).Update(); err != nil {
		return releasedMemberTakenError(err)
	}
	if _, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: id}).
		WhereNotNull("released_at").Data(unreleased).Update(); err != nil {
		return releasedMemberTakenError(err)
	}
	return nil
}

// releasedMemberValuesTakenTx 查已释放会员原来的账号名、联系电话、登录手机号和第三方账号有没有被别的会员用上
// （别的会员没释放的记录，含回收站里删除不满 30 天的），按唯一索引的口径查。
func releasedMemberValuesTakenTx(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
	tenant, id := member.TenantId, member.Id
	others := func() *gdb.Model {
		return dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant}).WhereNull("released_at").WhereNot("id", id)
	}
	taken, err := others().Where("lower(username) = ?", strings.ToLower(member.Username)).Count()
	if err != nil {
		return err
	}
	if taken > 0 {
		return releasedMemberTakenKey("member.restore_username_taken")
	}
	if member.Phone != "" {
		if taken, err = others().Where(do.TenantMember{Phone: member.Phone}).WhereNot("phone", "").Count(); err != nil {
			return err
		}
		if taken > 0 {
			return releasedMemberTakenKey("member.restore_phone_taken")
		}
	}
	hashes, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: id}).
		WhereNotNull("released_at").WhereNot("status", "unlinked").Fields("phone_hash").Array()
	if err != nil {
		return err
	}
	if len(hashes) > 0 {
		taken, err = dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant}).WhereIn("phone_hash", hashes).
			WhereNot("status", "unlinked").WhereNull("released_at").Count()
		if err != nil {
			return err
		}
		if taken > 0 {
			return releasedMemberTakenKey("member.restore_login_phone_taken")
		}
	}
	var identities []entity.TenantMemberIdentity
	if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, MemberId: id}).
		WhereNotNull("released_at").WhereNot("status", "unlinked").Fields("provider, identity_namespace, subject").Scan(&identities); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	for _, identity := range identities {
		taken, err = dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, Provider: identity.Provider,
			IdentityNamespace: identity.IdentityNamespace, Subject: identity.Subject}).WhereNot("status", "unlinked").WhereNull("released_at").Count()
		if err != nil {
			return err
		}
		if taken > 0 {
			return releasedMemberTakenKey("member.restore_identity_taken")
		}
	}
	return nil
}

// releasedMemberTakenError 把重新占用时撞上唯一索引的报错换成对应的提示：检查之后被别人抢先用上了。
func releasedMemberTakenError(err error) error {
	switch {
	case isUniqueConstraint(err, "uk_tenant_member_username"):
		return releasedMemberTakenKey("member.restore_username_taken")
	case isUniqueConstraint(err, "uk_tenant_member_phone"):
		return releasedMemberTakenKey("member.restore_phone_taken")
	case isUniqueConstraint(err, "uk_member_phone_subject"):
		return releasedMemberTakenKey("member.restore_login_phone_taken")
	case isUniqueConstraint(err, "uk_member_identity_subject"):
		return releasedMemberTakenKey("member.restore_identity_taken")
	}
	return err
}

func releasedMemberTakenKey(key string) error {
	return inputerror.Invalid(key, i18n.Params{"days": memberDeletedReleaseDays})
}
