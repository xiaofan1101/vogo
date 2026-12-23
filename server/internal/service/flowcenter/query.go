package flowcenter

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

// viewCodes 是能看流程实例的权限：有其中一个就能查列表、打开详情，看得到哪些实例再按参与人和数据范围限定。
var viewCodes = []string{"flow:task:list", handleTaskCode, "flow:instance:list", manageCode, "flow:start"}

func related(q *gdb.Model, ctx context.Context) *gdb.Model {
	return q.Where(`(i.initiator_id=? OR EXISTS(SELECT 1 FROM flow_task ft WHERE ft.tenant_id=i.tenant_id AND ft.instance_id=i.id AND (ft.assignee_id=? OR ft.original_user_id=?)) OR EXISTS(SELECT 1 FROM flow_event fe WHERE fe.tenant_id=i.tenant_id AND fe.instance_id=i.id AND fe.actor_id=?))`, bizctx.UserID(ctx), bizctx.UserID(ctx), bizctx.UserID(ctx), bizctx.UserID(ctx))
}

// handledBy 只留下当前用户办过的实例：审批过的、标为已阅的抄送、转交出去的。转交后待办换成了接收人，只有操作记录里还有他
// （flow_event_transfer_idx）。用 IN 子查询先按人找出实例，不逐个实例去查待办和操作记录。
func handledBy(q *gdb.Model, ctx context.Context) *gdb.Model {
	tenant, user := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	return q.Where(`i.id IN (SELECT ft.instance_id FROM flow_task ft WHERE ft.tenant_id=? AND ft.assignee_id=? AND (ft.kind='approval' AND ft.status IN ('approved','rejected','returned') OR ft.kind='cc' AND ft.status='read')
 UNION ALL SELECT fe.instance_id FROM flow_event fe WHERE fe.tenant_id=? AND fe.actor_id=? AND fe.action='transfer')`, tenant, user, tenant, user)
}
func managementScope(ctx context.Context, m *gdb.Model) (*gdb.Model, error) {
	scope, e := systemaccess.CurrentDataScope(ctx)
	if e != nil {
		return nil, e
	}
	if scope.Scope == systemaccess.DataScopeAll {
		return m, nil
	}
	ids := []int64{}
	seen := map[int64]bool{}
	for _, id := range append(scope.DeptTreeIds, scope.DeptId) {
		if id > 0 && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	if scope.Scope == systemaccess.DataScopeSelf {
		if len(scope.DeptTreeIds) == 0 {
			return m.Where("i.initiator_id", scope.UserId), nil
		}
		return m.Where("(i.initiator_id=? OR i.dept_id IN (?))", scope.UserId, scope.DeptTreeIds), nil
	}
	if len(ids) == 0 {
		return m.Where("1=0"), nil
	}
	return m.WhereIn("i.dept_id", ids), nil
}
func canAccessInstance(ctx context.Context, tx gdb.TX, id int64, manage bool) (bool, error) {
	m := dao.FlowInstance.Ctx(ctx).TX(tx).As("i").Where("i.tenant_id", bizctx.TenantID(ctx)).Where("i.id", id)
	if manage {
		if e := require(ctx, "flow:instance:manage"); e != nil {
			return false, e
		}
		var e error
		m, e = managementScope(ctx, m)
		if e != nil {
			return false, e
		}
	} else {
		m = related(m, ctx)
	}
	n, e := m.Count()
	return n == 1, e
}

// totalCapped 表示总数到了上限（页面列表只数到 pgmodel.ListTotalCap 条）。
func (s *Service) Instances(ctx context.Context, q fm.Query) (items []fm.Instance, total int, totalCapped bool, err error) {
	items = []fm.Instance{}
	if err = require(ctx, viewCodes...); err != nil {
		return
	}
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		m := dao.FlowInstance.Ctx(ctx).TX(tx).As("i").Where("i.tenant_id", bizctx.TenantID(ctx))
		var e error
		switch q.View {
		case "manage":
			if e = require(ctx, "flow:instance:manage"); e != nil {
				return e
			}
			m, e = managementScope(ctx, m)
			if e != nil {
				return e
			}
		case "mine":
			m = m.Where("i.initiator_id", bizctx.UserID(ctx))
		case "todo", "cc":
			kind := "approval"
			if q.View == "cc" {
				kind = "cc"
			}
			m = m.Where("EXISTS(SELECT 1 FROM flow_task ft WHERE ft.tenant_id=i.tenant_id AND ft.instance_id=i.id AND ft.assignee_id=? AND ft.kind=? AND ft.status='pending')", bizctx.UserID(ctx), kind)
		case "done":
			m = handledBy(m, ctx)
		default:
			m = related(m, ctx)
		}
		if q.Keyword != "" {
			m = m.Where("(i.title ILIKE ? OR i.number ILIKE ? OR i.business_key ILIKE ?)", pgmodel.LikeContains(q.Keyword), pgmodel.LikeContains(q.Keyword), pgmodel.LikeContains(q.Keyword))
		}
		if q.Status != "" {
			m = m.Where("i.status", q.Status)
		}
		if q.Priority != "" {
			m = m.Where("i.priority", q.Priority)
		}
		if q.DefinitionID > 0 {
			m = m.Where("i.definition_id", q.DefinitionID)
		}
		if q.InitiatorID > 0 {
			m = m.Where("i.initiator_id", q.InitiatorID)
		}
		if q.DeptID > 0 {
			m = m.Where("i.dept_id", q.DeptID)
		}
		for _, p := range []struct{ value, op string }{{q.CreatedFrom, ">="}, {q.CreatedTo, "<="}} {
			if p.value != "" {
				t := gtime.New(p.value)
				if t == nil || t.IsZero() {
					return invalid("flow.datetime_invalid")
				}
				m = m.Where("i.created_at "+p.op+" ?", t)
			}
		}
		overdue := `EXISTS(SELECT 1 FROM flow_task ft WHERE ft.tenant_id=i.tenant_id AND ft.instance_id=i.id AND ft.kind='approval' AND ft.status='pending' AND ft.due_at<NOW())`
		if q.Overdue {
			m = m.Where(overdue)
		}
		total, totalCapped, e = pgmodel.ListTotal(ctx, m)
		if e != nil {
			return e
		}
		p, n := bounds(q)
		order := "i.created_at DESC, i.id DESC"
		if q.View == "todo" {
			order = string(myDueOrder(ctx))
		}
		pageModel, e := pgmodel.LargePage(m, "i.id", order, pgmodel.ListPage{Page: p, Size: n, Total: total, TotalCapped: totalCapped})
		if e != nil {
			return e
		}
		var rows []instanceRow
		if e = pageModel.Fields(instanceFields + "," + overdue + " AS overdue").Scan(&rows); e != nil {
			return e
		}
		for _, r := range rows {
			items = append(items, instanceOutput(r))
		}
		return fillHandlersTx(ctx, tx, items, q.View == "todo")
	})
	return
}

