package member

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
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
// 保留期内的会员资料和登录方式都在，恢复后照常使用。
func checkDeletedMemberRestorableTx(ctx context.Context, tx gdb.TX, row gdb.Record) error {
	member, err := lockDeletedMemberTx(ctx, tx, row)
	if err != nil {
		return err
	}
	if member.AnonymizedAt != nil {
		return inputerror.Invalid("member.restore_anonymized")
	}
	return nil
}
