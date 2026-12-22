package flowcenter

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
	"vogo/utility/snowflake"
)

const (
	userEnabled  = 1
	userDisabled = 2
)

// refusedKey 在保存点里执行 fn 并退掉它写的内容（实际请求有自己的事务，整体回滚），返回业务报错的编码；成功返回空串。
func refusedKey(tx gdb.TX, fn func() error) (string, error) {
	if e := tx.SavePoint("refused"); e != nil {
		return "", e
	}
	failure := fn()
	if failure == nil {
		return "", nil
	}
	if e := tx.RollbackTo("refused"); e != nil {
		return "", e
	}
	message, ok := inputerror.Message(failure)
	if !ok {
		return "", failure
	}
	return message.Key, nil
}

func setUserStatusTx(ctx context.Context, tx gdb.TX, user int64, status int) error {
	return one(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: user}).Data(do.AdminUser{Status: status}).Update())
}

// dropRoleTx 收回用户的夹具角色（超级管理员），他就没有「办理流程任务」权限了。
func dropRoleTx(ctx context.Context, tx gdb.TX, f fixture, user int64) error {
	return one(dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: "default", UserId: user, RoleId: f.role}).Delete())
}

func addRoleTx(ctx context.Context, tx gdb.TX, role int64, users ...int64) error {
	for _, user := range users {
		if _, e := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: "default", UserId: user, RoleId: role}).Insert(); e != nil {
			return e
		}
	}
	return nil
}

// newRoleTx 建一个没有任何菜单权限的角色，放进给定成员。
func newRoleTx(ctx context.Context, tx gdb.TX, users ...int64) (int64, error) {
	role := snowflake.GenID()
	if _, e := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: role, TenantId: "default", Name: "流程审批角色", Code: fmt.Sprintf("flow_role_%d", role), DataScope: 1, Status: 1}).Insert(); e != nil {
		return 0, e
	}
	return role, addRoleTx(ctx, tx, role, users...)
}

func approvalByRole(key string, role int64) fm.Step {
	step := approvalBy(key)
	step.AssigneeType, step.UserIDs, step.RoleIDs = "roles", nil, []string{fmt.Sprint(role)}
	return step
}

// named 换上中文节点名：节点标识只能用字母、数字，报错和体检里显示的是节点名。
func named(name string, step fm.Step) fm.Step {
	step.Name = name
	return step
}

func ccTo(users ...int64) fm.Step {
	step := named("抄送", approvalBy("copy", users...))
	step.Kind = "cc"
	return step
}

// assigneesTx 返回实例全部任务的处理人，按编号排序。
func assigneesTx(ctx context.Context, tx gdb.TX, instance int64, kind string) ([]int64, error) {
	var tasks []entity.FlowTask
	if e := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: "default", InstanceId: instance, Kind: kind}).Fields("assignee_id").Order("assignee_id").Scan(&tasks); e != nil {
		return nil, e
	}
	ids := []int64{}
	for _, task := range tasks {
		ids = append(ids, task.AssigneeId)
	}
	return ids, nil
}

// 抄送不能拦住审批：抄送名单里有人停用时照常抄送给其他人；全部停用时跳过这个节点、在操作记录里写明，流程照样通过。
// 以前有一个人停用整单就转为阻塞，重试也没用，已经批完的申请只能被终止。
func TestFlowInactiveCCRecipientsNeverBlockTheRequestPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := publishSteps(ctx, f, nil, []fm.Step{named("审批", approvalBy("approve", f.reviewer)), ccTo(f.second, f.outsider)})
		if e != nil {
			return e
		}
		finish := func() (int64, fm.Detail, error) {
			instance, e := startWith(ctx, definition, map[string]any{})
			if e != nil {
				return 0, fm.Detail{}, e
			}
			if _, e = actAs(ctx, instance, f.reviewer, "approve"); e != nil {
				return 0, fm.Detail{}, e
			}
			d, e := New().Detail(ctx, instance)
			return instance, d, e
		}

		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}
		instance, d, e := finish()
		if e != nil {
			return e
		}
		copied, e := assigneesTx(ctx, tx, instance, "cc")
		if e != nil {
			return e
		}
		if d.Instance.Status != "approved" || !slices.Equal(copied, []int64{f.outsider}) {
			return fmt.Errorf("with one of two CC recipients disabled: status=%s copied=%v, want approved and only %d", d.Instance.Status, copied, f.outsider)
		}

		if e = setUserStatusTx(ctx, tx, f.outsider, userDisabled); e != nil {
			return e
		}
		_, d, e = finish()
		if e != nil {
			return e
		}
		if d.Instance.Status != "approved" || d.Events[0].Action != "cc_skipped" || d.Events[0].Comment != "抄送没有有效处理人" {
			return fmt.Errorf("with every CC recipient disabled: status=%s latest event=%+v, want approved and a cc_skipped record", d.Instance.Status, d.Events[0])
		}
		return nil
	})
}

