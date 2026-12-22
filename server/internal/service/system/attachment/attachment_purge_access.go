package attachment

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
)

// 附件按上传人判断数据范围：附件列表与业务队列里永久删除申请的撤回、重试共用这一规则，保证两边范围一致。
const attachmentCreatorJoin = "creator.id = a.created_by AND creator.tenant_id = a.tenant_id AND creator.deleted_at IS NULL"

var attachmentCreatorScope = systemaccess.DataScopeColumns{Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"}

// AttachmentPurgeAccess 说明当前操作人对某个附件的永久删除申请能做什么。
type AttachmentPurgeAccess struct {
	// SystemGenerated 为真表示系统清理删除的生成文件（不进回收站），它的到期清理不能撤回。
	SystemGenerated bool
	// WithinDataScope 为真表示附件（包括回收站里的）在当前操作人的附件数据范围内。
	WithinDataScope bool
}

// AttachmentPurgeAccessTx 批量判断附件的永久删除申请能否由当前操作人撤回或重试；附件记录不存在时只有全部数据范围视为在范围内。
func AttachmentPurgeAccessTx(ctx context.Context, tx gdb.TX, tenantId string, ids []int64) (map[int64]AttachmentPurgeAccess, error) {
	ids = positiveUniqueAttachmentIDs(ids)
	result := make(map[int64]AttachmentPurgeAccess, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	generated, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().
		Where(do.SysAttachment{TenantId: tenantId, DeletedBy: SystemAttachmentDeleterID}).
		WhereNotNull("deleted_at").WhereIn("id", ids).Array("id")
	if err != nil {
		return nil, err
	}
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	// 全部数据范围覆盖一切，包括附件记录已不存在、无法按上传人判断的失败项，否则它们永远无法重试。
	if scope.Scope == systemaccess.DataScopeAll {
		for _, id := range ids {
			result[id] = AttachmentPurgeAccess{WithinDataScope: true}
		}
	}
	visible, err := systemaccess.ApplyDataScopeModelCondition(dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().As("a").
		LeftJoin("admin_user creator", attachmentCreatorJoin).
		Where("a.tenant_id", tenantId).WhereIn("a.id", ids), attachmentCreatorScope, scope).Array("a.id")
	if err != nil {
		return nil, err
	}
	for _, id := range generated {
		access := result[id.Int64()]
		access.SystemGenerated = true
		result[id.Int64()] = access
	}
	for _, id := range visible {
		access := result[id.Int64()]
		access.WithinDataScope = true
		result[id.Int64()] = access
	}
	return result, nil
}
