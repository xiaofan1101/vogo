package relations

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model/do"
)

// These two natural-key business relations use strings in active rows. A deletion
// snapshot preserves identity while allowing a new parent to reuse that name.
func SoftDeleteNaturalChildTx(ctx context.Context, tx gdb.TX, table string, id int64) error {
	var child, parent *gdb.Model
	var childColumn, parentColumn string
	switch table {
	case "sys_dict_data":
		child, parent = dao.SysDictData.Ctx(ctx), dao.SysDictType.Ctx(ctx)
		childColumn, parentColumn = "dict_type", "type"
	default:
		return inputerror.Invalid("relations.natural_key_unconfigured")
	}
	tenantID := bizctx.TenantID(ctx)
	child = child.TX(tx).Where("tenant_id", tenantID).Where("id", id)
	before, err := child.Fields("id," + childColumn).One()
	if err != nil {
		return err
	}
	if before.IsEmpty() {
		return inputerror.Invalid("relations.record_missing")
	}
	owner, err := parent.TX(tx).Where("tenant_id", tenantID).Where(parentColumn, before[childColumn].String()).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if owner.IsEmpty() {
		return inputerror.Invalid("relations.parent_missing")
	}
	locked, err := child.Where(childColumn, before[childColumn].String()).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if locked.IsEmpty() {
		return inputerror.Invalid("relations.changed")
	}
	// 字典项是回收站资源，代码生成的模块可以引用它：还有未删除的记录以强关系引用它时不删。目前只配置了字典项，表名照写。
	if err := ValidateDeletedDataReferences(ctx, tx, "sys_dict_data", id, true); err != nil {
		return err
	}
	data := do.SysDictData{DeletedBy: bizctx.UserID(ctx), DeleteParentId: owner["id"].Int64()}
	if _, err := child.Data(data).Update(); err != nil {
		return err
	}
	result, err := child.Delete()
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return inputerror.Invalid("relations.record_changed")
	}
	return nil
}
