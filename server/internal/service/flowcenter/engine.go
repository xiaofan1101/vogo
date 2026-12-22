package flowcenter

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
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
		i := entity.FlowInstance{Id: id, TenantId: tenant, DefinitionId: d.Id, VersionId: v.Id, Version: v.Version, FlowName: v.Name, Number: "FLOW" + time.Now().UTC().Format("20060102") + "-" + strconv.FormatInt(id, 10), Title: strings.TrimSpace(in.Title), InitiatorId: actor, InitiatorName: userName(u), DeptId: u.DeptId, BusinessKey: in.BusinessKey, Priority: in.Priority, Status: "running", Round: 1, Revision: 1, ConfigSnapshot: v.Config, FormData: gjson.New(in.FormData)}
		_, e = dao.FlowInstance.Ctx(ctx).TX(tx).Data(do.FlowInstance{Id: i.Id, TenantId: tenant, DefinitionId: i.DefinitionId, VersionId: i.VersionId, Version: i.Version, FlowName: i.FlowName, Number: i.Number, Title: i.Title, InitiatorId: actor, InitiatorName: i.InitiatorName, DeptId: i.DeptId, BusinessKey: i.BusinessKey, RequestKey: in.RequestKey, RequestHash: hash, Priority: i.Priority, FormData: i.FormData, ConfigSnapshot: i.ConfigSnapshot}).Insert()
		if e != nil {
			// 两个人同时为同一业务编号发起：前面的检查都看不到对方，后写入的一方撞上「进行中业务编号唯一」索引。
			if uniqueConstraint(e) == flowInstanceBusinessActiveIndex {
				return invalid("flow.business_key_in_progress")
			}
			return e
		}
		if e = eventTx(ctx, tx, i, 0, "start", "", nil, in.RequestKey, hash); e != nil {
			return e
		}
		return advanceTx(ctx, tx, &i, c, 0, runtime)
	})
	return
}

type recipient struct {
	user     entity.AdminUser
	original int64
}

