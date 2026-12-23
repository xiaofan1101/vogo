package flowcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	"vogo/utility/snowflake"
)

func asUser(ctx context.Context, user int64) context.Context {
	return bizctx.WithValues(ctx, bizctx.Values{UserID: user})
}

// actionOn 照着打开过的详情 d 组一次操作：修订号和待办都是打开详情时的，之后流程可能已经变了。
func actionOn(d fm.Detail, action string) fm.ActionInput {
	in := fm.ActionInput{ID: d.Instance.ID, Revision: d.Instance.Revision, Action: action, Comment: "测试", RequestKey: fmt.Sprintf("%s_%d", action, snowflake.GenID())}
	if len(d.PendingTasks) > 0 {
		in.TaskID = d.PendingTasks[0].ID
	}
	return in
}

// 审批人只对自己的待办负责：打开详情后别的会签人同意了、抄送人标了已阅、发起人催办了，都不影响他办理。
// 自己的待办已经取消（或签被别人先同意）时提示流程已变化；管理操作仍按打开详情时的修订号核对。
func TestFlowApproversActIndependentlyPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		if e := allowViewTx(ctx, tx, f.outsider); e != nil {
			return e
		}
		together := approvalBy("together", f.reviewer, f.second)
		together.Mode = "all"
		definition, e := publishSteps(ctx, f, nil, []fm.Step{ccTo(f.outsider), together})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		opened, e := New().Detail(asUser(ctx, f.reviewer), instance)
		if e != nil {
			return e
		}
		if e = addRoleTx(ctx, tx, f.role, f.outsider); e != nil {
			return e
		}
		for _, other := range []struct {
			user   int64
			action string
		}{{f.outsider, "read"}, {f.actor, "remind"}, {f.second, "approve"}} {
			if _, e = actAs(ctx, instance, other.user, other.action); e != nil {
				return fmt.Errorf("%s: %w", other.action, e)
			}
		}
		stale := actionOn(opened, "terminate")
		if got, e := refusedKey(tx, func() error { return New().Act(ctx, stale) }); e != nil || got != "flow.changed" {
			return fmt.Errorf("terminating from a stale detail: %q %v, want flow.changed", got, e)
		}
		if e = New().Act(asUser(ctx, f.reviewer), actionOn(opened, "approve")); e != nil {
			return fmt.Errorf("approving after others acted: %w", e)
		}
		d, e := New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if d.Instance.Status != "approved" {
			return fmt.Errorf("status = %s, want approved", d.Instance.Status)
		}

		either, e := publishSteps(ctx, f, nil, []fm.Step{approvalBy("either", f.reviewer, f.second)})
		if e != nil {
			return e
		}
		if instance, e = startWith(ctx, either, map[string]any{}); e != nil {
			return e
		}
		if opened, e = New().Detail(asUser(ctx, f.reviewer), instance); e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.second, "approve"); e != nil {
			return e
		}
		got, e := refusedKey(tx, func() error { return New().Act(asUser(ctx, f.reviewer), actionOn(opened, "reject")) })
		if e != nil || got != "flow.changed" {
			return fmt.Errorf("rejecting a task that was already settled: %q %v, want flow.changed", got, e)
		}
		return nil
	})
}

// 催办时处理人都办不了：告诉发起人去找管理员，不能提示成功却一个人也没收到。换人（改派、转交）后重新计催办间隔。
func TestFlowRemindReachesSomeoneWhoCanHandlePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := publishSteps(ctx, f, nil, []fm.Step{approvalBy("review", f.reviewer)})
		if e != nil {
			return e
		}
		if e = addRoleTx(ctx, tx, f.role, f.outsider); e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		remind := func() (string, error) {
			d, e := New().Detail(ctx, instance)
			if e != nil {
				return "", e
			}
			return refusedKey(tx, func() error { return New().Act(ctx, actionOn(d, "remind")) })
		}
		expect := func(step, want string) error {
			got, e := remind()
			if e != nil || got != want {
				return fmt.Errorf("%s: remind = %q %v, want %q", step, got, e, want)
			}
			return nil
		}
		if e = expect("first reminder", ""); e != nil {
			return e
		}
		if e = expect("within the interval", "flow.remind_unavailable"); e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.reviewer, userDisabled); e != nil {
			return e
		}
		if e = expect("assignee disabled", "flow.remind_assignee_unavailable"); e != nil {
			return e
		}

		d, e := New().Detail(asUser(ctx, f.second), instance)
		if e != nil {
			return e
		}
		if e = New().Act(asUser(ctx, f.second), reassignInput(d, d.UnavailableTasks[0].ID, f.outsider)); e != nil {
			return e
		}
		if e = expect("after reassigning", ""); e != nil {
			return e
		}

		if d, e = New().Detail(asUser(ctx, f.outsider), instance); e != nil {
			return e
		}
		transfer := actionOn(d, "transfer")
		transfer.TargetUserID = f.second
		if e = New().Act(asUser(ctx, f.outsider), transfer); e != nil {
			return e
		}
		return expect("after transferring", "")
	})
}

