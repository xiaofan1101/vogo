package cron

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/tenancy"
	"vogo/internal/model"
)

// maxRunningOnNode 是一台节点最多列出的运行中任务数。
const maxRunningOnNode = 100

// RunningOnNode 返回正在一台 Server 节点上执行的定时任务，先开始的在前。租约过期的不算：那台节点已经不在跑它。
// 节点号会被后来的进程复用，只取 nodeStartedAt 之后开始的，不会把上一个进程留下的算进来。
func RunningOnNode(ctx context.Context, tenantID string, nodeID int64, nodeStartedAt time.Time) ([]model.CronRunningItem, error) {
	items := []model.CronRunningItem{}
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		return tx.Ctx(ctx).Raw(`SELECT id,task_name,trigger_kind,started_at FROM sys_cron_log
			WHERE tenant_id=$1 AND status=0 AND lease_until>NOW() AND server_node_id=$2 AND started_at>=$3
			ORDER BY started_at,id LIMIT $4`, tenantID, nodeID, nodeStartedAt, maxRunningOnNode).Scan(&items)
	})
	return items, err
}
