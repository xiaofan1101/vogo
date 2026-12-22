package flowcenter

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
	systemaccess "vogo/internal/service/system/access"
)

// maxStepRecipients 是一个节点最多派给多少人；按角色指定时只数真正能收到待办的成员。
const maxStepRecipients = 100

// handleTaskCode 是「办理流程任务」的权限码：没有它的人收到审批待办也办不了。
const handleTaskCode = "flow:task:handle"

type recipient struct {
	user     entity.AdminUser
	original int64
}

// withPermission 只留下有给定权限之一的账号。
func withPermission(ctx context.Context, tx gdb.TX, users *gdb.Model, codes ...string) *gdb.Model {
	return users.Where("id IN (?)", systemaccess.UsersWithRolesOrButtonsModel(ctx, tx, bizctx.TenantID(ctx),
		[]string{consts.RoleCodePlatformSuperAdmin}, codes))
}

// withHandlePermission 只留下有「办理流程任务」权限的账号。
func withHandlePermission(ctx context.Context, tx gdb.TX, users *gdb.Model) *gdb.Model {
	return withPermission(ctx, tx, users, handleTaskCode)
}

// stepAudience 查按角色指定的节点此刻能派给的账号：审批要能办理，抄送要能查看流程（收到通知打得开）。
func stepAudience(ctx context.Context, tx gdb.TX, kind string) *gdb.Model {
	if kind == "approval" {
		return withHandlePermission(ctx, tx, userQuery(ctx, tx))
	}
	return withPermission(ctx, tx, userQuery(ctx, tx), viewCodes...)
}

// approverQuery 查能审批这个发起人的申请的账号：有效、有办理权限、不是发起人本人（发起人不能审批自己的申请）。
func approverQuery(ctx context.Context, tx gdb.TX, initiator int64) *gdb.Model {
	return withHandlePermission(ctx, tx, userQuery(ctx, tx)).WhereNot("id", initiator)
}

// roleMemberQuery 查给定角色此刻生效的成员（ur.role_id、ur.user_id）；角色停用、过期或已删除时没有成员。
func roleMemberQuery(ctx context.Context, tx gdb.TX, roles []string) *gdb.Model {
	return tx.Model(consts.EffectiveUserRolesSQL+" ur").Ctx(ctx).Unscoped().
		InnerJoin("admin_role r", "r.id=ur.role_id AND r.tenant_id=ur.tenant_id AND r.deleted_at IS NULL AND r.status=1 AND (r.valid_from IS NULL OR r.valid_from<=NOW()) AND (r.valid_until IS NULL OR r.valid_until>=NOW())").
		Where("ur.tenant_id", bizctx.TenantID(ctx)).WhereIn("ur.role_id", roles)
}

// crowdedTx 判断按角色指定的节点是不是超过了人数上限：审批只数能办理的成员，抄送只数能查看流程的成员。发布和流程体检用，
// 派待办时由 recipientsTx 去掉发起人再核对。
func crowdedTx(ctx context.Context, tx gdb.TX, step fm.Step) (bool, error) {
	if step.AssigneeType != "roles" {
		return false, nil
	}
	ids, e := stepAudience(ctx, tx, step.Kind).Where("id IN (?)", roleMemberQuery(ctx, tx, step.RoleIDs).Fields("ur.user_id")).Fields("id").Limit(maxStepRecipients + 1).Array()
	return len(ids) > maxStepRecipients, e
}

// recipientsTx 返回这个节点派给哪些人；没有人可派时 people 为空，reason 是原因。
//   - 审批节点只派给 approverQuery 里的人。按指定用户时，除发起人外缺一个就算没有有效处理人；按角色时取能办理的成员。
//   - 抄送节点派给仍有效、能查看流程的人，不要求办理权限，指定的人里有失效或看不了的只跳过他。
//   - 处理人是发起人的部门负责人时，见 deptLeaderTx。
//
// substitute 是管理员改派时指定的接手人：由他顶替这个审批节点里办不了的人，其余办得了的照常派。平时传 nil。
func recipientsTx(ctx context.Context, tx gdb.TX, step fm.Step, i entity.FlowInstance, substitute *entity.AdminUser) (people []recipient, reason i18n.Message, err error) {
	initiator := i.InitiatorId
	reason = i18n.M("flow.blocked_no_assignee", i18n.Params{"step": step.Name})
	approval := step.Kind == "approval"
	query := stepAudience(ctx, tx, step.Kind)
	if approval {
		query = approverQuery(ctx, tx, initiator)
	}
	assigned := 0
	switch step.AssigneeType {
	case "initiator":
		query = query.Where("id", initiator)
	case "users":
		ids, e := positiveIDs(step.UserIDs)
		if e != nil {
			return nil, reason, e
		}
		if approval {
			ids = slices.DeleteFunc(ids, func(id int64) bool { return id == initiator })
		}
		assigned = len(ids)
		query = query.WhereIn("id", ids)
	case "deptLeader":
		leader, e := deptLeaderTx(ctx, tx, i)
		if e != nil {
			return nil, reason, e
		}
		if leader == 0 {
			reason = i18n.M("flow.blocked_no_dept_leader", i18n.Params{"step": step.Name})
		}
		assigned = 1
		query = query.Where("id", leader)
	case "roles":
		query = query.Where("id IN (?)", roleMemberQuery(ctx, tx, step.RoleIDs).Fields("ur.user_id"))
	default:
		return nil, reason, nil
	}
	var users []entity.AdminUser
	if err = query.Fields("id,username,real_name,dept_id").Order("id").Limit(maxStepRecipients + 1).Lock(gdb.LockForShare).Scan(&users); err != nil {
		return nil, reason, err
	}
	if len(users) > maxStepRecipients {
		return nil, i18n.M("flow.step_assignees_too_many"), nil
	}
	missing := len(users) == 0 || (approval && len(users) < assigned)
	if missing && substitute == nil {
		return nil, reason, nil
	}
	if !missing && substitute != nil {
		// 阻塞后原来的处理人又能办理了（例如恢复了账号）：重试就行，不能再多派一个人，或签时他一个人就能通过。
		return nil, reason, invalid("flow.reassign_not_needed")
	}
	if !approval {
		for _, u := range users {
			people = append(people, recipient{u, u.Id})
		}
		return people, reason, nil
	}
	if people, err = delegateTx(ctx, tx, users, initiator); err != nil || substitute == nil {
		return people, reason, err
	}
	if slices.ContainsFunc(people, func(p recipient) bool { return p.user.Id == substitute.Id }) {
		return nil, reason, invalid("flow.user_already_in_step")
	}
	return append(people, recipient{*substitute, substitute.Id}), reason, nil
}

