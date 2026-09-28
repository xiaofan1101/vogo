package relations

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/dao"
	"vogo/internal/model/do"
)

// SoftDeletePermissionRelationsTx stamps only active bindings. Independent
// unbindings and previous deletion batches must never join the current batch.
func SoftDeletePermissionRelationsTx(ctx context.Context, tx gdb.TX, tenantID, parent string, id, actor, batch int64) error {
	if tenantID == "" || id <= 0 || batch <= 0 {
		return gerror.New("关联删除上下文无效")
	}
	type mutation struct {
		query *gdb.Model
		data  any
	}
	var items []mutation
	switch parent {
	case "admin_notice":
		items = []mutation{{dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenantID, NoticeId: id}), do.AdminNoticeRecipient{DeletedBy: actor, DeleteBatchId: batch}}}
	case "tenant_member_notice":
		items = []mutation{{dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Where(do.TenantMemberNoticeRecipient{TenantId: tenantID, NoticeId: id}), do.TenantMemberNoticeRecipient{DeletedBy: actor, DeleteBatchId: batch}}}
	case "agent_runtime_environment":
		items = []mutation{{dao.AgentConfiguration.Ctx(ctx).TX(tx).Where(do.AgentConfiguration{TenantId: tenantID, RuntimeEnvironmentId: id}), do.AgentConfiguration{DeletedBy: actor, DeleteBatchId: batch}}}
	case "job_definition":
		items = []mutation{{dao.JobDependency.Ctx(ctx).TX(tx).Where("tenant_id=? AND (parent_job_id=? OR child_job_id=?)", tenantID, id, id), do.JobDependency{DeletedBy: actor, DeleteBatchId: batch}}}
	case "admin_user":
		items = []mutation{
			{dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: tenantID, UserId: id}), do.AdminUserRole{DeletedBy: actor, DeleteBatchId: batch}},
			{dao.AdminUserDataScope.Ctx(ctx).TX(tx).Where(do.AdminUserDataScope{TenantId: tenantID, UserId: id}), do.AdminUserDataScope{DeletedBy: actor, DeleteBatchId: batch}},
		}
	case "admin_role":
		items = []mutation{
			{dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: tenantID, RoleId: id}), do.AdminRoleMenu{DeletedBy: actor, DeleteBatchId: batch}},
			{dao.AdminRoleDept.Ctx(ctx).TX(tx).Where(do.AdminRoleDept{TenantId: tenantID, RoleId: id}), do.AdminRoleDept{DeletedBy: actor, DeleteBatchId: batch}},
			{dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: tenantID, RoleId: id}), do.AdminUserRole{DeletedBy: actor, DeleteBatchId: batch}},
		}
	case "admin_menu":
		items = []mutation{{dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: tenantID, MenuId: id}), do.AdminRoleMenu{DeletedBy: actor, DeleteBatchId: batch}}}
	case "tenant_member_menu":
		items = []mutation{{dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberGroupMenu{TenantId: tenantID, MenuId: id}), do.TenantMemberGroupMenu{DeletedBy: actor, DeleteBatchId: batch}}}
	case "admin_dept":
		items = []mutation{
			{dao.AdminRoleDept.Ctx(ctx).TX(tx).Where(do.AdminRoleDept{TenantId: tenantID, DeptId: id}), do.AdminRoleDept{DeletedBy: actor, DeleteBatchId: batch}},
			{dao.AdminUserDataScope.Ctx(ctx).TX(tx).Where(do.AdminUserDataScope{TenantId: tenantID, DeptId: id}), do.AdminUserDataScope{DeletedBy: actor, DeleteBatchId: batch}},
		}
	default:
		return gerror.New("不支持的权限关联主记录")
	}
	for _, item := range items {
		if _, err := item.query.Data(item.data).Update(); err != nil {
			return err
		}
		if _, err := item.query.Delete(); err != nil {
			return err
		}
	}
	return nil
}
