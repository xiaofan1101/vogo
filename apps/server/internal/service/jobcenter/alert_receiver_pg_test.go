package jobcenter

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 修复前邮件接收人只在保存规则时校验：保存后把用户停用或改掉邮箱，告警仍发往规则里的旧地址。
func TestAlertEmailEventsSkipReceiversThatAreNoLongerEnabledTenantUsersPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		kept := utility.GenID()
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{
			Id: kept, TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("r8j_alert_%d", kept), Password: "unusable-test-hash",
			RealName: "告警接收人", Status: 1, CreatedBy: f.Actor,
		}).Insert(); err != nil {
			return err
		}
		emails := map[int64]string{}
		for _, user := range []int64{f.User, f.Actor, kept} {
			emails[user] = fmt.Sprintf("r8j-%d@example.com", user)
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: user}).
				Data(do.AdminUser{Email: emails[user]}).Update(); err != nil {
				return err
			}
		}
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		if _, err = JobCenter().AlertRuleSave(ctx, jobmodel.AlertRuleSaveInput{
			Name: "r8j email", JobId: job, EventTypes: []string{"failed"}, Channel: alertChannelEmail,
			Receivers:       []string{emails[f.User], emails[f.Actor], strings.ToUpper(emails[kept])},
			CooldownSeconds: minAlertCooldownSeconds, Enabled: true,
		}); err != nil {
			return err
		}
		// 保存后一个接收人被停用，另一个把邮箱改回别的地址。
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Data(do.AdminUser{Status: 0}).Update(); err != nil {
			return err
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).
			Data(do.AdminUser{Email: fmt.Sprintf("r8j-changed-%d@example.com", f.Actor)}).Update(); err != nil {
			return err
		}
		output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		for _, table := range []string{"job_execution_shard", "job_execution_attempt"} {
			if _, err = tx.ExecContext(ctx, "UPDATE "+table+" SET status='failed',finished_at=NOW() WHERE tenant_id=$1 AND execution_id=$2",
				consts.DefaultTenantId, output.ExecutionId); err != nil {
				return err
			}
		}
		if _, _, err = JobCenter().finalizeTerminalExecution(ctx, tx, consts.DefaultTenantId, output.ExecutionId, "", time.Now().UTC()); err != nil {
			return err
		}
		var events []entity.JobAlertEvent
		if err = dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).Scan(&events); err != nil {
			return err
		}
		key, err := jobpayload.Key(ctx)
		if err != nil {
			return err
		}
		receivers := make([]string, 0, len(events))
		for _, event := range events {
			receiver, _, decryptErr := jobpayload.DecryptText(key, consts.DefaultTenantId, event.Id, jobpayload.PurposeAlertEventReceiver, event.Receiver)
			if decryptErr != nil {
				return decryptErr
			}
			receivers = append(receivers, strings.ToLower(receiver))
		}
		if len(receivers) != 1 || receivers[0] != emails[kept] {
			return fmt.Errorf("alert email receivers = %v, want only the still enabled tenant user %s", receivers, emails[kept])
		}
		return nil
	})
}
