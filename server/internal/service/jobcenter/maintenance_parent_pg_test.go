package jobcenter

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 依赖触发的子执行在父执行结束后才创建，通常晚于父执行到期。修复前父执行先按保留期删掉，子执行的 parent_execution_id 指向
// 不存在的执行，孤儿巡检报 job_execution.parent_execution_id->job_execution。现在还被未删除子执行引用的父执行不删：
// 子执行没到期时父执行一直留着；子执行也到期时先删子执行，父执行在下一轮删除。
func TestExpiredParentExecutionWaitsForItsChildrenPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	jobID := snowflake.GenID()
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_execution WHERE tenant_id='default' AND job_id=$1", jobID)
	}
	cleanup()
	t.Cleanup(cleanup)
	now := time.Now().UTC()
	expired, fresh := now.AddDate(0, 0, -400), now.Add(-time.Hour)
	parentOfFresh, freshChild := snowflake.GenID(), snowflake.GenID()
	parentOfExpired, expiredChild := snowflake.GenID(), snowflake.GenID()
	for _, row := range []struct {
		id, parent int64
		finished   time.Time
	}{
		{parentOfFresh, 0, expired}, {freshChild, parentOfFresh, fresh},
		{parentOfExpired, 0, expired}, {expiredChild, parentOfExpired, expired.Add(time.Hour)},
	} {
		var parent any
		if row.parent > 0 {
			parent = row.parent
		}
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.job_execution
			(id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,parent_execution_id,finished_at,created_at,updated_at)
			VALUES($1,'default',$2,1,'parent-retention','parent-retention','parent','parent-retention:'||$1::bigint::text,'succeeded',$3,$4,$4,$4)`,
			row.id, jobID, parent, row.finished); err != nil {
			t.Fatal(err)
		}
	}
	batchSize := cleanupBatchSize()
	remaining := func(step string, want map[int64]bool) {
		t.Helper()
		for id, wantKept := range want {
			count, err := g.DB().GetCount(ctx, "SELECT COUNT(*) FROM shared.job_execution WHERE tenant_id='default' AND id=$1", id)
			if err != nil {
				t.Fatal(err)
			}
			if (count == 1) != wantKept {
				t.Fatalf("%s: execution %d kept=%v, want %v", step, id, count == 1, wantKept)
			}
		}
		dangling, err := g.DB().GetCount(ctx, `SELECT COUNT(*) FROM shared.job_execution child
			WHERE child.tenant_id='default' AND child.job_id=$1 AND child.parent_execution_id IS NOT NULL
			  AND NOT EXISTS (SELECT 1 FROM shared.job_execution parent WHERE parent.tenant_id=child.tenant_id AND parent.id=child.parent_execution_id)`, jobID)
		if err != nil {
			t.Fatal(err)
		}
		if dangling != 0 {
			t.Fatalf("%s: %d child executions point to deleted parents", step, dangling)
		}
	}

	if err := (&Service{configSvc: Default().configSvc}).cleanupTenantJobData(ctx, "default", batchSize, 5, now); err != nil {
		t.Fatal(err)
	}
	// 第一轮里 parentOfExpired 可能在子执行删除后的下一批里一起删掉（租户里过期执行多于一批时），不检查它。
	remaining("first run", map[int64]bool{parentOfFresh: true, freshChild: true, expiredChild: false})

	if err := (&Service{configSvc: Default().configSvc}).cleanupTenantJobData(ctx, "default", batchSize, 5, now); err != nil {
		t.Fatal(err)
	}
	remaining("second run", map[int64]bool{parentOfFresh: true, freshChild: true, parentOfExpired: false, expiredChild: false})
}