// deptLeaderTx 返回发起人的部门负责人：从发起时所在的部门往上找，取第一个设了负责人、且负责人不是发起人本人的部门，都没有时返回 0。
// 找到的负责人办不了时不再往上找，和指定用户一样转为异常，由管理员改派，不悄悄换成上级。
func deptLeaderTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance) (int64, error) {
	if i.DeptId <= 0 {
		return 0, nil
	}
	depts := func() *gdb.Model {
		return dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: bizctx.TenantID(ctx)}).Fields("id,tree_path,leader_user_id")
	}
	var own entity.AdminDept
	if e := optional(depts().Where("id", i.DeptId).Scan(&own)); e != nil {
		return 0, e
	}
	// tree_path 形如 0/12/34/，从上到下是全部上级，不含部门自己。
	path := append(strings.FieldsFunc(own.TreePath, func(r rune) bool { return r == '/' }), strconv.FormatInt(own.Id, 10))
	var chain []entity.AdminDept
	if e := depts().WhereIn("id", path).Scan(&chain); e != nil {
		return 0, e
	}
	leaders := make(map[string]int64, len(chain))
	for _, dept := range chain {
		leaders[strconv.FormatInt(dept.Id, 10)] = dept.LeaderUserId
	}
	for _, dept := range slices.Backward(path) {
		if leader := leaders[dept]; leader > 0 && leader != i.InitiatorId {
			return leader, nil
		}
	}
	return 0, nil
}

// delegateTx 套用审批委托：委托在生效期内、受托人能审批这个申请时，待办派给受托人，并记下原处理人。
// 受托人是发起人、已失效或没有办理权限时留给原处理人，不能因为一条办不了的委托让整个节点（可能是上百人的角色）没有处理人。
// 委托只管审批，抄送不经过这里。
func delegateTx(ctx context.Context, tx gdb.TX, users []entity.AdminUser, initiator int64) ([]recipient, error) {
	if len(users) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.Id)
	}
	var delegations []entity.FlowDelegation
	if e := dao.FlowDelegation.Ctx(ctx).TX(tx).Where(do.FlowDelegation{TenantId: bizctx.TenantID(ctx), Enabled: true}).WhereIn("user_id", ids).
		WhereLTE("starts_at", gtime.Now()).WhereGT("ends_at", gtime.Now()).Fields("user_id,delegate_id").Scan(&delegations); e != nil {
		return nil, e
	}
	delegates := map[int64]entity.AdminUser{}
	if len(delegations) > 0 {
		targets := make([]int64, 0, len(delegations))
		for _, d := range delegations {
			targets = append(targets, d.DelegateId)
		}
		var candidates []entity.AdminUser
		if e := approverQuery(ctx, tx, initiator).WhereIn("id", targets).Fields("id,username,real_name,dept_id").Order("id").Lock(gdb.LockForShare).Scan(&candidates); e != nil {
			return nil, e
		}
		byID := map[int64]entity.AdminUser{}
		for _, u := range candidates {
			byID[u.Id] = u
		}
		for _, d := range delegations {
			if u, ok := byID[d.DelegateId]; ok {
				delegates[d.UserId] = u
			}
		}
	}
	out := []recipient{}
	seen := map[int64]bool{}
	for _, u := range users {
		original := u.Id
		if delegate, ok := delegates[u.Id]; ok {
			u = delegate
		}
		if !seen[u.Id] {
			out = append(out, recipient{u, original})
			seen[u.Id] = true
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].user.Id < out[b].user.Id })
	return out, nil
}
