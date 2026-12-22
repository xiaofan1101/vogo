package jobcenter

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 任务中心的保留天数来自系统参数：平台调长后，租户可以在下限（默认值）和平台值之间设置，没设置的项继承平台。
func TestJobRetentionFollowsSystemConfigPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	if err := systemconfig.New().UpdateSettings(platformCtx, model.ConfigUpdateInput{Values: map[string]string{
		systemconfig.JobExecutionRetentionDaysKey: "200", systemconfig.JobAlertRetentionDaysKey: "150",
	}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := systemconfig.New().UpdateSettings(platformCtx, model.ConfigUpdateInput{Reset: []string{systemconfig.JobExecutionRetentionDaysKey, systemconfig.JobAlertRetentionDaysKey}}); err != nil {
			t.Errorf("reset platform job retention: %v", err)
		}
	})
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := systemconfig.New().UpdateSettings(tenantCtx, model.ConfigUpdateInput{Values: map[string]string{systemconfig.JobExecutionRetentionDaysKey: "120"}}); err != nil {
		t.Fatal(err)
	}
	var got jobRetention
	err := (&Service{configSvc: Default().configSvc}).withTenant(tenantCtx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		got, err = jobRetentionForTenantTx(ctx, tx, tenantID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != (jobRetention{LogDays: 30, ExecutionDays: 120, AlertDays: 150}) {
		t.Fatalf("job retention = %+v, want the tenant execution retention and the platform values", got)
	}
}
