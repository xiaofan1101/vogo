package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 失败事件在测试里已有的重试次数和失败原因：重试后应归零、清空，重试被拒绝时应原样保留。
const (
	failedAlertRetryCount = 2
	failedAlertReason     = alertReasonDeliveryFailed
)

// alertRuleTarget 是一个任务和它的站内信告警规则，规则的接收人只有 receiver 一个用户。
type alertRuleTarget struct {
	jobID, ruleID, receiver int64
}

// insertJobWithInboxRuleTx 在 deptID 部门建一个任务，再用后台接口给它建一条启用的站内信告警规则。
func insertJobWithInboxRuleTx(ctx context.Context, tx gdb.TX, environmentID, deptID, receiver int64) (alertRuleTarget, error) {
	jobID, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environmentID, DeptID: deptID, HandlerType: "http"})
	if err != nil {
		return alertRuleTarget{}, err
	}
	ruleID, err := Default().AlertRuleCreate(ctx, jobmodel.AlertRuleCreateInput{Name: "alert event admin", JobId: jobID,
		EventTypes: []string{"failed"}, Channel: alertChannelInbox, Receivers: []string{fmt.Sprint(receiver)},
		CooldownSeconds: minAlertCooldownSeconds, Enabled: true})
	return alertRuleTarget{jobID: jobID, ruleID: ruleID, receiver: receiver}, err
}

// snapshotExecutionCode 是 insertSnapshotExecutionTx 写进执行的任务编码，与任务定义当前的编码不同。
func snapshotExecutionCode(executionID int64) string {
	return fmt.Sprintf("alert-event-%d", executionID)
}

// insertSnapshotExecutionTx 写入任务的一次失败执行，定义快照里的部门是 deptID：执行和它的告警事件按快照部门判断数据范围。
func insertSnapshotExecutionTx(ctx context.Context, tx gdb.TX, jobID, environmentID, deptID int64) (int64, error) {
	id := snowflake.GenID()
	code := snapshotExecutionCode(id)
	_, err := tx.ExecContext(ctx, `INSERT INTO job_execution
		(id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,definition_snapshot)
		VALUES($1,'default',$2,$3,$4,$5,'manual',$6,'failed',jsonb_build_object('deptId',$7::text))`,
		id, jobID, environmentID, code, code, code, fmt.Sprint(deptID))
	return id, err
}

