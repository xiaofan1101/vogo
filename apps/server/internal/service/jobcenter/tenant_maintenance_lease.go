package jobcenter

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/tenancy"
)

// tenantMaintenanceLeaseFloor 是解除租户维护时给进行中的尝试顺延的最短租约。租户维护期间（含备份、恢复）Agent 的续租和完成上报
// 都被网关拒绝、稍后重试，服务端的租约照样到期；解除维护后调度器第一轮就会把这些尝试当成 Agent 掉线回收，在跑的任务被重跑，
// 维护期间跑完、还在 Agent 本地排队的结果送来时租约已过期被拒。Agent 维护期间每 5 秒重试一次，这里至少留 1 分钟让续租和排队的
// 完成送达；配置的租约更长时按配置的。
const tenantMaintenanceLeaseFloor = time.Minute

// ResumeLeasesAfterMaintenanceTx 在解除维护的事务里把这个租户进行中的尝试（派发中、运行中、取消中）的租约顺延到从现在起一个租约
// （至少 tenantMaintenanceLeaseFloor），已经更长的不动。维护期间调度器跳过这个租户，不会回收；和删除维护记录在同一个事务里，
// 调度器看到维护结束时租约已经顺延。Agent 维护期间真的掉线了的，顺延的租约到期后照常回收。会切换事务的租户数据范围。
func (s *Service) ResumeLeasesAfterMaintenanceTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	if err := tenancy.SetTenantScopeTx(ctx, tx, tenantID); err != nil {
		return err
	}
	seconds := max(s.runtimeConfig().LeaseSeconds, int(tenantMaintenanceLeaseFloor/time.Second))
	_, err := tx.ExecContext(ctx, `UPDATE job_execution_attempt
		SET lease_expires_at=GREATEST(lease_expires_at,NOW()+($2*INTERVAL '1 second')),updated_at=NOW()
		WHERE tenant_id=$1 AND status IN ('dispatching','running','cancelling') AND lease_expires_at IS NOT NULL`, tenantID, seconds)
	return err
}

// ResumeLeasesAfterPlatformMaintenanceTx 在解除平台整体维护的事务里（维护记录已删）对这时不在维护中的启用租户逐个顺延租约，
// 同 ResumeLeasesAfterMaintenanceTx；还单独设着维护的租户等它自己解除时再顺延。停用的租户 Agent 本来就连不上，平台租户不受平台整体
// 维护影响，都不用顺延。
func (s *Service) ResumeLeasesAfterPlatformMaintenanceTx(ctx context.Context, tx gdb.TX) error {
	tenantIDs, err := activeTenantIds(ctx)
	if err != nil {
		return err
	}
	for _, tenantID := range tenantIDs {
		if tenantID == consts.DefaultTenantId {
			continue
		}
		if err := s.ResumeLeasesAfterMaintenanceTx(ctx, tx, tenantID); err != nil {
			return err
		}
	}
	return nil
}
