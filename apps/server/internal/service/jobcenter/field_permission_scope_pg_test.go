package jobcenter

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/fieldpolicy"
	jobmodel "vogo/internal/model/jobcenter"
	systemservice "vogo/internal/service/system"
	"vogo/internal/testutil/bizfixture"
)

// 未归属部门的任务只有全部数据范围的用户能看到和修改，告警规则跟随所属任务的范围。字段守卫对范围外的任务和
// 告警规则也比对只读字段的话，猜对猜错会得到不同的错误；它必须先给出与写入时相同的范围检查结果。
func TestFieldGuardAnswersOutOfScopeJobsAndAlertRulesLikeTheServicePostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		rule, err := JobCenter().AlertRuleSave(ctx, jobmodel.AlertRuleSaveInput{
			Name: "scope alert", JobId: job, EventTypes: []string{"failed"}, Channel: alertChannelInbox,
			Receivers: []string{fmt.Sprint(f.Actor)}, CooldownSeconds: minAlertCooldownSeconds, Enabled: true,
		})
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeSelf, nil); err != nil {
			return err
		}
		_, jobScopeErr := ensureJobAccess(ctx, consts.DefaultTenantId, job)
		_, ruleScopeErr := ensureAlertRuleAccess(ctx, rule)
		if jobScopeErr == nil || ruleScopeErr == nil {
			return fmt.Errorf("fixture records must be outside the actor's data scope, job=%v rule=%v", jobScopeErr, ruleScopeErr)
		}
		failures := []string{}
		for _, tc := range []struct {
			name, policy, route string
			id                  int64
			service             error
		}{
			{"job status", "job-center:job.enabled:readonly", "POST /admin/job-center/jobs/status", job, jobScopeErr},
			{"alert rule status", "job-center:alert.enabled:readonly", "POST /admin/job-center/alert-rules/status", rule, ruleScopeErr},
		} {
			route := fieldpolicy.Catalog.Routes[tc.route]
			restricted := fieldpolicy.With(ctx, fieldpolicy.New([]string{tc.policy}), route.Resource)
			for _, enabled := range []bool{true, false} {
				_, err := systemservice.PrepareFieldParams(restricted, route, map[string]any{"ids": []any{fmt.Sprint(tc.id)}, "enabled": enabled})
				if gerror.Code(err).Code() != gerror.Code(tc.service).Code() || fmt.Sprint(err) != fmt.Sprint(tc.service) {
					failures = append(failures, fmt.Sprintf("%s: enabled=%v on an out-of-scope record must get the service's answer %q, got %v", tc.name, enabled, tc.service.Error(), err))
				}
			}
		}
		if len(failures) > 0 {
			return fmt.Errorf("%s", strings.Join(failures, "; "))
		}
		return nil
	})
}
