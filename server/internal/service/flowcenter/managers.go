package flowcenter

import (
	"context"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
)

// manageCode 是「管理流程实例」的权限码：重试、改派、终止都要它。
const manageCode = "flow:instance:manage"

const (
	// maxNoticeManagers 是一次异常最多通知多少个管理员。
	maxNoticeManagers = 20
	// maxManagerCandidates 是最多核对多少个有管理权限的账号：数据范围要逐个算，不能让一次审批等太久。
	maxManagerCandidates = 100
)

// managersTx 返回能处理这个实例的管理员：账号有效、有实例管理权限、数据范围包含发起时的部门。不含发起人：他不能改派自己的申请。
func managersTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance) ([]int64, error) {
	candidates, e := withPermission(ctx, tx, userQuery(ctx, tx), manageCode).WhereNot("id", i.InitiatorId).
		Fields("id").Order("id").Limit(maxManagerCandidates).Array()
	if e != nil {
		return nil, e
	}
	managers := []int64{}
	for _, candidate := range candidates {
		scope, e := systemaccess.CurrentDataScopeTx(bizctx.WithValues(ctx, bizctx.Values{UserID: candidate.Int64()}), tx)
		if e != nil {
			return nil, e
		}
		coverage := systemaccess.DataScopeCoverageFor(scope, systemaccess.DataScopeColumns{UserIdColumn: "initiator_id", DeptIdColumn: "dept_id"})
		if !coverage.All && !slices.Contains(coverage.DeptIds, i.DeptId) {
			continue
		}
		if managers = append(managers, candidate.Int64()); len(managers) == maxNoticeManagers {
			break
		}
	}
	return managers, nil
}

// notifyManagersTx 通知能处理这个实例的管理员流程停住了，reason 说明为什么、该做什么。
func notifyManagersTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, key string, reason i18n.Message) error {
	managers, e := managersTx(ctx, tx, i)
	if e != nil {
		return e
	}
	for _, manager := range managers {
		if e = notifyTx(ctx, tx, i, manager, key, manageNotice(i, reason)); e != nil {
			return e
		}
	}
	return nil
}
