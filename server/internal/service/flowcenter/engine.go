package flowcenter

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
	"vogo/utility/snowflake"
)

func (s *Service) StartInstance(ctx context.Context, in fm.StartInput) (id int64, err error) {
	if err = require(ctx, "flow:start"); err != nil {
		return
	}
	if !requestPattern.MatchString(in.RequestKey) || strings.TrimSpace(in.Title) == "" || len([]rune(in.Title)) > 128 || len([]rune(in.BusinessKey)) > 128 {
		return 0, invalid("flow.start_input_invalid")
	}
	if in.Priority != "normal" && in.Priority != "urgent" && in.Priority != "critical" {
		return 0, invalid("flow.priority_invalid")
	}
	hash := fingerprint(in)
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant, actor := bizctx.TenantID(ctx), bizctx.UserID(ctx)
		// Serialize only this applicant's capacity check, without exclusive user locks.
		if _, e := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenant+":flow-start:"+strconv.FormatInt(actor, 10)); e != nil {
			return e
		}
		var old entity.FlowInstance
		if e := optional(dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: tenant, RequestKey: in.RequestKey}).Fields("id,initiator_id,request_hash").Scan(&old)); e != nil {
			return e
		}
		if old.Id > 0 {
			if old.InitiatorId != actor || old.RequestHash != hash {
				return invalid("flow.request_key_used_by_other")
			}
			id = old.Id
			return nil
		}
		var d entity.FlowDefinition
		m := dao.FlowDefinition.Ctx(ctx).TX(tx).As("d").Where("d.tenant_id", tenant).Where("d.id", in.DefinitionID).Where("d.enabled", true).WhereGT("d.published_version_id", 0)
		if e := optional(launchFilter(m, ctx).Fields("d.id,d.published_version_id").Lock(gdb.LockForShare).Scan(&d)); e != nil {
			return e
		}
		if d.Id == 0 {
			return forbidden()
		}
		u, e := userTx(ctx, tx, actor, true)
		if e != nil {
			return e
		}
		runtime, e := configTx(ctx, tx)
		if e != nil {
			return e
		}
		if !runtime.Enabled {
			return invalid("flow.start_paused")
		}
		active, e := dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: tenant, InitiatorId: actor}).WhereIn("status", []string{"running", "returned", "blocked"}).Count()
		if e != nil {
			return e
		}
		if active >= runtime.MaxActive {
			return invalid("flow.active_limit_reached")
		}
		if in.BusinessKey != "" {
			count, e := dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: tenant, DefinitionId: in.DefinitionID, BusinessKey: in.BusinessKey}).WhereIn("status", []string{"running", "returned", "blocked"}).Count()
			if e != nil {
				return e
			}
			if count > 0 {
				return invalid("flow.business_key_in_progress")
			}
		}
		var v entity.FlowVersion
		if e = optional(dao.FlowVersion.Ctx(ctx).TX(tx).Where(do.FlowVersion{TenantId: tenant, Id: d.PublishedVersionId, DefinitionId: d.Id}).Fields("id,version,name,config").Scan(&v)); e != nil {
			return e
		}
		if v.Id == 0 {
			return invalid("flow.published_version_missing")
		}
		c, e := parseConfig(v.Config)
		if e != nil {
			return e
		}
		if e = validateConfig(c); e != nil {
			return e
		}
		if e = validateForm(c, in.FormData); e != nil {
			return e
		}
		id = snowflake.GenID()
		i := entity.FlowInstance{Id: id, TenantId: tenant, DefinitionId: d.Id, VersionId: v.Id, Version: v.Version, FlowName: v.Name, Number: buildFlowNumber(time.Now(), id), Title: strings.TrimSpace(in.Title), InitiatorId: actor, InitiatorName: userName(u), DeptId: u.DeptId, BusinessKey: in.BusinessKey, Priority: in.Priority, Status: "running", Round: 1, Revision: 1, ConfigSnapshot: v.Config, FormData: gjson.New(in.FormData)}
		_, e = dao.FlowInstance.Ctx(ctx).TX(tx).Data(do.FlowInstance{Id: i.Id, TenantId: tenant, DefinitionId: i.DefinitionId, VersionId: i.VersionId, Version: i.Version, FlowName: i.FlowName, Number: i.Number, Title: i.Title, InitiatorId: actor, InitiatorName: i.InitiatorName, DeptId: i.DeptId, BusinessKey: i.BusinessKey, RequestKey: in.RequestKey, RequestHash: hash, Priority: i.Priority, FormData: i.FormData, ConfigSnapshot: i.ConfigSnapshot}).Insert()
		if e != nil {
			// 两个人同时为同一业务编号发起：前面的检查都看不到对方，后写入的一方撞上「进行中业务编号唯一」索引。
			if uniqueConstraint(e) == flowInstanceBusinessActiveIndex {
				return invalid("flow.business_key_in_progress")
			}
			return e
		}
		if e = eventTx(ctx, tx, i, 0, "start", "", in.RequestKey, hash); e != nil {
			return e
		}
		return advanceTx(ctx, tx, &i, c, 0, runtime)
	})
	return
}

