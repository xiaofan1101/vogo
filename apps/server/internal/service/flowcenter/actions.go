package flowcenter

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
)

// maxActionCommentChars 是操作记录意见的上限，与 flow_event.comment 的列宽一致。
const maxActionCommentChars = 2000

func (s *Service) Act(ctx context.Context, in fm.ActionInput) error {
	codes := []string{"flow:task:handle"}
	switch in.Action {
	case "cancel", "resubmit", "remind":
		codes = []string{"flow:start"}
	case "terminate", "retry":
		codes = []string{"flow:instance:manage"}
	}
	if e := require(ctx, codes...); e != nil {
		return e
	}
	if !requestPattern.MatchString(in.RequestKey) || len([]rune(in.Comment)) > maxActionCommentChars {
		return invalid("flow.action_input_invalid")
	}
	// 只有 resubmit 会逐字段校验并保存表单，其他动作同样先限制字节数，避免超大表单进入事务和幂等指纹计算。
	if formDataTooLarge(in.FormData) {
		return invalid("flow.form_too_large")
	}
	if (in.Action == "reject" || in.Action == "return" || in.Action == "terminate" || in.Action == "transfer") && strings.TrimSpace(in.Comment) == "" {
		return invalid("flow.reason_required")
	}
	return transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant, user := bizctx.TenantID(ctx), bizctx.UserID(ctx)
		managed := in.Action == "terminate" || in.Action == "retry"
		allowed, e := canAccessInstance(ctx, tx, in.ID, managed)
		if e != nil {
			return e
		}
		if !allowed {
			return forbidden()
		}
		var i entity.FlowInstance
		if e = optional(dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: tenant, Id: in.ID}).Fields("id,tenant_id,definition_id,version_id,version,flow_name,number,title,initiator_id,initiator_name,dept_id,business_key,priority,status,step_index,round,revision,form_data,config_snapshot,created_at,ended_at").LockUpdate().Scan(&i)); e != nil {
			return e
		}
		if i.Id == 0 {
			return forbidden()
		}
		var previous entity.FlowEvent
		hash := fingerprint(in)
		if e = optional(dao.FlowEvent.Ctx(ctx).TX(tx).Where(do.FlowEvent{TenantId: tenant, InstanceId: i.Id, RequestKey: in.RequestKey}).Fields("actor_id,request_hash").Scan(&previous)); e != nil {
			return e
		}
		if previous.RequestHash != "" {
			if previous.ActorId != user || previous.RequestHash != hash {
				return invalid("flow.request_key_used")
			}
			return nil
		}
		if _, e = userTx(ctx, tx, user, true); e != nil {
			return e
		}
		c, e := parseConfig(i.ConfigSnapshot)
		if e != nil {
			return e
		}
		runtime, e := configTx(ctx, tx)
		if e != nil {
			return e
		}
		// Serialize all votes on the instance. A stale view is rejected before writing.
		if in.Revision != i.Revision {
			return conflict()
		}
		active := i.Status == "running" || i.Status == "returned" || i.Status == "blocked"
		var task entity.FlowTask
		if in.TaskID > 0 {
			if e = optional(dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, InstanceId: i.Id, Id: in.TaskID, AssigneeId: user}).Fields("id,assignee_id,kind,status,step_index,round,step_name").LockUpdate().Scan(&task)); e != nil {
				return e
			}
		}
		if e = one(dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: tenant, Id: i.Id, Revision: i.Revision}).Data(do.FlowInstance{Revision: i.Revision + 1}).Update()); e != nil {
			return e
		}
		i.Revision++
		switch in.Action {
		case "approve", "reject", "return", "transfer", "read":
			if task.Id == 0 || task.Status != "pending" {
				return forbidden()
			}
			if in.Action == "read" {
				if task.Kind != "cc" {
					return forbidden()
				}
				e = one(dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, Id: task.Id, Status: "pending"}).Data(do.FlowTask{Status: "read", CompletedAt: gtime.Now()}).Update())
				break
			}
			if i.Status != "running" || task.Kind != "approval" || task.Round != i.Round || task.StepIndex != i.StepIndex || i.StepIndex >= len(c.Steps) {
				return conflict()
			}
			if in.Action == "transfer" {
				if in.TargetUserID == user {
					return invalid("flow.transfer_self")
				}
				// 发起人不能审批自己的申请，委托分配时同样排除发起人。
				if in.TargetUserID == i.InitiatorId {
					return invalid("flow.transfer_initiator")
				}
				target, x := userTx(ctx, tx, in.TargetUserID, true)
				if x != nil {
					return x
				}
				if x = requireHandlerTx(ctx, tx, target.Id); x != nil {
					return x
				}
				// 操作记录里的意见会追加接收人姓名，按拼接后的完整意见校验长度。
				comment := in.Comment + " → " + userName(target)
				if len([]rune(comment)) > maxActionCommentChars {
					return invalid("flow.comment_too_long")
				}
				count, x := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, InstanceId: i.Id, Round: i.Round, StepIndex: i.StepIndex, AssigneeId: target.Id, Kind: "approval"}).Count()
				if x != nil {
					return x
				}
				if count > 0 {
					return invalid("flow.user_already_in_step")
				}
				e = one(dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, Id: task.Id, Status: "pending"}).Data(do.FlowTask{AssigneeId: target.Id, AssigneeName: userName(target)}).Update())
				if e == nil {
					e = notifyTx(ctx, tx, i, target.Id, "transfer_"+in.RequestKey, taskNotice("flow.inbox_transfer_title", i, task.StepName))
				}
				in.Comment = comment
				break
			}
			status := map[string]string{"approve": "approved", "reject": "rejected", "return": "returned"}[in.Action]
			if e = one(dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, Id: task.Id, Status: "pending"}).Data(do.FlowTask{Status: status, CompletedAt: gtime.Now()}).Update()); e != nil {
				return e
			}
			switch in.Action {
			case "reject":
				e = finishTx(ctx, tx, &i, "rejected")
			case "return":
				if _, e = dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, InstanceId: i.Id, Status: "pending", Kind: "approval"}).Data(do.FlowTask{Status: "cancelled", CompletedAt: gtime.Now()}).Update(); e != nil {
					return e
				}
				i.Status = "returned"
				if e = persistInstanceTx(ctx, tx, i); e == nil {
					e = notifyTx(ctx, tx, i, i.InitiatorId, "return_"+strconv.Itoa(i.Round), returnedNotice(i, in.Comment))
				}
			case "approve":
				m := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, InstanceId: i.Id, Round: i.Round, StepIndex: i.StepIndex, Kind: "approval"})
				total, x := m.Count()
				if x != nil {
					return x
				}
				approved, x := m.Where("status", "approved").Count()
				if x != nil {
					return x
				}
				if stageComplete(c.Steps[i.StepIndex].Mode, approved, total) {
					if _, e = dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, InstanceId: i.Id, Round: i.Round, StepIndex: i.StepIndex, Kind: "approval", Status: "pending"}).Data(do.FlowTask{Status: "cancelled", CompletedAt: gtime.Now()}).Update(); e == nil {
						e = advanceTx(ctx, tx, &i, c, i.StepIndex+1, runtime)
					}
				}
			}
		case "cancel", "terminate":
			if !active {
				return conflict()
			}
			if in.Action == "cancel" && i.InitiatorId != user {
				return forbidden()
			}
			e = finishTx(ctx, tx, &i, "cancelled")
		case "resubmit":
			if i.InitiatorId != user || i.Status != "returned" {
				return forbidden()
			}
			if e = validateForm(c, in.FormData); e != nil {
				return e
			}
			i.FormData = gjson.New(in.FormData)
			i.Round++
			i.Status = "running"
			e = advanceTx(ctx, tx, &i, c, 0, runtime)
		case "retry":
			if i.Status != "blocked" {
				return conflict()
			}
			i.Round++
			i.Status = "running"
			e = advanceTx(ctx, tx, &i, c, i.StepIndex, runtime)
		case "remind":
			if i.InitiatorId != user || i.Status != "running" {
				return forbidden()
			}
			e = remindInstanceTx(ctx, tx, i, runtime, false)
		default:
			return invalid("flow.action_unsupported")
		}
		if e != nil {
			return e
		}
		return eventTx(ctx, tx, i, in.TaskID, in.Action, in.Comment, nil, in.RequestKey, hash)
	})
}
func remindInstanceTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, runtime fm.Runtime, overdue bool) error {
	m := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: i.TenantId, InstanceId: i.Id, Kind: "approval", Status: "pending"})
	if overdue {
		m = m.WhereLT("due_at", gtime.Now())
	}
	var tasks []entity.FlowTask
	if e := m.Fields("id,assignee_id,step_name,reminded_at").Order("assignee_id,id").Limit(100).Scan(&tasks); e != nil {
		return e
	}
	sent := 0
	for _, t := range tasks {
		if t.RemindedAt != nil && time.Since(t.RemindedAt.Time) < time.Duration(runtime.ReminderMinutes)*time.Minute {
			continue
		}
		key := fmt.Sprintf("remind_%d_%d", t.Id, time.Now().Unix()/60)
		if e := notifyTx(ctx, tx, i, t.AssigneeId, key, taskNotice("flow.inbox_remind_title", i, t.StepName)); e != nil {
			return e
		}
		if e := one(dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: i.TenantId, Id: t.Id, Status: "pending"}).Data(do.FlowTask{RemindedAt: gtime.Now()}).Update()); e != nil {
			return e
		}
		sent++
	}
	if sent == 0 && !overdue {
		return invalid("flow.remind_unavailable")
	}
	return nil
}