const taskFields = "id,step_index,step_name,round,assignee_id,assignee_name,original_user_id,kind,status,due_at,completed_at"

func (s *Service) Detail(ctx context.Context, id int64, pages ...fm.DetailPages) (out fm.Detail, err error) {
	if err = require(ctx, viewCodes...); err != nil {
		return
	}
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		allowed, e := canAccessInstance(ctx, tx, id, false)
		if e != nil {
			return e
		}
		manage, e := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{"flow:instance:manage"})
		if e != nil {
			return e
		}
		if manage {
			manage, e = canAccessInstance(ctx, tx, id, true)
			if e != nil {
				return e
			}
		}
		if !allowed && !manage {
			return forbidden()
		}
		out.CanManage = manage
		var row instanceRow
		if e = dao.FlowInstance.Ctx(ctx).TX(tx).As("i").Where("i.tenant_id", bizctx.TenantID(ctx)).Where("i.id", id).Fields(instanceFields + ",i.config_snapshot,i.form_data").Scan(&row); e != nil {
			return e
		}
		i := row.FlowInstance
		instances := []fm.Instance{instanceOutput(row)}
		if e = fillHandlersTx(ctx, tx, instances, false); e != nil {
			return e
		}
		out.Instance = instances[0]
		out.Config, e = parseConfig(i.ConfigSnapshot)
		if e != nil {
			return e
		}
		if out.Progress, e = progressTx(ctx, tx, i, out.Config); e != nil {
			return e
		}
		if i.Status == "blocked" {
			reasons, e := blockedReasonsTx(ctx, tx, []entity.FlowInstance{i})
			if e != nil {
				return e
			}
			out.BlockedReason = reasons[i.Id]
		}
		out.FormData = i.FormData.Map()
		out.Tasks = []fm.Task{}
		out.PendingTasks = []fm.Task{}
		out.UnavailableTasks = []fm.Task{}
		var history fm.DetailPages
		if len(pages) > 0 {
			history = pages[0]
		}
		if history.TaskPage > 1000000 || history.EventPage > 1000000 {
			return invalid("flow.page_out_of_range")
		}
		if history.TaskPageSize < 0 || history.EventPageSize < 0 {
			return invalid("common.page_size_too_small")
		}
		if history.TaskPageSize > 100 || history.EventPageSize > 100 {
			return invalid("common.page_size_max_100")
		}
		if history.TaskPageSize == 0 {
			history.TaskPageSize = 10
		}
		if history.EventPageSize == 0 {
			history.EventPageSize = 10
		}
		taskQuery := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: bizctx.TenantID(ctx), InstanceId: id})
		out.TaskTotal, e = taskQuery.Count()
		if e != nil {
			return e
		}
		eventQuery := dao.FlowEvent.Ctx(ctx).TX(tx).Where(do.FlowEvent{TenantId: bizctx.TenantID(ctx), InstanceId: id})
		out.EventTotal, e = eventQuery.Count()
		if e != nil {
			return e
		}
		out.Events = []fm.Event{}
		var tasks []entity.FlowTask
		if e = taskQuery.Fields(taskFields).OrderDesc("round").OrderDesc("step_index").OrderDesc("id").Page(max(1, history.TaskPage), history.TaskPageSize).Scan(&tasks); e != nil {
			return e
		}
		for _, task := range tasks {
			out.Tasks = append(out.Tasks, taskOutput(task))
		}
		var pending []entity.FlowTask
		// Action cards are independent of history pagination; processing a batch
		// reveals the next pending cards without loading unbounded history.
		if e = dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: bizctx.TenantID(ctx), InstanceId: id, AssigneeId: bizctx.UserID(ctx), Status: "pending"}).Fields(taskFields).Order("round,step_index,id").Limit(100).Scan(&pending); e != nil {
			return e
		}
		for _, task := range pending {
			out.PendingTasks = append(out.PendingTasks, taskOutput(task))
		}
		if manage {
			if out.UnavailableTasks, e = unavailableTasksTx(ctx, tx, i); e != nil {
				return e
			}
		}
		var events []entity.FlowEvent
		if e = eventQuery.Fields("id,actor_id,actor_name,action,comment,text_params,created_at").OrderDesc("created_at").OrderDesc("id").Page(max(1, history.EventPage), history.EventPageSize).Scan(&events); e != nil {
			return e
		}
		for _, v := range events {
			out.Events = append(out.Events, eventOutput(ctx, v))
		}
		return nil
	})
	return
}
func (s *Service) Delegation(ctx context.Context) (out fm.Delegation, err error) {
	if err = require(ctx, "flow:task:handle"); err != nil {
		return
	}
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var d entity.FlowDelegation
		if e := optional(dao.FlowDelegation.Ctx(ctx).TX(tx).Where(do.FlowDelegation{TenantId: bizctx.TenantID(ctx), UserId: bizctx.UserID(ctx)}).Fields("delegate_id,starts_at,ends_at,enabled,revision").Scan(&d)); e != nil {
			return e
		}
		out = fm.Delegation{DelegateID: d.DelegateId, StartsAt: viewtime.Format(d.StartsAt), EndsAt: viewtime.Format(d.EndsAt), Enabled: d.Enabled, Revision: d.Revision}
		return nil
	})
	return
}
func (s *Service) UpdateDelegation(ctx context.Context, in fm.Delegation) error {
	if e := require(ctx, "flow:task:handle"); e != nil {
		return e
	}
	if !in.Enabled && in.Revision > 0 {
		// Revoking a delegation must remain possible after its recipient expires.
		return transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			return one(dao.FlowDelegation.Ctx(ctx).TX(tx).
				Where(do.FlowDelegation{TenantId: bizctx.TenantID(ctx), UserId: bizctx.UserID(ctx), Revision: in.Revision}).
				Data(do.FlowDelegation{Enabled: false, Revision: in.Revision + 1}).Update())
		})
	}
	start, e1 := time.Parse(time.RFC3339, in.StartsAt)
	end, e2 := time.Parse(time.RFC3339, in.EndsAt)
	if e1 != nil || e2 != nil || !end.After(start) || end.Sub(start) > 366*24*time.Hour {
		return invalid("flow.delegation_range_invalid")
	}
	if in.DelegateID <= 0 {
		return invalid("flow.delegate_required")
	}
	if in.DelegateID == bizctx.UserID(ctx) {
		return invalid("flow.delegate_self")
	}
	return transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, e := receiverUserTx(ctx, tx, in.DelegateID); e != nil {
			return e
		}
		if in.Enabled {
			if e := requireHandlerTx(ctx, tx, in.DelegateID); e != nil {
				return e
			}
		}
		d := do.FlowDelegation{DelegateId: in.DelegateID, StartsAt: gtime.New(start), EndsAt: gtime.New(end), Enabled: in.Enabled, Revision: in.Revision + 1}
		if in.Revision == 0 {
			d.Id = snowflake.GenID()
			d.TenantId = bizctx.TenantID(ctx)
			d.UserId = bizctx.UserID(ctx)
			return one(dao.FlowDelegation.Ctx(ctx).TX(tx).Data(d).InsertIgnore())
		}
		return one(dao.FlowDelegation.Ctx(ctx).TX(tx).Where(do.FlowDelegation{TenantId: bizctx.TenantID(ctx), UserId: bizctx.UserID(ctx), Revision: in.Revision}).Data(d).Update())
	})
}

func taskOutput(t entity.FlowTask) fm.Task {
	return fm.Task{ID: t.Id, StepIndex: t.StepIndex, StepName: t.StepName, Round: t.Round, AssigneeID: t.AssigneeId, AssigneeName: t.AssigneeName, OriginalUserID: t.OriginalUserId, Kind: t.Kind, Status: t.Status, DueAt: viewtime.Format(t.DueAt), CompletedAt: viewtime.Format(t.CompletedAt)}
}
