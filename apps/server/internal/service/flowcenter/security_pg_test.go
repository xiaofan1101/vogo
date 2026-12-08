package flowcenter

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	"vogo/utility/snowflake"
)

// publishSteps 保存并发布一个只含给定字段和节点的流程，发起授权给夹具角色。
func publishSteps(ctx context.Context, f fixture, fields []fm.Field, steps []fm.Step) (int64, error) {
	id, e := FlowCenter().SaveDefinition(ctx, fm.DefinitionInput{Code: fmt.Sprintf("test.%d", snowflake.GenID()), Name: "安全回归", Enabled: true,
		Config: fm.Config{Fields: fields, Steps: steps}, RoleIDs: []string{fmt.Sprint(f.role)}})
	if e != nil {
		return 0, e
	}
	return id, FlowCenter().Publish(ctx, id, 1)
}

func approvalBy(key string, users ...int64) fm.Step {
	ids := make([]string, 0, len(users))
	for _, user := range users {
		ids = append(ids, fmt.Sprint(user))
	}
	return fm.Step{Key: key, Name: key, Kind: "approval", Mode: "any", AssigneeType: "users", UserIDs: ids, DueHours: 24}
}

func startWith(ctx context.Context, definition int64, form map[string]any) (int64, error) {
	return FlowCenter().StartInstance(ctx, fm.StartInput{DefinitionID: definition, Title: "安全回归", RequestKey: fmt.Sprintf("request_%d", snowflake.GenID()), Priority: "normal", FormData: form})
}

func delegateFor(ctx context.Context, user, delegate int64) error {
	return FlowCenter().SaveDelegation(bizctx.WithValues(ctx, bizctx.Values{UserID: user}), fm.Delegation{DelegateID: delegate,
		StartsAt: time.Now().Add(-time.Hour).Format(time.RFC3339), EndsAt: time.Now().Add(time.Hour).Format(time.RFC3339), Enabled: true})
}

// 条件字段不填时所有比较都不命中、审批节点全被跳过：不能没人审批就判为通过，转为阻塞交给管理员。
func TestFlowWithoutAnyMatchedApprovalIsBlockedNotApprovedPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		big, small := approvalBy("manager", f.reviewer), approvalBy("leader", f.second)
		big.Condition = &fm.Condition{Field: "amount", Operator: "gte", Value: "10000"}
		small.Condition = &fm.Condition{Field: "amount", Operator: "lt", Value: "10000"}
		id, e := publishSteps(ctx, f, []fm.Field{{Key: "amount", Label: "金额", Type: "integer"}}, []fm.Step{big, small})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, id, map[string]any{})
		if e != nil {
			return e
		}
		d, e := FlowCenter().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if d.Instance.Status != "blocked" {
			return fmt.Errorf("a request that matched no approval step ended as %q, want blocked", d.Instance.Status)
		}
		return nil
	})
}

// 委托和转交都不能把审批任务交给发起人本人，否则发起人能批自己的申请。
func TestFlowTasksAreNeverRoutedBackToTheInitiatorPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		id, e := publishSteps(ctx, f, []fm.Field{{Key: "amount", Label: "金额", Type: "integer"}}, []fm.Step{approvalBy("review", f.reviewer)})
		if e != nil {
			return e
		}
		if e = delegateFor(ctx, f.reviewer, f.actor); e != nil {
			return e
		}
		instance, e := startWith(ctx, id, map[string]any{"amount": 1})
		if e != nil {
			return e
		}
		d, e := FlowCenter().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if len(d.Tasks) != 1 || d.Tasks[0].AssigneeID != f.reviewer {
			return fmt.Errorf("the reviewer's delegation routed the task to %v, want the reviewer to keep it", d.Tasks)
		}
		in := fm.ActionInput{ID: instance, TaskID: d.Tasks[0].ID, Revision: d.Instance.Revision, Action: "transfer", TargetUserID: f.actor, RequestKey: fmt.Sprintf("transfer_%d", snowflake.GenID())}
		if e = FlowCenter().Act(bizctx.WithValues(ctx, bizctx.Values{UserID: f.reviewer}), in); e == nil {
			return errors.New("the reviewer transferred the task to the initiator")
		}
		return nil
	})
}

