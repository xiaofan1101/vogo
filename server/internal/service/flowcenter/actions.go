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
	"vogo/internal/library/i18n"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
)

// maxActionCommentChars 是操作记录意见的上限，与 flow_event.comment 的列宽一致。
const maxActionCommentChars = 2000

// ownTaskActions 是对自己那条待办的操作。它们只看这条待办还有没有效（没办过、仍在当前轮次和节点上），不核对打开详情时的修订号：
// 表单只在重新提交时才变，那时旧轮次的待办已经取消，不会批到没看过的内容；会签的人、抄送人、催办的发起人互不影响。
var ownTaskActions = map[string]bool{"approve": true, "reject": true, "return": true, "transfer": true, "read": true}

func (s *Service) Act(ctx context.Context, in fm.ActionInput) error {
	codes := []string{handleTaskCode}
	switch in.Action {
	case "cancel", "resubmit", "remind":
		codes = []string{"flow:start"}
	case "terminate", "retry", "reassign":
		codes = []string{manageCode}
	case "read":
		// 抄送不看办理权限派发，能打开详情的人都能把抄送给自己的标为已阅。
		codes = append([]string{handleTaskCode}, viewCodes...)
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
	if (in.Action == "reject" || in.Action == "return" || in.Action == "terminate" || in.Action == "transfer" || in.Action == "reassign") && strings.TrimSpace(in.Comment) == "" {
		return invalid("flow.reason_required")
	}
	return transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant, user := bizctx.TenantID(ctx), bizctx.UserID(ctx)
		managed := in.Action == "terminate" || in.Action == "retry" || in.Action == "reassign"
		allowed, e := canAccessInstance(ctx, tx, in.ID, managed)
		if e != nil {
			return e
		}
		if !allowed {
			return forbidden()
		}
		var i entity.FlowInstance
		if e = optional(dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: tenant, Id: in.ID}).Fields(instanceStateFields).LockUpdate().Scan(&i)); e != nil {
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
		// 实例已经锁住，同一实例的操作一个个来。其他操作针对整个流程，打开详情后流程有任何变化都要先刷新再决定。
		if !ownTaskActions[in.Action] && in.Revision != i.Revision {
			return conflict()
		}
		active := i.Status == "running" || i.Status == "returned" || i.Status == "blocked"
		var task entity.FlowTask
		if in.TaskID > 0 {
			if e = optional(dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, InstanceId: i.Id, Id: in.TaskID, AssigneeId: user}).Fields("id,assignee_id,kind,status,step_index,round,step_name").LockUpdate().Scan(&task)); e != nil {
				return e
			}
		}
		if e = bumpRevisionTx(ctx, tx, &i); e != nil {
			return e
		}
		// 先记下这次操作再执行：执行中可能接着写系统记录（节点阻塞、抄送跳过），操作记录才会按先后排列。
		// 转交、改派的意见要带上接收人姓名，核对完接收人再记。
		record := func(comment string) error {
			return eventTx(ctx, tx, i, in.TaskID, in.Action, comment, in.RequestKey, hash)
		}
		if in.Action != "transfer" && in.Action != "reassign" {
			if e = record(in.Comment); e != nil {
				return e
			}
		}
		switch in.Action {
		case "approve", "reject", "return", "transfer", "read":
			if task.Id == 0 {
				return forbidden()
			}
			if task.Status != "pending" {
				return conflict()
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
				target, x := receiverTx(ctx, tx, i, in.TargetUserID)
				if x != nil {
					return x
				}
				comment, x := receiverComment(in.Comment+" → ", target)
				if x != nil {
					return x
				}
				if e = handOverTx(ctx, tx, task.Id, target, nil); e != nil {
					return e
				}
				if e = record(comment); e != nil {
					return e
				}
				e = notifyTx(ctx, tx, i, target.Id, "transfer_"+in.RequestKey, taskNotice("flow.inbox_transfer_title", i, task.StepName))
				break
			}
			status := map[string]string{"approve": "approved", "reject": "rejected", "return": "returned"}[in.Action]
			if e = one(dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, Id: task.Id, Status: "pending"}).Data(do.FlowTask{Status: status, CompletedAt: gtime.Now()}).Update()); e != nil {
				return e
			}
			switch in.Action {
			case "reject":
				e = finishTx(ctx, tx, &i, "rejected", in.Comment)
			case "return":
				if _, e = dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, InstanceId: i.Id, Status: "pending", Kind: "approval"}).Data(do.FlowTask{Status: "cancelled", CompletedAt: gtime.Now()}).Update(); e != nil {
					return e
				}
				i.Status, i.ResubmitBy = "returned", resubmitBy(runtime)
				if e = persistInstanceTx(ctx, tx, i); e == nil {
					e = notifyTx(ctx, tx, i, i.InitiatorId, "return_"+strconv.Itoa(i.Round), returnedNotice(i, in.Comment, runtime.ReturnedDays))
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
			if in.Action == "terminate" {
				e = finishTx(ctx, tx, &i, "cancelled", in.Comment)
				break
			}
			if i.InitiatorId != user {
				return forbidden()
			}
			e = finishTx(ctx, tx, &i, "withdrawn", nil)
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
		case "reassign":
			e = reassignTx(ctx, tx, &i, c, in, runtime, record)
		case "remind":
			if i.InitiatorId != user || i.Status != "running" {
				return forbidden()
			}
			e = remindInstanceTx(ctx, tx, i, runtime, false)
		default:
			return invalid("flow.action_unsupported")
		}
		return e
	})
}

