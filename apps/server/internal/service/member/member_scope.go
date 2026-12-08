package member

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	systemaccess "vogo/internal/service/system/access"
)

// applyMemberRowScope 让以会员为主体的子表列表（积分流水、资金流水、签到、登录日志、公告接收人）与会员列表同一口径：
// 只保留会员创建人在当前账号数据范围内的记录。全部数据范围不加条件；其他范围下没有对应会员的记录
// （例如账号不存在的失败登录）不可见。memberColumn 是子表里会员 ID 的列（带别名）。
func applyMemberRowScope(ctx context.Context, model *gdb.Model, tenantID, memberColumn string, scope systemaccess.DataScopeContext) *gdb.Model {
	if scope.Scope == systemaccess.DataScopeAll {
		return model
	}
	members := dao.TenantMember.Ctx(ctx).As("scope_member").Fields("scope_member.id").
		LeftJoin("admin_user scope_creator", "scope_creator.id = scope_member.created_by AND scope_creator.tenant_id = scope_member.tenant_id AND scope_creator.deleted_at IS NULL").
		Where("scope_member.tenant_id", tenantID)
	members = systemaccess.ApplyDataScopeModelCondition(members, systemaccess.DataScopeColumns{
		Alias: "scope_creator", UserIdColumn: "id", DeptIdColumn: "dept_id",
	}, scope)
	return model.WhereIn(memberColumn, members)
}
