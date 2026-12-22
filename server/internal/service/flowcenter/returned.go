package flowcenter

import (
	"context"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
)

const (
	day = 24 * time.Hour
	// resubmitReminderLead 是到期前多久提醒发起人一次。
	resubmitReminderLead = day
	// returnedBatch 是一次巡检最多提醒、终止多少个退回的流程。
	returnedBatch = 100
	// instanceStateFields 是改实例状态要读的列。
	instanceStateFields = "id,tenant_id,definition_id,version_id,version,flow_name,number,title,initiator_id,initiator_name,dept_id,business_key,priority,status,step_index,round,revision,form_data,config_snapshot,created_at,ended_at"
)

// resubmitBy 是现在退回的流程最晚重新提交的时间；运行配置设为 0 天时没有期限，返回 nil。
func resubmitBy(runtime fm.Runtime) *gtime.Time {
	if runtime.ReturnedDays == 0 {
		return nil
	}
	return gtime.New(time.Now().Add(time.Duration(runtime.ReturnedDays) * day))
}

// returnedDueTx 锁住重新提交期限在 deadline 之前的退回流程，正在被人操作的跳过，下次巡检再处理。
func returnedDueTx(ctx context.Context, tx gdb.TX, deadline time.Time, unreminded bool) ([]entity.FlowInstance, error) {
	m := dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: bizctx.TenantID(ctx), Status: "returned"}).WhereLT("resubmit_by", gtime.New(deadline))
	if unreminded {
		m = m.Where("NOT EXISTS(SELECT 1 FROM flow_event fe WHERE fe.tenant_id=flow_instance.tenant_id AND fe.instance_id=flow_instance.id AND fe.request_key=?::text||flow_instance.round||':'||flow_instance.step_index)", fm.SystemEventKey("resubmit_reminded", ""))
	}
	var rows []entity.FlowInstance
	e := optional(m.Fields(instanceStateFields).Order("resubmit_by,id").Limit(returnedBatch).LockUpdateSkipLocked().Scan(&rows))
	return rows, e
}

// maintainReturnedTx 处理退回后没有重新提交的流程：先终止逾期的，再提醒快到期的（每次退回只提醒一次）。
// 期限在退回时就定好，改运行配置只影响之后退回的。
func maintainReturnedTx(ctx context.Context, tx gdb.TX, runtime fm.Runtime) error {
	now := time.Now()
	expired, e := returnedDueTx(ctx, tx, now, false)
	if e != nil {
		return e
	}
	for _, i := range expired {
		if e = expireReturnedTx(ctx, tx, i); e != nil {
			return e
		}
	}
	// 期限只有 1 天时，退回的通知刚说过期限，不用再提醒。
	if runtime.ReturnedDays <= 1 {
		return nil
	}
	upcoming, e := returnedDueTx(ctx, tx, now.Add(resubmitReminderLead), true)
	if e != nil {
		return e
	}
	for _, i := range upcoming {
		if e = systemEventTx(ctx, tx, i, "resubmit_reminded", i.StepIndex, i18n.M("flow.resubmit_reminded")); e != nil {
			return e
		}
		if e = notifyTx(ctx, tx, i, i.InitiatorId, "resubmit_"+strconv.Itoa(i.Round), resubmitNotice(i)); e != nil {
			return e
		}
	}
	return nil
}

// expireReturnedTx 终止逾期没有重新提交的流程，让出发起人的名额和业务编号。
func expireReturnedTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance) error {
	if e := bumpRevisionTx(ctx, tx, &i); e != nil {
		return e
	}
	reason := i18n.M("flow.return_expired")
	if e := systemEventTx(ctx, tx, i, "return_expired", i.StepIndex, reason); e != nil {
		return e
	}
	return finishTx(ctx, tx, &i, "cancelled", reason)
}

// bumpRevisionTx 让实例的修订号加 1：之前打开的详情再操作会提示流程已变化。
func bumpRevisionTx(ctx context.Context, tx gdb.TX, i *entity.FlowInstance) error {
	e := one(dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: i.TenantId, Id: i.Id, Revision: i.Revision}).Data(do.FlowInstance{Revision: i.Revision + 1}).Update())
	i.Revision++
	return e
}
