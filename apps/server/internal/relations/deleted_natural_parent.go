package relations

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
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
	case "cms_block":
		child, parent = dao.CmsBlock.Ctx(ctx), dao.CmsPage.Ctx(ctx)
		childColumn, parentColumn = "page_slug", "slug"
	default:
		return inputerror.Invalid("未配置的自然键关联")
	}
	tenantID := bizctx.TenantID(ctx)
	child = child.TX(tx).Where("tenant_id", tenantID).Where("id", id)
	before, err := child.Fields("id," + childColumn).One()
	if err != nil {
		return err
	}
	if before.IsEmpty() {
		return inputerror.Invalid("记录不存在或已删除")
	}
	owner, err := parent.TX(tx).Where("tenant_id", tenantID).Where(parentColumn, before[childColumn].String()).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if owner.IsEmpty() {
		return inputerror.Invalid("原父记录不存在，不能保存可恢复关联")
	}
	locked, err := child.Where(childColumn, before[childColumn].String()).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if locked.IsEmpty() {
		return inputerror.Invalid("关联已变化，请刷新后重试")
	}
	var data any
	if table == "sys_dict_data" {
		data = do.SysDictData{DeletedBy: bizctx.UserID(ctx), DeleteParentId: owner["id"].Int64()}
	} else {
		data = do.CmsBlock{DeletedBy: bizctx.UserID(ctx), DeleteParentId: owner["id"].Int64()}
	}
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
		return inputerror.Invalid("记录状态已变化")
	}
	return nil
}
