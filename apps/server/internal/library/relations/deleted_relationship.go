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
		query := relation.Query(ctx).TX(tx).Where("tenant_id", tenantID).Where(relation.Column, id)
		if _, err := query.Data(relation.Stamp(actor, batch)).Update(); err != nil {
			return err
		}
		if _, err := query.Delete(); err != nil {
			return err
		}
	}
	return nil
}
