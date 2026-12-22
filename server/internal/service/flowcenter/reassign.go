package flowcenter

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
)

// receiverUserTx 查转交、改派、委托选的接收人并锁住他的账号：没选人、账号已失效时说清楚是接收人的问题。
func receiverUserTx(ctx context.Context, tx gdb.TX, id int64) (entity.AdminUser, error) {
	if id <= 0 {
		return entity.AdminUser{}, invalid("flow.target_required")
	}
	target, e := findUserTx(ctx, tx, id, true)
	if e == nil && target.Id == 0 {
		e = invalid("flow.targets_inactive")
	}
	return target, e
}

// receiverTx 核对转交、改派的接收人并锁住他的账号：账号有效、有办理权限、不是发起人（发起人不能审批自己的申请）、
// 还没有参与当前节点。
func receiverTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, id int64) (entity.AdminUser, error) {
	if id == i.InitiatorId {
		return entity.AdminUser{}, invalid("flow.transfer_initiator")
	}
	target, e := receiverUserTx(ctx, tx, id)
	if e != nil {
		return target, e
	}
	if e = requireHandlerTx(ctx, tx, target.Id); e != nil {
		return target, e
	}
	count, e := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: i.TenantId, InstanceId: i.Id, Round: i.Round, StepIndex: i.StepIndex, AssigneeId: target.Id, Kind: "approval"}).Count()
	if e != nil {
		return target, e
	}
	if count > 0 {
		return target, invalid("flow.user_already_in_step")
	}
	return target, nil
}

// receiverComment 在操作记录的意见后追加接收人姓名，按拼接后的完整意见校验长度。
func receiverComment(prefix string, target entity.AdminUser) (string, error) {
	comment := prefix + userName(target)
	if len([]rune(comment)) > maxActionCommentChars {
		return "", invalid("flow.comment_too_long")
	}
	return comment, nil
}

// handOverTx 把一条未办的待办换给接手人。以前的提醒发给了原来的人，催办间隔要重新算；due 为空时截止时间不变。
func handOverTx(ctx context.Context, tx gdb.TX, task int64, target entity.AdminUser, due *gtime.Time) error {
	columns := dao.FlowTask.Columns()
	data := g.Map{columns.AssigneeId: target.Id, columns.AssigneeName: userName(target), columns.RemindedAt: nil}
	if due != nil {
		data[columns.DueAt] = due
	}
	return one(dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: bizctx.TenantID(ctx), Id: task, Status: "pending"}).Data(data).Update())
}

// reassignTx 由管理员把当前审批节点里办不了的人换成接手人，流程接着走：
//   - 进行中：换掉 in.TaskID 这条待办的处理人，截止时间从现在重新算。处理人还办得了时不能换，管理员不能借此挑审批人。
//   - 阻塞在审批节点上：由接手人顶替这个节点里办不了的人，其余办得了的照常派待办。已经没有办不了的人时要用重试。
//
// 管理员不能改派给自己，否则等于替接收人同意；也不能改派自己发起的申请，否则等于自己挑审批人。
func reassignTx(ctx context.Context, tx gdb.TX, i *entity.FlowInstance, c fm.Config, in fm.ActionInput, runtime fm.Runtime, record func(string) error) error {
	if i.InitiatorId == bizctx.UserID(ctx) {
		return invalid("flow.reassign_own_request")
	}
	if in.TargetUserID == bizctx.UserID(ctx) {
		return invalid("flow.reassign_self")
	}
	if i.Status != "running" && i.Status != "blocked" {
		return conflict()
	}
	if i.StepIndex >= len(c.Steps) {
		return invalid("flow.reassign_no_step")
	}
	target, e := receiverTx(ctx, tx, *i, in.TargetUserID)
	if e != nil {
		return e
	}
	step := c.Steps[i.StepIndex]
	if i.Status == "running" {
		return replaceAssigneeTx(ctx, tx, *i, step, in, target, runtime, record)
	}
	people, reason, e := recipientsTx(ctx, tx, step, i.InitiatorId, &target)
	if e != nil {
		return e
	}
	if len(people) == 0 {
		return invalid(reason.Key, reason.Params)
	}
	comment, e := receiverComment(in.Comment+"\n→ ", target)
	if e != nil {
		return e
	}
	if e = record(comment); e != nil {
		return e
	}
	if e = dispatchTx(ctx, tx, *i, step, people, runtime); e != nil {
		return e
	}
	i.Status = "running"
	return persistInstanceTx(ctx, tx, *i)
}

func replaceAssigneeTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, step fm.Step, in fm.ActionInput, target entity.AdminUser, runtime fm.Runtime, record func(string) error) error {
	pending := do.FlowTask{TenantId: i.TenantId, InstanceId: i.Id, Id: in.TaskID, Round: i.Round, StepIndex: i.StepIndex, Kind: "approval", Status: "pending"}
	var task entity.FlowTask
	if e := optional(dao.FlowTask.Ctx(ctx).TX(tx).Where(pending).Fields("id,assignee_id,assignee_name,step_name").LockUpdate().Scan(&task)); e != nil {
		return e
	}
	if task.Id == 0 {
		return conflict()
	}
	handlers, e := handlersTx(ctx, tx, []string{strconv.FormatInt(task.AssigneeId, 10)})
	if e != nil {
		return e
	}
	if len(handlers) > 0 {
		return invalid("flow.reassign_not_needed")
	}
	comment, e := receiverComment(in.Comment+"\n"+task.AssigneeName+" → ", target)
	if e != nil {
		return e
	}
	if e = record(comment); e != nil {
		return e
	}
	if e = handOverTx(ctx, tx, task.Id, target, dueAt(step, runtime)); e != nil {
		return e
	}
	return notifyTx(ctx, tx, i, target.Id, "reassign_"+in.RequestKey, taskNotice("flow.inbox_transfer_title", i, task.StepName))
}

// unavailableTasksTx 查实例里处理人已经办不了的审批待办（账号失效或没有办理权限）。流程只在当前节点上有未办的审批待办，
// 一个节点最多 maxStepRecipients 条。
func unavailableTasksTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance) ([]fm.Task, error) {
	unavailable := []fm.Task{}
	if i.Status != "running" {
		return unavailable, nil
	}
	var tasks []entity.FlowTask
	if e := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: bizctx.TenantID(ctx), InstanceId: i.Id, Kind: "approval", Status: "pending"}).Fields(taskFields).Order("id").Limit(maxStepRecipients).Scan(&tasks); e != nil {
		return nil, e
	}
	assignees := make([]string, 0, len(tasks))
	for _, task := range tasks {
		assignees = append(assignees, strconv.FormatInt(task.AssigneeId, 10))
	}
	handlers, e := handlersTx(ctx, tx, assignees)
	if e != nil {
		return nil, e
	}
	for index, task := range tasks {
		if !handlers[assignees[index]] {
			unavailable = append(unavailable, taskOutput(task))
		}
	}
	return unavailable, nil
}