// buildFlowNumber 生成流程编号，日期取系统时区（time.Local 随 system.timezone 更新）。
func buildFlowNumber(now time.Time, id int64) string {
	return "FLOW" + now.In(time.Local).Format("20060102") + "-" + strconv.FormatInt(id, 10)
}

func advanceTx(ctx context.Context, tx gdb.TX, i *entity.FlowInstance, c fm.Config, start int, runtime fm.Runtime) error {
	for index := start; index < len(c.Steps); index++ {
		step := c.Steps[index]
		if !matches(step.Condition, i.FormData.Map()) {
			continue
		}
		people, reason, e := recipientsTx(ctx, tx, step, *i, nil)
		if e != nil {
			return e
		}
		i.StepIndex = index
		if len(people) == 0 {
			if step.Kind != "cc" {
				return blockTx(ctx, tx, i, index, reason)
			}
			// 抄送不能拦住审批：没有人可抄送时跳过这个节点，在操作记录里写明原因。
			if e := systemEventTx(ctx, tx, *i, "cc_skipped", index, reason); e != nil {
				return e
			}
			continue
		}
		if e := dispatchTx(ctx, tx, *i, step, people, runtime); e != nil {
			return e
		}
		if step.Kind == "approval" {
			i.Status = "running"
			return persistInstanceTx(ctx, tx, *i)
		}
	}
	i.StepIndex = len(c.Steps)
	// 引擎在每个命中的审批节点停下等待审批，走到这里且表单命中过审批节点，说明本次提交已经过审批。
	// 一个审批节点都没命中（例如条件字段没填，所有比较都不成立）时不能没人审批就通过：转为阻塞，由管理员终止或发起人撤回。
	if !matchesAnyApproval(c, i.FormData.Map()) {
		return blockTx(ctx, tx, i, len(c.Steps), i18n.M("flow.blocked_no_matching_step"))
	}
	return finishTx(ctx, tx, i, "approved", nil)
}

// dueAt 是现在派出的审批待办的截止时间：节点没有单独设时限时用运行配置的默认时限。
func dueAt(step fm.Step, runtime fm.Runtime) *gtime.Time {
	hours := step.DueHours
	if hours == 0 {
		hours = runtime.DefaultDueHours
	}
	return gtime.New(time.Now().Add(time.Duration(hours) * time.Hour))
}

// dispatchTx 在实例当前所在的节点给每个人派一条待办（或抄送），并发站内信。
func dispatchTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, step fm.Step, people []recipient, runtime fm.Runtime) error {
	for _, p := range people {
		id := snowflake.GenID()
		data := do.FlowTask{Id: id, TenantId: i.TenantId, InstanceId: i.Id, StepIndex: i.StepIndex, StepName: step.Name, Round: i.Round, AssigneeId: p.user.Id, AssigneeName: userName(p.user), OriginalUserId: p.original, Kind: step.Kind}
		titleKey := "flow.inbox_cc_title"
		if step.Kind == "approval" {
			titleKey = "flow.inbox_todo_title"
			data.DueAt = dueAt(step, runtime)
		}
		if _, e := dao.FlowTask.Ctx(ctx).TX(tx).Data(data).Insert(); e != nil {
			return e
		}
		if e := notifyTx(ctx, tx, i, p.user.Id, strconv.FormatInt(id, 10), taskNotice(titleKey, i, step.Name)); e != nil {
			return e
		}
	}
	return nil
}