// insertRuleAlertEventTx 给规则的接收人写入一条执行的告警事件：接收人按真实格式加密，payload 带接收人指纹（重试时与规则比对）；
// 失败的事件带 failedAlertRetryCount 次重试和 failedAlertReason。
func insertRuleAlertEventTx(ctx context.Context, tx gdb.TX, target alertRuleTarget, executionID int64, status string) (int64, error) {
	id, receiver := snowflake.GenID(), fmt.Sprint(target.receiver)
	encrypted, err := envelope.EncryptText(ctx, consts.DefaultTenantId, id, PurposeAlertEventReceiver, receiver)
	if err != nil {
		return 0, err
	}
	fingerprint, err := AlertReceiverFingerprint(ctx, consts.DefaultTenantId, target.ruleID, alertChannelInbox, receiver)
	if err != nil {
		return 0, err
	}
	retryCount, reason := 0, ""
	if status == alertStatusFailed {
		retryCount, reason = failedAlertRetryCount, failedAlertReason
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO job_alert_event
		(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,payload,retry_count,error_message)
		VALUES($1,'default',$2,$3,$4,'failed',$5,$6,$7,$8,jsonb_build_object('receiverFingerprint',$9::text),$10,$11)`,
		id, target.ruleID, target.jobID, executionID, alertChannelInbox, encrypted, fmt.Sprintf("alert-event-admin:%d", id),
		status, fingerprint, retryCount, reason)
	return id, err
}

// expectAlertEventStateTx 检查事件当前的状态、重试次数和原因编码。
func expectAlertEventStateTx(ctx context.Context, tx gdb.TX, id int64, status string, retryCount int, reason string) error {
	var event entity.JobAlertEvent
	if err := dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, Id: id}).
		Fields("id,status,retry_count,error_message").Scan(&event); err != nil {
		return err
	}
	if event.Status != status || event.RetryCount != retryCount || event.ErrorMessage != reason {
		return fmt.Errorf("event %d: status=%s retry_count=%d error_message=%q, want status=%s retry_count=%d error_message=%q",
			id, event.Status, event.RetryCount, event.ErrorMessage, status, retryCount, reason)
	}
	return nil
}

// expectPermissionDenied 检查操作是按无权（不在数据范围内）被拒绝的，而不是成功了或因为别的原因失败。
func expectPermissionDenied(err error) error {
	if err == nil {
		return errors.New("the action succeeded, want a permission error")
	}
	if code := gerror.Code(err).Code(); code != consts.CodeNoPermission {
		return fmt.Errorf("error code %d (%v), want %d", code, err, consts.CodeNoPermission)
	}
	return nil
}

// alertEventScopeFixture 是数据范围用例的数据。操作人只有部门数据范围、属于本部门；执行按触发时定义快照里的部门判断范围，
// 规则按所属任务当前的部门判断范围。
type alertEventScopeFixture struct {
	rule alertRuleTarget
	// 本部门的任务和规则、本部门的执行：范围内。
	failedInScope, queuedInScope int64
	// 同一条规则，但执行发生在任务调到本部门之前、快照部门是其他部门：事件不在范围内。
	failedOutOfScope, queuedOutOfScope int64
	// 执行快照在本部门，但任务和规则后来调到了其他部门：事件在范围内，规则不在。
	failedRuleOutOfScope int64
}

func prepareAlertEventScopeTx(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (alertEventScopeFixture, error) {
	var fixture alertEventScopeFixture
	own, other, err := insertDeptsTx(ctx, tx, f.Actor)
	if err != nil {
		return fixture, err
	}
	environment, err := insertTaskEnvironmentTx(ctx, tx)
	if err != nil {
		return fixture, err
	}
	if fixture.rule, err = insertJobWithInboxRuleTx(ctx, tx, environment, own, f.User); err != nil {
		return fixture, err
	}
	movedRule, err := insertJobWithInboxRuleTx(ctx, tx, environment, other, f.User)
	if err != nil {
		return fixture, err
	}
	for _, event := range []struct {
		target       alertRuleTarget
		snapshotDept int64
		status       string
		id           *int64
	}{
		{fixture.rule, own, alertStatusFailed, &fixture.failedInScope},
		{fixture.rule, own, alertStatusQueued, &fixture.queuedInScope},
		{fixture.rule, other, alertStatusFailed, &fixture.failedOutOfScope},
		{fixture.rule, other, alertStatusQueued, &fixture.queuedOutOfScope},
		{movedRule, own, alertStatusFailed, &fixture.failedRuleOutOfScope},
	} {
		execution, err := insertSnapshotExecutionTx(ctx, tx, event.target.jobID, environment, event.snapshotDept)
		if err != nil {
			return fixture, err
		}
		if *event.id, err = insertRuleAlertEventTx(ctx, tx, event.target, execution, event.status); err != nil {
			return fixture, err
		}
	}
	return fixture, bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, nil)
}

// 部门范围的操作人在告警事件列表里只能看到执行属于本部门的事件：任务调到本部门之前的执行仍属于原部门，
// 它们的告警事件不能出现在列表里。列表里的任务编码和名称取自执行快照，不随任务定义后来的改名变化。
func TestAlertEventListOnlyReturnsEventsInDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fixture, err := prepareAlertEventScopeTx(ctx, tx, f)
		if err != nil {
			return err
		}
		list, err := Default().AlertEventList(ctx, jobmodel.AlertEventListInput{
			PageInput: jobmodel.PageInput{Page: 1, PageSize: 20}, RuleId: fixture.rule.ruleID})
		if err != nil {
			return err
		}
		listed := make(map[int64]jobmodel.AlertEventItem, len(list.Items))
		for _, item := range list.Items {
			listed[item.Id] = item
		}
		for _, id := range []int64{fixture.failedOutOfScope, fixture.queuedOutOfScope} {
			if _, ok := listed[id]; ok {
				return fmt.Errorf("event %d of another department's execution was listed", id)
			}
		}
		for _, id := range []int64{fixture.failedInScope, fixture.queuedInScope} {
			item, ok := listed[id]
			if !ok {
				return fmt.Errorf("in-scope event %d is missing from the list", id)
			}
			if want := snapshotExecutionCode(item.ExecutionId); item.JobCode != want || item.JobName != want {
				return fmt.Errorf("event %d shows job %q/%q, want the execution snapshot's %q", id, item.JobCode, item.JobName, want)
			}
		}
		if list.Total != 2 || len(list.Items) != 2 {
			return fmt.Errorf("list returned total=%d items=%d, want only the 2 in-scope events", list.Total, len(list.Items))
		}
		return nil
	})
}

// 部门范围的操作人只能重试范围内的失败事件。执行属于其他部门的事件，以及执行在本部门、但规则所属任务已调到其他部门的事件，
// 重试都按无权拒绝，事件仍是失败、重试次数和原因不变；范围内的同类事件可以重试。
func TestAlertEventRetryRequiresDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fixture, err := prepareAlertEventScopeTx(ctx, tx, f)
		if err != nil {
			return err
		}
		for _, refused := range []struct {
			name string
			id   int64
		}{{"another department's execution", fixture.failedOutOfScope}, {"a rule moved to another department", fixture.failedRuleOutOfScope}} {
			if err = expectPermissionDenied(Default().AlertEventRetry(ctx, refused.id)); err != nil {
				return fmt.Errorf("retrying the event of %s: %w", refused.name, err)
			}
			if err = expectAlertEventStateTx(ctx, tx, refused.id, alertStatusFailed, failedAlertRetryCount, failedAlertReason); err != nil {
				return fmt.Errorf("a refused retry changed the event of %s: %w", refused.name, err)
			}
		}
		if err = Default().AlertEventRetry(ctx, fixture.failedInScope); err != nil {
			return fmt.Errorf("an in-scope failed event must be retryable: %w", err)
		}
		return expectAlertEventStateTx(ctx, tx, fixture.failedInScope, alertStatusQueued, 0, "")
	})
}

// 部门范围的操作人只能取消范围内的待发送事件：执行属于其他部门的事件按无权拒绝、仍在排队，范围内的可以取消。
func TestAlertEventCancelRequiresDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fixture, err := prepareAlertEventScopeTx(ctx, tx, f)
		if err != nil {
			return err
		}
		if err = expectPermissionDenied(Default().AlertEventCancel(ctx, []int64{fixture.queuedOutOfScope}, false)); err != nil {
			return fmt.Errorf("cancelling the event of another department's execution: %w", err)
		}
		if err = expectAlertEventStateTx(ctx, tx, fixture.queuedOutOfScope, alertStatusQueued, 0, ""); err != nil {
			return fmt.Errorf("a refused cancel changed the event: %w", err)
		}
		if err = Default().AlertEventCancel(ctx, []int64{fixture.queuedInScope}, false); err != nil {
			return fmt.Errorf("an in-scope queued event must be cancellable: %w", err)
		}
		return expectAlertEventStateTx(ctx, tx, fixture.queuedInScope, alertStatusCancelled, 0, alertReasonCancelledByAdmin)
	})
}

// 手动重试只接受失败的事件（已发送的事件不能再发一遍），并让事件从头排队：状态回到 queued、重试次数归零、失败原因清空。
// 发送进程只领取重试次数未达上限的事件，次数不归零的话，用完次数的事件重新排队后永远不会被发送。
func TestRetryingAFailedAlertEventRequeuesItFromScratchPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		target, err := insertJobWithInboxRuleTx(ctx, tx, environment, 0, f.User)
		if err != nil {
			return err
		}
		execution, err := insertSnapshotExecutionTx(ctx, tx, target.jobID, environment, 0)
		if err != nil {
			return err
		}
		sent, err := insertRuleAlertEventTx(ctx, tx, target, execution, alertStatusSent)
		if err != nil {
			return err
		}
		failed, err := insertRuleAlertEventTx(ctx, tx, target, execution, alertStatusFailed)
		if err != nil {
			return err
		}
		if err = Default().AlertEventRetry(ctx, sent); err == nil {
			return errors.New("a sent event must not be retried")
		}
		if err = expectAlertEventStateTx(ctx, tx, sent, alertStatusSent, 0, ""); err != nil {
			return fmt.Errorf("a refused retry changed the sent event: %w", err)
		}
		if err = Default().AlertEventRetry(ctx, failed); err != nil {
			return fmt.Errorf("retrying a failed event: %w", err)
		}
		return expectAlertEventStateTx(ctx, tx, failed, alertStatusQueued, 0, "")
	})
}

// 告警投递记录列表先只在事件表上取出一页的编号、再连执行表和规则表取显示字段：按创建时间倒序，同一时间的按编号倒序，
// 翻页不重不漏；任务编码和名称取自执行快照，规则名照常带出；总数是筛选后的条数；翻过最后一页时是空页。
func TestAlertEventListPagesNewestFirstWithJoinedNamesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		target, err := insertJobWithInboxRuleTx(ctx, tx, environment, 0, f.User)
		if err != nil {
			return err
		}
		base := time.Now().UTC().Truncate(time.Second)
		// 依次写入的四条事件和它们的创建时间：第 2、4 条同一时间，第 4 条编号更大。
		offsets := []time.Duration{-3 * time.Hour, -time.Hour, -2 * time.Hour, -time.Hour}
		events := make([]int64, len(offsets))
		for index, offset := range offsets {
			execution, err := insertSnapshotExecutionTx(ctx, tx, target.jobID, environment, 0)
			if err != nil {
				return err
			}
			if events[index], err = insertRuleAlertEventTx(ctx, tx, target, execution, alertStatusQueued); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE job_alert_event SET created_at=$3 WHERE tenant_id=$1 AND id=$2",
				consts.DefaultTenantId, events[index], base.Add(offset)); err != nil {
				return err
			}
		}
		var listed []int64
		for page := 1; page <= 2; page++ {
			list, err := Default().AlertEventList(ctx, jobmodel.AlertEventListInput{
				PageInput: jobmodel.PageInput{Page: page, PageSize: 3}, RuleId: target.ruleID})
			if err != nil {
				return err
			}
			if list.Total != len(events) {
				return fmt.Errorf("page %d: total=%d, want %d", page, list.Total, len(events))
			}
			for _, item := range list.Items {
				if want := snapshotExecutionCode(item.ExecutionId); item.JobCode != want || item.JobName != want || item.RuleName != "alert event admin" {
					return fmt.Errorf("event %d shows job %q/%q rule %q", item.Id, item.JobCode, item.JobName, item.RuleName)
				}
				listed = append(listed, item.Id)
			}
		}
		if want := []int64{events[3], events[1], events[2], events[0]}; !slices.Equal(listed, want) {
			return fmt.Errorf("listed %v, want %v (newest first, same time by id descending)", listed, want)
		}
		beyond, err := Default().AlertEventList(ctx, jobmodel.AlertEventListInput{PageInput: jobmodel.PageInput{Page: 1001, PageSize: 10}, RuleId: target.ruleID})
		if err != nil || len(beyond.Items) != 0 {
			return fmt.Errorf("a page past the last row must be empty, got %+v err=%v", beyond, err)
		}
		return nil
	})
}

func TestBatchAlertEventCancelRejectsSendingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fixture, err := prepareAlertEventScopeTx(ctx, tx, f)
		if err != nil {
			return err
		}
		id := fixture.failedInScope
		if _, err = dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{Id: id, TenantId: consts.DefaultTenantId}).Data(do.JobAlertEvent{Status: alertStatusSending}).Update(); err != nil {
			return err
		}
		if Default().AlertEventCancel(ctx, []int64{id}, true) == nil || Default().AlertEventCancel(ctx, []int64{fixture.queuedInScope, id}, false) == nil {
			return fmt.Errorf("bulk cancellation touched a delivery already sending")
		}
		if err := expectAlertEventStateTx(ctx, tx, fixture.queuedInScope, alertStatusQueued, 0, ""); err != nil {
			return err
		}
		return Default().AlertEventCancel(ctx, []int64{id}, false)
	})
}
