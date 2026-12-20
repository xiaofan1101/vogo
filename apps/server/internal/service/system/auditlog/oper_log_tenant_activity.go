package auditlog

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/viewtime"
)

// tenantActivityTypes 是租户详情「最近操作」列出的操作对象类型：租户本身和它的备份（备份的操作对象记的是租户编号）。
var tenantActivityTypes = []string{"tenant", "tenant_backup"}

const tenantActivityLimit = 10

type tenantActivityRow struct {
	Id           int64
	TargetType   string
	ChangeDetail string
	Username     string
	CreatedAt    *gtime.Time
}

// TenantActivities 列出平台对一个租户做过的最近操作：操作日志里操作对象含这个租户的记录（只有成功的请求才记操作对象），
// 最新的在前，最多 10 条；与操作日志列表一样只看操作人数据范围内的记录。
func (s *OperLogService) TenantActivities(ctx context.Context, targetTenantId string) ([]model.TenantActivityItem, error) {
	tenantId := bizctx.TenantID(ctx)
	var rows []tenantActivityRow
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		query := dao.SysLog.Ctx(ctx).TX(tx).As("l").
			Fields("l.id, l.target_type, l.change_detail, l.username, l.created_at").
			Where("l.tenant_id", tenantId).
			WhereIn("l.target_type", tenantActivityTypes).
			Where("l.target_ids @> ?::jsonb", gjson.New([]string{targetTenantId}).MustToJsonString())
		query = systemaccess.ApplyDataScopeModelCondition(query, systemaccess.DataScopeColumns{Alias: "l", UserIdColumn: "user_id"}, dataScope)
		return query.Order("l.created_at DESC, l.id DESC").Limit(tenantActivityLimit).Scan(&rows)
	})
	if err != nil {
		return nil, err
	}
	items := make([]model.TenantActivityItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.TenantActivityItem{
			Id: row.Id, TargetType: row.TargetType, Action: tenantActivityAction(row.ChangeDetail, targetTenantId),
			Username: row.Username, CreatedAt: viewtime.Format(row.CreatedAt),
		})
	}
	return items, nil
}

// tenantActivityAction 返回这次请求里对该租户做的动作：一次请求可能操作多个租户，取编号相同的那条变更。
func tenantActivityAction(changeDetail, targetTenantId string) string {
	var changes []operlog.Change
	if err := json.Unmarshal([]byte(changeDetail), &changes); err != nil || len(changes) == 0 {
		return ""
	}
	for _, change := range changes {
		if change.Id == targetTenantId {
			return change.Action
		}
	}
	return changes[0].Action
}