// matchesAnyApproval 判断表单是否命中至少一个审批节点的条件。
func matchesAnyApproval(c fm.Config, data map[string]any) bool {
	for _, step := range c.Steps {
		if step.Kind == "approval" && matches(step.Condition, data) {
			return true
		}
	}
	return false
}

// blockTx 把实例转为阻塞，通知发起人和能处理它的管理员。事件请求键用系统命名空间，用户提交的请求键无法预先占用。
// 阻塞原因存编码和参数，操作记录和站内信读出时按查看人的语言渲染。
func blockTx(ctx context.Context, tx gdb.TX, i *entity.FlowInstance, index int, reason i18n.Message) error {
	i.Status = "blocked"
	if e := persistInstanceTx(ctx, tx, *i); e != nil {
		return e
	}
	if e := systemEventTx(ctx, tx, *i, "blocked", index, reason); e != nil {
		return e
	}
	if e := notifyTx(ctx, tx, *i, i.InitiatorId, blockedEventKey(*i), blockedNotice(*i, reason)); e != nil {
		return e
	}
	return notifyManagersTx(ctx, tx, *i, blockedEventKey(*i), reason)
}

// systemEventTx 写一条系统记录（见 systemCommentActions）：同一轮同一个节点的同一种记录只有一条。操作人留空，读出时显示为「系统」，
// 不能记成触发它的审批人。
func systemEventTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, action string, index int, reason i18n.Message) error {
	key := fm.SystemEventKey(action, strconv.Itoa(i.Round), strconv.Itoa(index))
	_, e := dao.FlowEvent.Ctx(ctx).TX(tx).Data(do.FlowEvent{Id: snowflake.GenID(), TenantId: i.TenantId, InstanceId: i.Id, Action: action,
		Comment: reason.Key, TextParams: i18n.ParamsJSON(reason.Params), RequestKey: key}).Insert()
	return e
}

// blockedEventKey 是实例当前这次阻塞的记录的请求键：阻塞时实例停在这一轮的这个节点上。
func blockedEventKey(i entity.FlowInstance) string {
	return fm.SystemEventKey("blocked", strconv.Itoa(i.Round), strconv.Itoa(i.StepIndex))
}

// persistInstanceTx 写回实例的状态、位置和表单。结束时间、重新提交期限按 i 里的写，空值写成 NULL：重新提交期限只在退回时有，
// 离开退回状态就清掉。
func persistInstanceTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance) error {
	columns := dao.FlowInstance.Columns()
	data := g.Map{columns.Status: i.Status, columns.StepIndex: i.StepIndex, columns.Round: i.Round, columns.FormData: i.FormData, columns.EndedAt: i.EndedAt, columns.ResubmitBy: i.ResubmitBy}
	return one(dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: i.TenantId, Id: i.Id, Revision: i.Revision}).Data(data).Update())
}

// finishTx 结束流程并把结果通知发起人。reason 是拒绝、终止的原因：人填的意见（字符串）或系统的说明（i18n.Message），没有时传 nil。
// 发起人自己撤回、终止的不用再通知他。
func finishTx(ctx context.Context, tx gdb.TX, i *entity.FlowInstance, status string, reason any) error {
	i.Status = status
	i.EndedAt = gtime.Now()
	if _, e := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: i.TenantId, InstanceId: i.Id, Status: "pending", Kind: "approval"}).Data(do.FlowTask{Status: "cancelled", CompletedAt: gtime.Now()}).Update(); e != nil {
		return e
	}
	if e := persistInstanceTx(ctx, tx, *i); e != nil {
		return e
	}
	if bizctx.UserID(ctx) == i.InitiatorId {
		return nil
	}
	return notifyTx(ctx, tx, *i, i.InitiatorId, fmt.Sprintf("result_%d_%s", i.Round, status), resultNotice(*i, status, reason))
}