func recipientsTx(ctx context.Context, tx gdb.TX, step fm.Step, initiator int64) ([]recipient, error) {
	tenant := bizctx.TenantID(ctx)
	ids := []int64{}
	switch step.AssigneeType {
	case "initiator":
		ids = []int64{initiator}
	case "users":
		var e error
		ids, e = positiveIDs(step.UserIDs)
		if e != nil {
			return nil, e
		}
	case "roles":
		roles, e := positiveIDs(step.RoleIDs)
		if e != nil {
			return nil, e
		}
		rows, e := tx.Model(consts.EffectiveUserRolesSQL+" ur").Ctx(ctx).Unscoped().InnerJoin("admin_role r", "r.id=ur.role_id AND r.tenant_id=ur.tenant_id AND r.deleted_at IS NULL AND r.status=1 AND (r.valid_from IS NULL OR r.valid_from<=NOW()) AND (r.valid_until IS NULL OR r.valid_until>=NOW())").Where("ur.tenant_id", tenant).WhereIn("ur.role_id", roles).Fields("DISTINCT ur.user_id").Order("ur.user_id").Limit(101).Array()
		if e != nil {
			return nil, e
		}
		for _, r := range rows {
			ids = append(ids, r.Int64())
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > 100 {
		return nil, invalid("flow.step_assignees_too_many")
	}
	var users []entity.AdminUser
	if e := userQuery(ctx, tx).WhereIn("id", ids).Fields("id,username,real_name,dept_id").Order("id").Lock(gdb.LockForShare).Scan(&users); e != nil {
		return nil, e
	}
	// Explicitly assigned missing users block the node; a role resolves its current active members.
	if step.AssigneeType != "roles" && len(users) != len(ids) {
		return nil, nil
	}
	// 发起人不能审批自己的申请：审批节点按角色或指定用户分到发起人时跳过他；跳过后节点没人就阻塞，
	// 和找不到处理人时一样由管理员处理。抄送节点照常抄送给发起人。
	if step.Kind == "approval" {
		users = slices.DeleteFunc(users, func(u entity.AdminUser) bool { return u.Id == initiator })
		if len(users) == 0 {
			return nil, nil
		}
	}
	out := []recipient{}
	seen := map[int64]bool{}
	for _, u := range users {
		original := u.Id
		var delegate entity.FlowDelegation
		if e := optional(dao.FlowDelegation.Ctx(ctx).TX(tx).Where(do.FlowDelegation{TenantId: tenant, UserId: u.Id, Enabled: true}).WhereLTE("starts_at", gtime.Now()).WhereGT("ends_at", gtime.Now()).Fields("delegate_id").Scan(&delegate)); e != nil {
			return nil, e
		}
		// 受托人是发起人时不套用委托，否则发起人能审批自己的申请；受托人已失效时任务留给原处理人，
		// 不能因为一条失效委托让整个节点（可能是上百人的角色）没有处理人而阻塞。
		if delegate.DelegateId > 0 && delegate.DelegateId != initiator {
			var candidate entity.AdminUser
			if e := optional(userQuery(ctx, tx).Where("id", delegate.DelegateId).Fields("id,username,real_name,dept_id").Lock(gdb.LockForShare).Scan(&candidate)); e != nil {
				return nil, e
			}
			if candidate.Id > 0 {
				u = candidate
			}
		}
		if !seen[u.Id] {
			out = append(out, recipient{u, original})
			seen[u.Id] = true
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].user.Id < out[b].user.Id })
	return out, nil
}
func advanceTx(ctx context.Context, tx gdb.TX, i *entity.FlowInstance, c fm.Config, start int, runtime fm.Runtime) error {
	for index := start; index < len(c.Steps); index++ {
		step := c.Steps[index]
		if !matches(step.Condition, i.FormData.Map()) {
			continue
		}
		people, e := recipientsTx(ctx, tx, step, i.InitiatorId)
		if e != nil {
			return e
		}
		i.StepIndex = index
		if len(people) == 0 {
			return blockTx(ctx, tx, i, index, i18n.M("flow.blocked_no_assignee", i18n.Params{"step": step.Name}))
		}
		hours := step.DueHours
		if hours == 0 {
			hours = runtime.DefaultDueHours
		}
		for _, p := range people {
			id := snowflake.GenID()
			data := do.FlowTask{Id: id, TenantId: i.TenantId, InstanceId: i.Id, StepIndex: index, StepName: step.Name, Round: i.Round, AssigneeId: p.user.Id, AssigneeName: userName(p.user), OriginalUserId: p.original, Kind: step.Kind}
			if step.Kind == "approval" {
				data.DueAt = gtime.New(time.Now().Add(time.Duration(hours) * time.Hour))
			}
			if _, e := dao.FlowTask.Ctx(ctx).TX(tx).Data(data).Insert(); e != nil {
				return e
			}
			titleKey := "flow.inbox_todo_title"
			if step.Kind == "cc" {
				titleKey = "flow.inbox_cc_title"
			}
			if e := notifyTx(ctx, tx, *i, p.user.Id, strconv.FormatInt(id, 10), taskNotice(titleKey, *i, step.Name)); e != nil {
				return e
			}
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
	return finishTx(ctx, tx, i, "approved")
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

// blockTx 把实例转为阻塞并通知发起人。事件请求键用系统命名空间，用户提交的请求键无法预先占用。
// 阻塞原因存编码和参数，操作记录和站内信读出时按查看人的语言渲染。
func blockTx(ctx context.Context, tx gdb.TX, i *entity.FlowInstance, index int, reason i18n.Message) error {
	i.Status = "blocked"
	if e := persistInstanceTx(ctx, tx, *i); e != nil {
		return e
	}
	key := fm.SystemEventKey("blocked", strconv.Itoa(i.Round), strconv.Itoa(index))
	if e := eventTx(ctx, tx, *i, 0, "blocked", reason.Key, reason.Params, key, ""); e != nil {
		return e
	}
	return notifyTx(ctx, tx, *i, i.InitiatorId, key, blockedNotice(*i, reason))
}
func persistInstanceTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance) error {
	return one(dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: i.TenantId, Id: i.Id, Revision: i.Revision}).Data(do.FlowInstance{Status: i.Status, StepIndex: i.StepIndex, Round: i.Round, FormData: i.FormData, EndedAt: i.EndedAt}).Update())
}
func finishTx(ctx context.Context, tx gdb.TX, i *entity.FlowInstance, status string) error {
	i.Status = status
	i.EndedAt = gtime.Now()
	if _, e := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: i.TenantId, InstanceId: i.Id, Status: "pending", Kind: "approval"}).Data(do.FlowTask{Status: "cancelled", CompletedAt: gtime.Now()}).Update(); e != nil {
		return e
	}
	if e := persistInstanceTx(ctx, tx, *i); e != nil {
		return e
	}
	return notifyTx(ctx, tx, *i, i.InitiatorId, fmt.Sprintf("result_%d_%s", i.Round, status), resultNotice(*i, status))
}
