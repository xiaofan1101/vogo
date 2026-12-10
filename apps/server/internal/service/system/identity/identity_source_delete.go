package identity

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
)

// identitySourceSyncedData 列出身份源同步或绑定后产生的数据；存在任一项时身份源只能停用。
var identitySourceSyncedData = []struct{ table, column string }{
	{"admin_external_identity", "source_id"},
	{"admin_identity_org_unit", "source_id"},
	{"admin_identity_role_grant", "source_id"},
	{"admin_user", "identity_source_id"},
	{"admin_dept", "identity_source_id"},
}

// Delete 删除停用且从未同步或绑定过数据的身份源，连同其角色映射、同步预览记录和登录票据。
// 已同步过账号或部门的身份源只能停用，避免目录账号和来源部门失去归属。
func (s *sIdentitySource) Delete(ctx context.Context, id int64) error {
	if err := identityPermission(ctx, "manage"); err != nil {
		return err
	}
	tenant := bizctx.TenantID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		source, err := sourceTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if source.Status == 1 {
			return inputerror.Invalid("identity.disable_before_delete")
		}
		for _, ref := range identitySourceSyncedData {
			// 回收站里的账号和部门同样属于该身份源，一并计入。
			count, err := tx.Model(ref.table).Unscoped().Where("tenant_id", tenant).Where(ref.column, id).Count()
			if err != nil {
				return err
			}
			if count > 0 {
				return inputerror.Invalid("identity.used_source_cannot_delete")
			}
		}
		return deleteIdentitySourceTx(ctx, tx, tenant, id)
	})
}

func deleteIdentitySourceTx(ctx context.Context, tx gdb.TX, tenant string, id int64) error {
	runIds, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, SourceId: id}).Fields("id").Array()
	if err != nil {
		return err
	}
	if len(runIds) > 0 {
		if _, err := dao.AdminIdentitySyncItem.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncItem{TenantId: tenant}).WhereIn("run_id", runIds).Delete(); err != nil {
			return err
		}
	}
	if _, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, SourceId: id}).Delete(); err != nil {
		return err
	}
	if _, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Where(do.AdminIdentityMapping{TenantId: tenant, SourceId: id}).Delete(); err != nil {
		return err
	}
	if _, err := dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: tenant, SourceId: id}).Delete(); err != nil {
		return err
	}
	// 一并删除的记录删完后，身份源不能再被任何数据以强关系引用（账号、部门、外部身份等上面已拒绝）。
	if err := relations.ValidateDeletedDataReferences(ctx, tx, "admin_identity_source", id, false); err != nil {
		return err
	}
	_, err = dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: id}).Delete()
	return err
}
