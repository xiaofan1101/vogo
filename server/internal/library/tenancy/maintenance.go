package tenancy

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
)

// 租户维护状态（2026-12-15、12-16 维护人定）：维护期间只能看、不能改。进入维护有两种，都由平台手动设、手动解除：
//   - 单个租户：public.tenant_maintenance 有这个租户的一行（租户列表「设为维护」）；备份、归档、恢复、删除都要先设；
//   - 平台整体：public.platform_maintenance 有一行时，平台租户以外的全部租户都在维护中；平台租户照常可写（平台管理员要能解除维护、
//     做备份恢复）。
//
// 进入和解除都在 service/tenant/backup。这里放各处共用的判断：
//   - 请求：每个请求本来就要读一次租户信息（后台的请求事务在 middleware.TenantResolver；会员门户、开放接口和后台不走请求事务的
//     接口改数据前都要经 WithTenantContext 开租户事务，在 GetTenantScope），在那条查询里用 MaintenanceColumn 一起带出是否在维护中，
//     不另外查库、不缓存；写请求（bizctx.WriteRequest）遇到维护中的租户用 RejectMaintenanceWrite 拒绝。维护的进入和解除提交后，
//     各 Server 的下一个请求就看到。读租户信息之后才开始的维护由写锁兜住：写请求开租户事务时拿写锁再查一次，开启维护时先等
//     进行中的写事务结束（见 maintenance_write_lock.go）。
//   - 后台任务：选租户时用 NotInMaintenanceCondition 或 ListWritableTenantScopes 排除维护中的租户，解除后下一轮自动继续。

// inMaintenanceCondition 是「column 这个租户在维护中」的 SQL 条件：单独设了维护，或者平台整体维护中且不是平台租户。
func inMaintenanceCondition(column string) string {
	return "(EXISTS (SELECT 1 FROM public.tenant_maintenance m WHERE m.tenant_id = " + column + ")" +
		" OR (" + column + " <> '" + consts.DefaultTenantId + "' AND EXISTS (SELECT 1 FROM public.platform_maintenance)))"
}

// MaintenanceColumn 返回读 public.tenant 时一起带出「是否在维护中」的列（别名 in_maintenance），idColumn 是外层查询里租户行的
// 租户号列（没有别名时写 tenant.id）。
func MaintenanceColumn(idColumn string) string {
	return inMaintenanceCondition(idColumn) + " AS in_maintenance"
}

// NotInMaintenanceCondition 返回「这个租户不在维护中」的 SQL 条件，column 是外层查询里的租户号列，要带表名（如 tenant.id）：
// 不带表名时子查询里的 tenant_id 指向维护表自己，任何一个租户在维护都会让条件对所有租户不成立。
func NotInMaintenanceCondition(column string) string {
	return "NOT " + inMaintenanceCondition(column)
}

// maintenanceErrorKey 是租户在维护中时拒绝写操作的报错编码。
const maintenanceErrorKey = "tenancy.tenant_in_maintenance"

// MaintenanceError 是租户在维护中时拒绝写操作的报错。
func MaintenanceError() error {
	return inputerror.New(consts.CodeNoPermission, maintenanceErrorKey)
}

// IsMaintenanceError 判断 err 是不是维护中拒绝写操作的报错。Agent 网关用它告诉 Agent 稍后重试，不当作失败。
func IsMaintenanceError(err error) bool {
	message, ok := inputerror.Message(err)
	return ok && message.Key == maintenanceErrorKey
}

// RejectMaintenanceWrite 在租户维护中（inMaintenance 由读租户信息的查询一起带出）且这次请求是写请求时返回 MaintenanceError；
// 读请求、登录退出这类请求和后台任务照常。
func RejectMaintenanceWrite(ctx context.Context, inMaintenance bool) error {
	if inMaintenance && bizctx.WriteRequest(ctx) {
		return MaintenanceError()
	}
	return nil
}

// InMaintenance 查一个租户现在是否在维护中。给后台任务在动手前判断用；请求在读租户信息时一起带出，不调用它。
func InMaintenance(ctx context.Context, tenantId string) (bool, error) {
	value, err := g.DB().GetValue(ctx, "SELECT "+inMaintenanceCondition("$1::varchar"), tenantId)
	return value.Bool(), err
}

// InMaintenanceTx 同 InMaintenance，在调用方的事务里查。
func InMaintenanceTx(ctx context.Context, tx gdb.TX, tenantId string) (bool, error) {
	value, err := tx.GetValue("SELECT "+inMaintenanceCondition("$1::varchar"), tenantId)
	return value.Bool(), err
}

// MaintenanceTenants 是一轮后台任务里要反复判断的维护状态：先读一次（维护记录很少，整表读）。
type MaintenanceTenants struct {
	platform bool
	tenants  map[string]bool
}

// Has 判断这个租户是否在维护中。
func (m MaintenanceTenants) Has(tenantId string) bool {
	return m.tenants[tenantId] || (m.platform && tenantId != consts.DefaultTenantId)
}

// LoadMaintenanceTenants 读出现在维护中的租户和平台整体维护状态。
func LoadMaintenanceTenants(ctx context.Context) (MaintenanceTenants, error) {
	values, err := pgmodel.Public(ctx, dao.TenantMaintenance).Fields(dao.TenantMaintenance.Columns().TenantId).Array()
	if err != nil {
		return MaintenanceTenants{}, err
	}
	platform, err := pgmodel.Public(ctx, dao.PlatformMaintenance).Exist()
	if err != nil {
		return MaintenanceTenants{}, err
	}
	result := MaintenanceTenants{platform: platform, tenants: make(map[string]bool, len(values))}
	for _, value := range values {
		result.tenants[value.String()] = true
	}
	return result, nil
}

// ListWritableTenantScopes 同 ListTenantScopes，但不含维护中的租户：会写租户数据、逐个租户处理的后台任务用它选租户，
// 维护中的租户这一轮跳过，解除后下一轮自动继续。
func ListWritableTenantScopes(ctx context.Context, enabledOnly bool) ([]ScopeInfo, error) {
	return listTenantScopes(ctx, enabledOnly, true)
}

// MaintenanceState 是租户的维护状态：Platform 为 true 时来自平台整体维护，否则是这个租户单独设的维护。
type MaintenanceState struct {
	Platform      bool        `json:"platform"`
	StartedAt     *gtime.Time `json:"started_at"`
	StartedByName string      `json:"started_by_name"`
}

// Maintenance 返回租户现在的维护状态，不在维护中时返回 nil。后台的页面初始化接口（顶部「维护中」）用它，只在打开页面时查一次。
// 单独设的维护优先：平台整体维护解除后它还在。
func Maintenance(ctx context.Context, tenantId string) (*MaintenanceState, error) {
	var state MaintenanceState
	if err := pgmodel.Public(ctx, dao.TenantMaintenance).Fields("started_at, started_by_name").
		Where(do.TenantMaintenance{TenantId: tenantId}).Scan(&state); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if state.StartedAt != nil {
		return &state, nil
	}
	if bizctx.NormalizeTenantID(tenantId) == consts.DefaultTenantId {
		return nil, nil
	}
	return PlatformMaintenance(ctx)
}

// PlatformMaintenance 返回平台整体维护的状态，不在维护中时返回 nil。
func PlatformMaintenance(ctx context.Context) (*MaintenanceState, error) {
	var state MaintenanceState
	if err := pgmodel.Public(ctx, dao.PlatformMaintenance).Fields("started_at, started_by_name").Scan(&state); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if state.StartedAt == nil {
		return nil, nil
	}
	state.Platform = true
	return &state, nil
}