// remindInstanceTx 给当前还没办的审批人发提醒，间隔内提醒过的不再发。overdue 为真是后台的超时提醒，只提醒超时的；否则是发起人催办，
// 一个人也没提醒到要报错。处理人已经办不了的不提醒：催办时告诉发起人去找管理员改派，后台直接通知管理员。
func remindInstanceTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, runtime fm.Runtime, overdue bool) error {
	m := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: i.TenantId, InstanceId: i.Id, Kind: "approval", Status: "pending"})
	if overdue {
		m = m.WhereLT("due_at", gtime.Now())
	}
	var tasks []entity.FlowTask
	if e := m.Fields("id,assignee_id,step_name,reminded_at").Order("assignee_id,id").Limit(100).Scan(&tasks); e != nil {
		return e
	}
	assignees := make([]string, 0, len(tasks))
	for _, t := range tasks {
		assignees = append(assignees, strconv.FormatInt(t.AssigneeId, 10))
	}
	handlers, e := handlersTx(ctx, tx, assignees)
	if e != nil {
		return e
	}
	sent, stuck := 0, ""
	for index, t := range tasks {
		if t.RemindedAt != nil && time.Since(t.RemindedAt.Time) < time.Duration(runtime.ReminderMinutes)*time.Minute {
			continue
		}
		reachable := handlers[assignees[index]]
		if !reachable && !overdue {
			continue
		}
		if reachable {
			key := fmt.Sprintf("remind_%d_%d", t.Id, time.Now().Unix()/60)
			if e := notifyTx(ctx, tx, i, t.AssigneeId, key, taskNotice("flow.inbox_remind_title", i, t.StepName)); e != nil {
				return e
			}
		} else {
			stuck = t.StepName
		}
		// 后台提醒时办不了的人也记下时间：巡检每次只取最早超时的一批，不记的话他们会一直占着位置，后面的人收不到提醒。
		if e := one(dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: i.TenantId, Id: t.Id, Status: "pending"}).Data(do.FlowTask{RemindedAt: gtime.Now()}).Update()); e != nil {
			return e
		}
		sent++
	}
	if stuck != "" {
		return notifyManagersTx(ctx, tx, i, fmt.Sprintf("stuck_%d_%d", i.Round, time.Now().Unix()/60), i18n.M("flow.assignee_unavailable", i18n.Params{"step": stuck}))
	}
	if sent > 0 || overdue {
		return nil
	}
	if !containsAll(handlers, assignees) {
		return invalid("flow.remind_assignee_unavailable")
	}
	return invalid("flow.remind_unavailable")
}