// 「已办」包括转交出去的审批和标为已阅的抄送：以前办完后在「我的待办」的四个标签里都找不到这张单子。
func TestFlowDoneViewKeepsTransferredAndReadPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := publishSteps(ctx, f, nil, []fm.Step{ccTo(f.second), approvalBy("review", f.reviewer)})
		if e != nil {
			return e
		}
		if e = addRoleTx(ctx, tx, f.role, f.outsider); e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		inDone := func(user int64) (bool, error) {
			items, total, _, e := New().Instances(asUser(ctx, user), fm.Query{View: "done"})
			if e != nil {
				return false, e
			}
			if len(items) != total || total > 1 {
				return false, fmt.Errorf("done view of %d: %d items, total %d", user, len(items), total)
			}
			return total == 1 && items[0].ID == instance, nil
		}
		check := func(step string, want map[int64]bool) error {
			for user, listed := range want {
				if got, e := inDone(user); e != nil || got != listed {
					return fmt.Errorf("%s: user %d in done = %v %v, want %v", step, user, got, e, listed)
				}
			}
			return nil
		}
		if e = check("nothing handled", map[int64]bool{f.reviewer: false, f.second: false, f.outsider: false}); e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.second, "read"); e != nil {
			return e
		}
		d, e := New().Detail(asUser(ctx, f.reviewer), instance)
		if e != nil {
			return e
		}
		transfer := actionOn(d, "transfer")
		transfer.TargetUserID = f.outsider
		if e = New().Act(asUser(ctx, f.reviewer), transfer); e != nil {
			return e
		}
		if e = check("read and transferred", map[int64]bool{f.reviewer: true, f.second: true, f.outsider: false}); e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.outsider, "approve"); e != nil {
			return e
		}
		return check("approved", map[int64]bool{f.reviewer: true, f.second: true, f.outsider: true, f.actor: false})
	})
}

// 转交、改派、委托没选接收人，或选的人已失效时，要说清楚是接收人的问题，不能提示「流程不存在或无权执行此操作」。
func TestFlowReceiverProblemsAreNamedPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := publishSteps(ctx, f, nil, []fm.Step{approvalBy("review", f.reviewer)})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.outsider, userDisabled); e != nil {
			return e
		}
		mine, e := New().Detail(asUser(ctx, f.reviewer), instance)
		if e != nil {
			return e
		}
		for target, want := range map[int64]string{0: "flow.target_required", f.outsider: "flow.targets_inactive"} {
			transfer := actionOn(mine, "transfer")
			transfer.TargetUserID = target
			delegation := fm.Delegation{DelegateID: target, StartsAt: "2026-12-22T00:00:00Z", EndsAt: "2026-12-23T00:00:00Z", Enabled: true}
			for name, act := range map[string]func() error{
				"transfer":   func() error { return New().Act(asUser(ctx, f.reviewer), transfer) },
				"reassign":   func() error { return New().Act(asUser(ctx, f.second), reassignInput(mine, transfer.TaskID, target)) },
				"delegation": func() error { return New().UpdateDelegation(asUser(ctx, f.reviewer), delegation) },
			} {
				expected := want
				if name == "delegation" && target == 0 {
					// 委托页的字段叫「受托人」，提示用同一个词。
					expected = "flow.delegate_required"
				}
				if got, e := refusedKey(tx, act); e != nil || got != expected {
					return fmt.Errorf("%s to %d: %q %v, want %s", name, target, got, e, expected)
				}
			}
		}
		return nil
	})
}

// 流程阻塞、抄送跳过是系统做的：操作人是「系统」，不能记成刚好点了同意的那位审批人。
func TestFlowSystemEventsAreNotAttributedToTheApproverPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		if e := allowViewTx(ctx, tx, f.outsider); e != nil {
			return e
		}
		definition, e := publishSteps(ctx, f, nil, []fm.Step{named("初审", approvalBy("first", f.reviewer)), ccTo(f.outsider), named("复审", approvalBy("last", f.second))})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		for _, user := range []int64{f.outsider, f.second} {
			if e = setUserStatusTx(ctx, tx, user, userDisabled); e != nil {
				return e
			}
		}
		if _, e = actAs(ctx, instance, f.reviewer, "approve"); e != nil {
			return e
		}
		d, e := New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		got := map[string]string{}
		for _, event := range d.Events {
			got[event.Action] = event.ActorName
		}
		for action, want := range map[string]string{"blocked": "系统", "cc_skipped": "系统", "approve": "流程回归", "start": "流程回归"} {
			if got[action] != want {
				return fmt.Errorf("actor of %s = %q, want %q (all: %v)", action, got[action], want, got)
			}
		}
		anonymous, e := dao.FlowEvent.Ctx(ctx).TX(tx).Where(do.FlowEvent{TenantId: "default", InstanceId: instance, ActorId: 0}).Count()
		if e != nil || anonymous != 2 {
			return fmt.Errorf("events without an actor = %d %v, want 2", anonymous, e)
		}
		return nil
	})
}