// 审批待办只派给有「办理流程任务」权限的人：指定的用户没有权限时不能发布；发布后权限被收回的，流程转为阻塞；角色里没有权限的
// 成员跳过；受托人没有权限时留给原处理人。以前待办照样派过去，那个人点同意只会被拒，流程停在他那里，体检也看不出来。
func TestFlowAssignsApprovalsOnlyToUsersWhoCanHandleThemPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		// outsider 没有任何角色。
		key, e := refusedKey(tx, func() error {
			_, e := publishSteps(ctx, f, nil, []fm.Step{named("审批", approvalBy("approve", f.reviewer, f.outsider))})
			return e
		})
		if e != nil {
			return e
		}
		if key != "flow.approver_cannot_handle" {
			return fmt.Errorf("publishing with an approver without the permission = %q, want flow.approver_cannot_handle", key)
		}

		role, e := newRoleTx(ctx, tx, f.reviewer, f.outsider)
		if e != nil {
			return e
		}
		byRole, e := publishSteps(ctx, f, nil, []fm.Step{named("角色审批", approvalByRole("by_role", role))})
		if e != nil {
			return e
		}
		byUser, e := publishSteps(ctx, f, nil, []fm.Step{named("审批", approvalBy("approve", f.reviewer))})
		if e != nil {
			return e
		}
		expect := func(definition int64, status string, want ...int64) error {
			instance, e := startWith(ctx, definition, map[string]any{})
			if e != nil {
				return e
			}
			d, e := New().Detail(ctx, instance)
			if e != nil {
				return e
			}
			got, e := assigneesTx(ctx, tx, instance, "approval")
			if e != nil {
				return e
			}
			if d.Instance.Status != status || !slices.Equal(got, want) {
				return fmt.Errorf("status=%s assignees=%v, want %s %v", d.Instance.Status, got, status, want)
			}
			return nil
		}
		if e = expect(byRole, "running", f.reviewer); e != nil {
			return fmt.Errorf("role member without the permission: %w", e)
		}

		if e = delegateFor(ctx, f.reviewer, f.second); e != nil {
			return e
		}
		if e = expect(byUser, "running", f.second); e != nil {
			return fmt.Errorf("delegate with the permission: %w", e)
		}
		if e = dropRoleTx(ctx, tx, f, f.second); e != nil {
			return e
		}
		if e = expect(byUser, "running", f.reviewer); e != nil {
			return fmt.Errorf("delegate who lost the permission: %w", e)
		}
		if e = dropRoleTx(ctx, tx, f, f.reviewer); e != nil {
			return e
		}
		if e = expect(byUser, "blocked"); e != nil {
			return fmt.Errorf("approver who lost the permission: %w", e)
		}
		return nil
	})
}

