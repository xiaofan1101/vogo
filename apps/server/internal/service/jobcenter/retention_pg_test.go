package jobcenter

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/bizctx"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 任务中心的保留天数来自系统参数：租户可以设置得比平台更短，没设置的项继承平台。
func TestJobRetentionFollowsSystemConfigPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup tenant config: %v", err)
		}
	})
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	if err := systemconfig.Config().SaveSettings(tenantCtx, model.ConfigSaveInput{Values: map[string]string{systemconfig.JobLogRetentionDaysKey: "7"}}); err != nil {
		t.Fatal(err)
	}
	var got jobRetention
	err := (&Service{}).withTenant(tenantCtx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		got, err = jobRetentionForTenantTx(ctx, tx, tenantID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != (jobRetention{LogDays: 7, ExecutionDays: 90, AlertDays: 90}) {
		t.Fatalf("job retention = %+v, want the tenant log retention and the platform defaults", got)
	}
}
