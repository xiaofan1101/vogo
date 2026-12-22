package flowcenter

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
)

// asSystem 换成后台巡检的上下文。巡检没有操作人，而 bizctx 不能把已有的操作人清空，这里用不是发起人的账号代替。
func asSystem(ctx context.Context, f fixture) context.Context {
	return asUser(ctx, f.second)
}

// makeOverdueTx 把实例未办的审批待办改成一小时前就该办完。
func makeOverdueTx(ctx context.Context, tx gdb.TX, instance int64) error {
	_, e := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: "default", InstanceId: instance, Kind: "approval", Status: "pending"}).Data(do.FlowTask{DueAt: gtime.New(time.Now().Add(-time.Hour))}).Update()
	return e
}

func setResubmitByTx(ctx context.Context, tx gdb.TX, instance int64, at time.Time) error {
	return one(dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: "default", Id: instance}).Data(do.FlowInstance{ResubmitBy: gtime.New(at)}).Update())
}

// 退回后有重新提交期限（默认 30 天）：到期前 1 天提醒发起人一次，逾期自动终止、让出业务编号；重新提交后期限清掉，再退回重新计。
func TestFlowReturnedRequestsExpirePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := publishSteps(ctx, f, nil, []fm.Step{approvalBy("review", f.reviewer)})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		detail := func() (fm.Detail, error) { return New().Detail(ctx, instance) }
		returnIt := func() error {
			if _, e := actAs(ctx, instance, f.reviewer, "return"); e != nil {
				return e
			}
			d, e := detail()
			if e != nil {
				return e
			}
			by := gtime.New(d.Instance.ResubmitBy)
			if left := time.Until(by.Time); left < 30*day-time.Hour || left > 30*day {
				return fmt.Errorf("resubmit by %q, want 30 days from now", d.Instance.ResubmitBy)
			}
			return nil
		}
		maintain := func(step string, left time.Duration, reminders int, status string) error {
			if e := setResubmitByTx(ctx, tx, instance, time.Now().Add(left)); e != nil {
				return e
			}
			for range 2 {
				if e := maintenanceTx(asSystem(ctx, f), tx); e != nil {
					return e
				}
			}
			sent, e := notifiedTx(ctx, tx, instance, "flow.inbox_resubmit_title", f.actor)
			if e != nil {
				return e
			}
			d, e := detail()
			if e != nil {
				return e
			}
			if len(sent) != reminders || d.Instance.Status != status {
				return fmt.Errorf("%s: %d reminders and status %s, want %d and %s", step, len(sent), d.Instance.Status, reminders, status)
			}
			return nil
		}
		if e = returnIt(); e != nil {
			return e
		}
		if e = maintain("two days left", 48*time.Hour, 0, "returned"); e != nil {
			return e
		}
		if e = maintain("less than a day left", 23*time.Hour, 1, "returned"); e != nil {
			return e
		}
		d, e := detail()
		if e != nil {
			return e
		}
		resubmit := actionOn(d, "resubmit")
		resubmit.FormData = map[string]any{}
		if e = New().Act(ctx, resubmit); e != nil {
			return e
		}
		if d, e = detail(); e != nil || d.Instance.ResubmitBy != "" {
			return fmt.Errorf("after resubmitting: resubmit by %q %v", d.Instance.ResubmitBy, e)
		}
		if e = returnIt(); e != nil {
			return e
		}
		if e = maintain("second return, less than a day left", 23*time.Hour, 2, "returned"); e != nil {
			return e
		}
		stale, e := detail()
		if e != nil {
			return e
		}
		if e = maintain("expired", -time.Minute, 2, "cancelled"); e != nil {
			return e
		}
		again := actionOn(stale, "resubmit")
		again.FormData = map[string]any{}
		if got, e := refusedKey(tx, func() error { return New().Act(ctx, again) }); e != nil || got != "flow.changed" {
			return fmt.Errorf("resubmitting an expired request: %q %v", got, e)
		}
		if d, e = detail(); e != nil {
			return e
		}
		latest := d.Events[0]
		if latest.Action != "return_expired" || latest.ActorName != "系统" || latest.Comment != "退回后逾期没有重新提交" {
			return fmt.Errorf("latest event = %+v", latest)
		}
		result, e := notifiedTx(ctx, tx, instance, "flow.inbox_result_title", f.actor)
		if e != nil || !slices.Equal(result, []int64{f.actor}) {
			return fmt.Errorf("result notices = %v %v", result, e)
		}
		return nil
	})
}