// 一个节点最多派给 100 人，只数能办理的成员：角色有 101 人时，停用几个降到 100 以内就照常派；真超过时流程转为阻塞并写明原因，
// 上一节点的审批照样生效。以前停用的成员也算人数，而且直接报错，上一节点的人永远点不了同意。
func TestFlowRoleLimitCountsOnlyMembersWhoCanHandlePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		members := []int64{}
		for range maxStepRecipients + 1 {
			id := snowflake.GenID()
			members = append(members, id)
			if _, e := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: "default", Username: fmt.Sprintf("flow_member_%d", id), Password: "unusable-test-hash", Status: userEnabled}).Insert(); e != nil {
				return e
			}
		}
		if e := addRoleTx(ctx, tx, f.role, members...); e != nil {
			return e
		}
		role, e := newRoleTx(ctx, tx, members[1:]...)
		if e != nil {
			return e
		}
		definition, e := publishSteps(ctx, f, nil, []fm.Step{named("初审", approvalBy("first", f.reviewer)), named("复审", approvalByRole("second", role))})
		if e != nil {
			return e
		}
		// 超过 100 人的角色发布时就会拦下；发布之后角色里又加了人。
		if e = addRoleTx(ctx, tx, role, members[0]); e != nil {
			return e
		}
		approveFirst := func() (int64, fm.Detail, error) {
			instance, e := startWith(ctx, definition, map[string]any{})
			if e != nil {
				return 0, fm.Detail{}, e
			}
			if _, e = actAs(ctx, instance, f.reviewer, "approve"); e != nil {
				return 0, fm.Detail{}, e
			}
			d, e := New().Detail(ctx, instance)
			return instance, d, e
		}

		instance, d, e := approveFirst()
		if e != nil {
			return e
		}
		if d.Instance.Status != "blocked" || d.BlockedReason != "节点有效处理人超过100人，请缩小角色范围" {
			return fmt.Errorf("101 members: status=%s reason=%q, want blocked because of the limit", d.Instance.Status, d.BlockedReason)
		}

		if e = setUserStatusTx(ctx, tx, members[0], userDisabled); e != nil {
			return e
		}
		if e = New().Act(ctx, fm.ActionInput{ID: instance, Revision: d.Instance.Revision, Action: "retry", RequestKey: fmt.Sprintf("retry_%d", instance)}); e != nil {
			return e
		}
		if d, e = New().Detail(ctx, instance); e != nil {
			return e
		}
		got, e := assigneesTx(ctx, tx, instance, "approval")
		if e != nil {
			return e
		}
		// 初审人一条，加上 100 个仍有效的成员。
		if d.Instance.Status != "running" || d.BlockedReason != "" || len(got) != maxStepRecipients+1 || slices.Contains(got, members[0]) {
			return fmt.Errorf("100 active of 101 members: status=%s reason=%q tasks=%d", d.Instance.Status, d.BlockedReason, len(got))
		}
		return nil
	})
}

// 委托只管审批：发起人设了委托，抄送给他的结果仍发给他本人。以前抄送也被转给受托人，发起人看不到。
func TestFlowDelegationDoesNotRedirectCCPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		if e := delegateFor(ctx, f.actor, f.second); e != nil {
			return e
		}
		copyToInitiator := ccTo()
		copyToInitiator.AssigneeType, copyToInitiator.UserIDs = "initiator", nil
		definition, e := publishSteps(ctx, f, nil, []fm.Step{copyToInitiator, named("审批", approvalBy("approve", f.reviewer))})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		copied, e := assigneesTx(ctx, tx, instance, "cc")
		if e != nil {
			return e
		}
		if !slices.Equal(copied, []int64{f.actor}) {
			return fmt.Errorf("CC recipients = %v, want the initiator %d", copied, f.actor)
		}
		return nil
	})
}

// 操作记录按先后倒序：同意之后节点阻塞，「阻塞」排在「同意」上面；重试后又阻塞也一样。以前先写阻塞再写操作，
// 看着像重试是最后一步、流程已经恢复。
func TestFlowHistoryShowsTheActionBeforeWhatItCausedPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := publishSteps(ctx, f, nil, []fm.Step{named("初审", approvalBy("first", f.reviewer)), named("复审", approvalBy("second", f.second))})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.reviewer, "approve"); e != nil {
			return e
		}
		d, e := New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if e = New().Act(ctx, fm.ActionInput{ID: instance, Revision: d.Instance.Revision, Action: "retry", RequestKey: fmt.Sprintf("retry_%d", instance)}); e != nil {
			return e
		}
		if d, e = New().Detail(ctx, instance); e != nil {
			return e
		}
		got := []string{}
		for _, event := range d.Events {
			got = append(got, event.Action)
		}
		if want := []string{"blocked", "retry", "blocked", "approve", "start"}; !slices.Equal(got, want) {
			return fmt.Errorf("history (newest first) = %v, want %v", got, want)
		}
		return nil
	})
}

// flowStateTx 读实例状态、还没办的审批处理人和办不了的待办，供改派的测试核对。
func flowStateTx(ctx context.Context, tx gdb.TX, instance int64) (fm.Detail, []int64, error) {
	d, e := New().Detail(ctx, instance)
	if e != nil {
		return d, nil, e
	}
	var tasks []entity.FlowTask
	e = dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: "default", InstanceId: instance, Kind: "approval", Status: "pending"}).Fields("assignee_id").Order("assignee_id").Scan(&tasks)
	ids := []int64{}
	for _, task := range tasks {
		ids = append(ids, task.AssigneeId)
	}
	return d, ids, e
}

func reassignInput(d fm.Detail, task, target int64) fm.ActionInput {
	return fm.ActionInput{ID: d.Instance.ID, TaskID: task, TargetUserID: target, Revision: d.Instance.Revision, Action: "reassign",
		Comment: "原审批人离职", RequestKey: fmt.Sprintf("reassign_%d", snowflake.GenID())}
}

