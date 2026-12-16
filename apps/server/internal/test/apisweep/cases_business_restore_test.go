package apisweep

import (
	"context"

	tenantbackup "vogo/internal/service/tenant/backup"
)

// 恢复回原租户、从备份恢复会员资料都只登记后台任务，巡检不起后台任务：调通后把排队的恢复做完，再解除巡检设的维护
// （恢复做完不自动解除，维护期间只能看），后面的接口才能写这个租户；同一租户同时只能有一个任务，上一个不做完，下一个会被拒。
func init() {
	registerAfterSuccess(map[string]func() error{
		"POST /admin/platform/backup/restore": func() error {
			if err := tenantbackup.TenantBackup().ProcessRestores(context.Background()); err != nil {
				return err
			}
			return bizEndSweepMaintenance()
		},
		"POST /admin/platform/backup/member-restore/create": func() error {
			for {
				processed, err := tenantbackup.TenantBackup().ProcessMemberRestore(context.Background())
				if err != nil {
					return err
				}
				if !processed {
					return bizEndSweepMaintenance()
				}
			}
		},
	})
	registerCases(map[string]caseFunc{
		"GET /admin/platform/backup/restore/list": func(c *caseCtx, req *request) {
			req.query["backupId"] = bizPrepareBackupJobs(c).backupID
		},
	})
}
