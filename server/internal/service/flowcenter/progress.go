package flowcenter

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
	"vogo/utility/viewtime"
)

const (
	// maxListHandlers 是列表里一个实例最多显示几个当前处理人。
	maxListHandlers = 3
	// maxProgressPeople 是详情进度里一个节点最多显示几个人。
	maxProgressPeople = 10
)

// currentStepColumn 是没有结束的实例停在的节点名；表单没有命中任何审批节点的阻塞没有停在哪个节点上，为空。
const currentStepColumn = "CASE WHEN i.ended_at IS NULL THEN COALESCE(i.config_snapshot->'steps'->i.step_index->>'name','') ELSE '' END AS current_step"

// myDueOrder 是待办的排序：先按紧急程度，同级按本人这条待办的截止时间从早到晚。
func myDueOrder(ctx context.Context) gdb.Raw {
	return gdb.Raw("CASE i.priority WHEN 'critical' THEN 0 WHEN 'urgent' THEN 1 ELSE 2 END, " +
		"(SELECT MIN(ft.due_at) FROM flow_task ft WHERE ft.tenant_id=i.tenant_id AND ft.instance_id=i.id AND ft.kind='approval' AND ft.status='pending' AND ft.assignee_id=" +
		strconv.FormatInt(bizctx.UserID(ctx), 10) + "), i.created_at DESC, i.id DESC")
}

// fillHandlersTx 给一页实例补上当前处理人和截止时间：进行中的取未办的审批待办，已退回的等发起人重新提交。
// mine 为真（待办视图）时截止时间取本人那条待办的。
func fillHandlersTx(ctx context.Context, tx gdb.TX, items []fm.Instance, mine bool) error {
	ids := []int64{}
	for _, item := range items {
		if item.Status == "running" {
			ids = append(ids, item.ID)
		}
	}
	type pendingRow struct {
		InstanceId int64       `json:"instance_id"`
		Total      int         `json:"total"`
		Names      string      `json:"names"`
		DueAt      *gtime.Time `json:"due_at"`
	}
	pending := map[int64]pendingRow{}
	if len(ids) > 0 {
		due := "MIN(due_at)"
		if mine {
			due += " FILTER (WHERE assignee_id=" + strconv.FormatInt(bizctx.UserID(ctx), 10) + ")"
		}
		var rows []pendingRow
		if e := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: bizctx.TenantID(ctx), Kind: "approval", Status: "pending"}).WhereIn("instance_id", ids).
			Fields("instance_id, COUNT(1) AS total, array_to_json((array_agg(assignee_name ORDER BY id))[1:" + strconv.Itoa(maxListHandlers) + "])::text AS names, " + due + " AS due_at").
			Group("instance_id").Scan(&rows); e != nil {
			return e
		}
		for _, row := range rows {
			pending[row.InstanceId] = row
		}
	}
	for index := range items {
		item := &items[index]
		item.CurrentHandlers = []string{}
		if item.Status == "returned" {
			item.CurrentHandlers, item.CurrentHandlerTotal = []string{item.InitiatorName}, 1
		}
		if row, ok := pending[item.ID]; ok {
			if e := json.Unmarshal([]byte(row.Names), &item.CurrentHandlers); e != nil {
				return e
			}
			item.CurrentHandlerTotal, item.DueAt = row.Total, viewtime.Format(row.DueAt)
		}
	}
	return nil
}

// progressTx 返回每个节点走到了哪一步、由谁办理。每个节点取它最近一轮的任务：重试、重新提交后以新一轮的为准。
func progressTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, c fm.Config) ([]fm.Progress, error) {
	var tasks []entity.FlowTask
	if e := tx.Model("flow_task t").Ctx(ctx).Unscoped().Where("t.tenant_id", bizctx.TenantID(ctx)).Where("t.instance_id", i.Id).
		Where("t.round=(SELECT MAX(m.round) FROM flow_task m WHERE m.tenant_id=t.tenant_id AND m.instance_id=t.instance_id AND m.step_index=t.step_index)").
		Fields("t.step_index,t.assignee_id,t.assignee_name,t.status").Order("t.step_index,t.id").Scan(&tasks); optional(e) != nil {
		return nil, e
	}
	people := map[int][]entity.FlowTask{}
	for _, task := range tasks {
		people[task.StepIndex] = append(people[task.StepIndex], task)
	}
	progress := make([]fm.Progress, 0, len(c.Steps))
	for index, step := range c.Steps {
		item := fm.Progress{Name: step.Name, Kind: step.Kind, Mode: step.Mode, Status: stepStatus(i, step, index, len(people[index]) > 0), People: []fm.ProgressPerson{}}
		// 重新提交后还没走到的节点，上一轮的处理人不算数。
		if item.Status != "waiting" && item.Status != "skipped" {
			item.PeopleTotal = len(people[index])
			for _, task := range people[index][:min(len(people[index]), maxProgressPeople)] {
				item.People = append(item.People, fm.ProgressPerson{ID: task.AssigneeId, Name: task.AssigneeName, Status: task.Status})
			}
		}
		progress = append(progress, item)
	}
	return progress, nil
}

// stepStatus 判断一个节点的进度。没命中条件的节点会被跳过，还没走到时就能看出来：表单只有重新提交时才变。
func stepStatus(i entity.FlowInstance, step fm.Step, index int, hasTasks bool) string {
	switch {
	case !matches(step.Condition, i.FormData.Map()):
		return "skipped"
	case index > i.StepIndex:
		return "waiting"
	case index < i.StepIndex:
		if step.Kind == "cc" && !hasTasks {
			return "skipped" // 没有人可抄送
		}
		return "done"
	}
	switch i.Status {
	case "running":
		return "current"
	case "blocked", "returned", "rejected":
		return i.Status
	}
	return "stopped"
}