// 会签中途有人停用：管理员把他的待办改派给别人，流程接着走完。处理人还办得了时不能改派，也不能改派给自己、发起人、已在节点里的人
// 和没有办理权限的人；没有实例管理权限的人、发起人自己不能改派。以前流程一直停在「进行中」，只能恢复账号或终止。
func TestFlowAdminReassignsATaskWhoseAssigneeLeftPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := makeDefinition(ctx, f, "all")
		if e != nil {
			return e
		}
		instance, e := startFixture(ctx, definition)
		if e != nil {
			return e
		}
		admin, substitute := snowflake.GenID(), snowflake.GenID()
		for _, id := range []int64{admin, substitute} {
			if _, e = dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: "default", Username: fmt.Sprintf("flow_extra_%d", id), Password: "unusable-test-hash", RealName: "接手人", Status: userEnabled}).Insert(); e != nil {
				return e
			}
		}
		if e = addRoleTx(ctx, tx, f.role, admin, substitute); e != nil {
			return e
		}
		manager := bizctx.WithValues(ctx, bizctx.Values{UserID: admin})
		d, _, e := flowStateTx(manager, tx, instance)
		if e != nil {
			return e
		}
		if len(d.UnavailableTasks) != 0 {
			return fmt.Errorf("unavailable tasks while everyone is active = %+v", d.UnavailableTasks)
		}
		leaving := int64(0)
		for _, task := range d.Tasks {
			if task.AssigneeID == f.second {
				leaving = task.ID
			}
		}
		refuse := func(ctx context.Context, in fm.ActionInput, want string) error {
			key, e := refusedKey(tx, func() error { return New().Act(ctx, in) })
			if e != nil {
				return e
			}
			if key != want {
				return fmt.Errorf("reassign to %d = %q, want %s", in.TargetUserID, key, want)
			}
			return nil
		}
		if e = refuse(manager, reassignInput(d, leaving, substitute), "flow.reassign_not_needed"); e != nil {
			return e
		}

		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.reviewer, "approve"); e != nil {
			return e
		}
		if d, _, e = flowStateTx(manager, tx, instance); e != nil {
			return e
		}
		if d.Instance.Status != "running" || len(d.UnavailableTasks) != 1 || d.UnavailableTasks[0].ID != leaving {
			return fmt.Errorf("status=%s unavailable=%+v, want running and only the disabled user's task", d.Instance.Status, d.UnavailableTasks)
		}
		for _, c := range []struct {
			ctx    context.Context
			target int64
			want   string
		}{
			{manager, admin, "flow.reassign_self"},
			{ctx, substitute, "flow.reassign_own_request"},
			{manager, f.actor, "flow.transfer_initiator"},
			{manager, f.reviewer, "flow.user_already_in_step"},
			{manager, f.outsider, "flow.target_cannot_handle"},
			{bizctx.WithValues(ctx, bizctx.Values{UserID: f.outsider}), substitute, "flow.not_found_or_forbidden"},
		} {
			if e = refuse(c.ctx, reassignInput(d, leaving, c.target), c.want); e != nil {
				return e
			}
		}

		if e = New().Act(manager, reassignInput(d, leaving, substitute)); e != nil {
			return e
		}
		d, pending, e := flowStateTx(manager, tx, instance)
		if e != nil {
			return e
		}
		if d.Instance.Status != "running" || !slices.Equal(pending, []int64{substitute}) || len(d.UnavailableTasks) != 0 {
			return fmt.Errorf("after reassigning: status=%s pending=%v unavailable=%+v, want running and only %d", d.Instance.Status, pending, d.UnavailableTasks, substitute)
		}
		if event := d.Events[0]; event.Action != "reassign" || event.Comment != "原审批人离职\n流程回归 → 接手人" {
			return fmt.Errorf("latest event = %+v, want the reassignment with both names", event)
		}
		if _, e = actAs(ctx, instance, substitute, "approve"); e != nil {
			return e
		}
		if d, _, e = flowStateTx(manager, tx, instance); e != nil {
			return e
		}
		if d.Instance.Status != "approved" {
			return fmt.Errorf("status after the substitute approved = %s, want approved", d.Instance.Status)
		}
		return nil
	})
}

