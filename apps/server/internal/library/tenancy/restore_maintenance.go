package tenancy

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
)

// 租户维护状态：2026-12-15 维护人定，租户在恢复数据期间（恢复回原租户、从备份恢复会员资料）进入维护，只能看、不能改，
// 恢复结束自动解除。状态记在 public.tenant_maintenance（一个租户最多一条），由恢复任务进入和解除（service/tenant/backup）。
// 这里放各处共用的判断：
//   - 请求：每个请求本来就要读一次租户信息（后台的请求事务在 middleware.TenantResolver；会员门户、开放接口和后台不走请求事务的
//     接口改数据前都要经 WithTenantContext 开租户事务，在 GetTenantScope），在那条查询里用 RestoringColumn 一起带出是否在维护中，
//     不另外查库、不缓存；写请求（bizctx.WriteRequest）遇到维护中的租户用 RejectRestoringWrite 拒绝。维护的进入和解除提交后，
//     各 Server 的下一个请求就看到。
//   - 后台任务：选租户时用 NotRestoringCondition 或 ListWritableTenantScopes 排除维护中的租户，解除后下一轮自动继续。

// RestoringColumn 返回读 public.tenant 时一起带出「是否在维护中」的列（别名 restoring），idColumn 是外层查询里租户行的
// 租户号列（没有别名时写 tenant.id）。
func RestoringColumn(idColumn string) string {
	return "EXISTS (SELECT 1 FROM public.tenant_maintenance m WHERE m.tenant_id = " + idColumn + ") AS restoring"
}

// NotRestoringCondition 返回「这个租户不在维护中」的 SQL 条件，column 是外层查询里的租户号列。
func NotRestoringCondition(column string) string {
	return "NOT EXISTS (SELECT 1 FROM public.tenant_maintenance m WHERE m.tenant_id = " + column + ")"
}

// RestoringError 是租户在恢复数据期间拒绝写操作的报错。
func RestoringError() error {
	return inputerror.New(consts.CodeNoPermission, "tenancy.tenant_restoring")
}

// RejectRestoringWrite 在租户维护中（restoring 由读租户信息的查询一起带出）且这次请求是写请求时返回 RestoringError；
// 读请求、登录退出这类请求和后台任务照常。
func RejectRestoringWrite(ctx context.Context, restoring bool) error {
	if restoring && bizctx.WriteRequest(ctx) {
		return RestoringError()
	}
	return nil
}

// IsRestoring 查一个租户现在是否在维护中。给后台任务在动手前判断用；请求在读租户信息时一起带出，不调用它。
func IsRestoring(ctx context.Context, tenantId string) (bool, error) {
	return pgmodel.Public(ctx, dao.TenantMaintenance).Where(do.TenantMaintenance{TenantId: tenantId}).Exist()
}

// IsRestoringTx 同 IsRestoring，在调用方的事务里查。
func IsRestoringTx(ctx context.Context, tx gdb.TX, tenantId string) (bool, error) {
	return pgmodel.PublicTX(ctx, tx, dao.TenantMaintenance).Where(do.TenantMaintenance{TenantId: tenantId}).Exist()
}

// RestoringTenantIds 返回现在维护中的全部租户号：后台任务一轮里要反复判断时先读一次（维护记录很少，整表读）。
func RestoringTenantIds(ctx context.Context) (map[string]bool, error) {
	values, err := pgmodel.Public(ctx, dao.TenantMaintenance).Fields(dao.TenantMaintenance.Columns().TenantId).Array()
	if err != nil {
		return nil, err
	}
	result := make(map[string]bool, len(values))
	for _, value := range values {
		result[value.String()] = true
	}
	return result, nil
}

// ListWritableTenantScopes 同 ListTenantScopes，但不含维护中的租户：会写租户数据、逐个租户处理的后台任务用它选租户，
// 维护中的租户这一轮跳过，解除后下一轮自动继续。
func (s *sTenantScope) ListWritableTenantScopes(ctx context.Context, enabledOnly bool) ([]ScopeInfo, error) {
	return s.listTenantScopes(ctx, enabledOnly, true)
}

// MaintenanceState 是租户的维护状态：Reason 是 restore（恢复回原租户）或 member_restore（从备份恢复会员资料），
// TaskId 是对应的任务编号。
type MaintenanceState struct {
	Reason        string      `json:"reason"`
	TaskId        string      `json:"task_id"`
	StartedAt     *gtime.Time `json:"started_at"`
	StartedBy     int64       `json:"started_by"`
	StartedByName string      `json:"started_by_name"`
}

// Maintenance 返回租户现在的维护状态，不在维护中时返回 nil。租户后台的页面初始化接口（显示提示条）用它，只在打开页面时查一次。
func Maintenance(ctx context.Context, tenantId string) (*MaintenanceState, error) {
	var state MaintenanceState
	if err := pgmodel.Public(ctx, dao.TenantMaintenance).Fields("reason, task_id, started_at, started_by, started_by_name").
		Where(do.TenantMaintenance{TenantId: tenantId}).Scan(&state); err != nil {
		if pgmodel.IsNoRows(err) {
			return nil, nil
		}
		return nil, err
	}
	return &state, nil
}
