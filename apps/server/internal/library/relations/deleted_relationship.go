package relations

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	recyclecatalog "vogo/internal/library/recyclecatalog"
)

// SoftDeletePermissionRelationsTx stamps only active bindings. Independent
// unbindings and previous deletion batches must never join the current batch.
//
// 连带删除的从属记录只按回收站目录的从属关系登记（recyclecatalog.DeletedPermissionRelations）：连带删除、按批次恢复和
// 删除前对从属记录的引用检查用同一份登记，不会出现删了却没登记、没检查的从属记录。调用前要先做引用检查
// （RestrictDeletedDataChildrenTx 或 ValidateDeletedDataReferences）：检查要看到还没删除的从属记录。
func SoftDeletePermissionRelationsTx(ctx context.Context, tx gdb.TX, tenantID, parent string, id, actor, batch int64) error {
	if tenantID == "" || id <= 0 || batch <= 0 {
		return gerror.New("关联删除上下文无效")
	}
	owned := recyclecatalog.DeletedPermissionRelations(parent)
	if len(owned) == 0 {
		return gerror.New("不支持的权限关联主记录")
	}
	for _, relation := range owned {
		// 删除时间、删除人和删除批次在同一条 UPDATE 里写：ORM 的 Delete 只写删除时间，先写批次再 Delete 每行要改两遍。
		// 仍经 ORM：租户、外键列和未删除（deleted_at IS NULL）条件照常带上，有 updated_at 的表由 GoFrame 自动刷新。
		if _, err := relation.Query(ctx).TX(tx).Where("tenant_id", tenantID).Where(relation.Column, id).
			Data(softDeleteStamp, actor, batch).Update(); err != nil {
			return err
		}
	}
	return nil
}

// softDeleteStamp 是连带软删除写入的列。删除时间用数据库的 now()（本事务开始的时间），恢复只认删除批次，不比对删除时间。
const softDeleteStamp = "deleted_at=now(),deleted_by=?,delete_batch_id=?"