// 流程走到审批节点时指定的人已经停用，整单阻塞：管理员改派后由接手人顶替办不了的人，其余处理人照常会签，流程恢复进行。
// 原来的人又都能办理时要用重试，不能改派；表单没有命中任何审批节点的阻塞没有人可换，也不能改派。
func TestFlowAdminReassignsABlockedStepPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		both := named("会签", approvalBy("both", f.reviewer, f.second))
		both.Mode = "all"
		both.Condition = &fm.Condition{Field: "amount", Operator: "gt", Value: "100"}
		definition, e := publishSteps(ctx, f, []fm.Field{{Key: "amount", Label: "金额", Type: "integer"}}, []fm.Step{both})
		if e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}
		if e = addRoleTx(ctx, tx, f.role, f.outsider); e != nil {
			return e
		}
		blocked, e := startWith(ctx, definition, map[string]any{"amount": 500})
		if e != nil {
			return e
		}
		// 由发起人以外的管理员改派，夹具里 reviewer 也有超级管理员角色。
		manager := bizctx.WithValues(ctx, bizctx.Values{UserID: f.reviewer})
		d, pending, e := flowStateTx(manager, tx, blocked)
		if e != nil {
			return e
		}
		if d.Instance.Status != "blocked" || len(pending) != 0 {
			return fmt.Errorf("status=%s pending=%v, want blocked without tasks", d.Instance.Status, pending)
		}
		// 停用的人恢复后这个节点又派得出去了，只能重试，不能借改派多加一个审批人。
		if e = setUserStatusTx(ctx, tx, f.second, userEnabled); e != nil {
			return e
		}
		key, e := refusedKey(tx, func() error { return New().Act(manager, reassignInput(d, 0, f.outsider)) })
		if e != nil {
			return e
		}
		if key != "flow.reassign_not_needed" {
			return fmt.Errorf("reassigning a step whose approvers are all back = %q, want flow.reassign_not_needed", key)
		}
		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}

		if e = New().Act(manager, reassignInput(d, 0, f.outsider)); e != nil {
			return e
		}
		d, pending, e = flowStateTx(manager, tx, blocked)
		if e != nil {
			return e
		}
		want := []int64{f.reviewer, f.outsider}
		slices.Sort(want)
		if d.Instance.Status != "running" || !slices.Equal(pending, want) {
			return fmt.Errorf("after reassigning: status=%s pending=%v, want running %v", d.Instance.Status, pending, want)
		}

		unmatched, e := startWith(ctx, definition, map[string]any{"amount": 1})
		if e != nil {
			return e
		}
		if d, _, e = flowStateTx(manager, tx, unmatched); e != nil {
			return e
		}
		key, e = refusedKey(tx, func() error { return New().Act(manager, reassignInput(d, 0, f.outsider)) })
		if e != nil {
			return e
		}
		if key != "flow.reassign_no_step" {
			return fmt.Errorf("reassigning a request that matched no step = %q, want flow.reassign_no_step", key)
		}
		return nil
	})
}

// 抄送给没有办理权限的人，他能打开详情就能标为已阅；别人的抄送、审批待办仍然动不了。以前「标为已阅」也要办理权限。
func TestFlowCCRecipientMarksItReadWithoutHandlePermissionPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		dept := snowflake.GenID()
		role, e := grantHealthRoleTx(ctx, tx, f.outsider, dept)
		if e != nil {
			return e
		}
		view, e := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: "default", Type: 3, AuthCode: "flow:task:list"}).Fields("id").Value()
		if e != nil {
			return e
		}
		if _, e = dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: "default", RoleId: role, MenuId: view.Int64()}).Insert(); e != nil {
			return e
		}
		definition, e := publishSteps(ctx, f, nil, []fm.Step{ccTo(f.outsider), approvalBy("approve", f.reviewer)})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.outsider, "read"); e != nil {
			return fmt.Errorf("mark the CC as read: %w", e)
		}
		reader := bizctx.WithValues(ctx, bizctx.Values{UserID: f.outsider})
		d, e := New().Detail(reader, instance)
		if e != nil {
			return e
		}
		if len(d.PendingTasks) != 0 || d.Instance.Status != "running" {
			return fmt.Errorf("after reading: pending=%+v status=%s", d.PendingTasks, d.Instance.Status)
		}
		key, e := refusedKey(tx, func() error { _, e := actAs(ctx, instance, f.outsider, "approve"); return e })
		if e != nil {
			return e
		}
		if key != "flow.not_found_or_forbidden" {
			return fmt.Errorf("approving without the permission = %q, want flow.not_found_or_forbidden", key)
		}
		return nil
	})
}
