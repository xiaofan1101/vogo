package apisweep

import (
	"context"

	tenantbackup "vogo/internal/service/tenant/backup"
)

// 恢复回原租户、从备份恢复会员资料都只登记后台任务，巡检不起后台任务：调通后把排队的恢复做完，租户解除维护（恢复期间只能看），
// 后面的接口才能写这个租户；两种恢复互斥，上一个不做完，同一租户的下一个会被拒。
func init() {
	registerAfterSuccess(map[string]func() error{
		"POST /admin/platform/backup/restore": func() error {
			return tenantbackup.TenantBackup().ProcessRestores(context.Background())
		},
		"POST /admin/platform/backup/member-restore/create": func() error {
			for {
				processed, err := tenantbackup.TenantBackup().ProcessMemberRestore(context.Background())
				if err != nil || !processed {
					return err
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