// 引擎写入的系统事件不能和用户提交的请求键撞车：发起人先用 blocked_<轮次>_<节点> 催办，节点阻塞时照常转为阻塞。
func TestFlowSystemEventKeysCannotBeClaimedByRequestsPostgres(t *testing.T) {
	if requestPattern.MatchString(fm.SystemEventKey("restore", "123456789")) || requestPattern.MatchString(fm.SystemEventKey("blocked", "1", "1")) {
		t.Fatal("system event keys must be impossible to submit as request keys")
	}
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		id, e := publishSteps(ctx, f, []fm.Field{{Key: "amount", Label: "金额", Type: "integer"}}, []fm.Step{approvalBy("first", f.reviewer), approvalBy("second", f.second)})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, id, map[string]any{"amount": 1})
		if e != nil {
			return e
		}
		d, e := FlowCenter().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if e = FlowCenter().Act(ctx, fm.ActionInput{ID: instance, Revision: d.Instance.Revision, Action: "remind", RequestKey: "blocked_1_1"}); e != nil {
			return fmt.Errorf("remind: %w", e)
		}
		if _, e = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: f.second}).Data(do.AdminUser{Status: 2}).Update(); e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.reviewer, "approve"); e != nil {
			return fmt.Errorf("approving into a step without recipients failed: %w", e)
		}
		if d, e = FlowCenter().Detail(ctx, instance); e != nil || d.Instance.Status != "blocked" {
			return fmt.Errorf("status = %q, err = %v, want blocked", d.Instance.Status, e)
		}
		return nil
	})
}

// 受托人失效时任务回到原处理人，不能让整个节点（可能是上百人的角色）因为一条失效委托而阻塞。
func TestFlowInactiveDelegateFallsBackToTheOriginalAssigneePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		id, e := publishSteps(ctx, f, []fm.Field{{Key: "amount", Label: "金额", Type: "integer"}}, []fm.Step{approvalBy("review", f.reviewer)})
		if e != nil {
			return e
		}
		if e = delegateFor(ctx, f.reviewer, f.second); e != nil {
			return e
		}
		if _, e = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: f.second}).Data(do.AdminUser{Status: 2}).Update(); e != nil {
			return e
		}
		instance, e := startWith(ctx, id, map[string]any{"amount": 1})
		if e != nil {
			return e
		}
		d, e := FlowCenter().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if d.Instance.Status != "running" || len(d.Tasks) != 1 || d.Tasks[0].AssigneeID != f.reviewer {
			return fmt.Errorf("status = %q tasks = %v, want the reviewer to get the task", d.Instance.Status, d.Tasks)
		}
		return nil
	})
}

// 转交会在意见后追加接收人姓名，拼接后的完整意见也要在 2000 字以内，超长时返回参数错误而不是数据库错误。
func TestFlowTransferCommentLengthIncludesTheTargetPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		id, e := publishSteps(ctx, f, []fm.Field{{Key: "amount", Label: "金额", Type: "integer"}}, []fm.Step{approvalBy("review", f.reviewer)})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, id, map[string]any{"amount": 1})
		if e != nil {
			return e
		}
		d, e := FlowCenter().Detail(ctx, instance)
		if e != nil {
			return e
		}
		in := fm.ActionInput{ID: instance, TaskID: d.Tasks[0].ID, Revision: d.Instance.Revision, Action: "transfer", TargetUserID: f.second,
			Comment: strings.Repeat("意", 1998), RequestKey: fmt.Sprintf("transfer_%d", snowflake.GenID())}
		e = FlowCenter().Act(bizctx.WithValues(ctx, bizctx.Values{UserID: f.reviewer}), in)
		if e == nil || gerror.Code(e).Code() != consts.CodeParamInvalid {
			return fmt.Errorf("an over-long transfer comment must be a parameter error, got %v", e)
		}
		return nil
	})
}
