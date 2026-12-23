package exporttask

import (
	"context"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 导出任务列表是页面列表：总数先数到 pgmodel.ListTotalCap 条，后面的页照常能翻；提交人账号已删除的任务
// 照旧不列出（连接条件里没有「未删除」，靠 WHERE 里的条件）。
func TestExportTaskListTotalStopsAtTheListCapPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"system:export:list", "system:export:audit"}); err != nil {
			return err
		}
		query := gjson.New(exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: 1, Filters: map[string]any{}}).String()
		if _, err := tx.ExecContext(ctx, `INSERT INTO shared.sys_export_task (id, tenant_id, export_type, query, status, created_by)
			SELECT $1::bigint + n, $2, 'user', $3::jsonb, 'succeeded', $4 FROM generate_series(1, $5::int) AS n`,
			snowflake.GenID(), consts.DefaultTenantId, query, f.Actor, pgmodel.ListTotalCap+1); err != nil {
			return err
		}
		deletedUser := snowflake.GenID()
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: deletedUser, TenantId: consts.DefaultTenantId, Username: "export_cap_deleted",
			Password: "unusable-test-hash", Status: 1, DeletedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		hidden, err := insertFixtureExportTask(ctx, tx, deletedUser)
		if err != nil {
			return err
		}

		for _, all := range []bool{false, true} {
			list, err := New().List(ctx, &model.ExportTaskListInput{Page: 1, PageSize: 100, All: all})
			if err != nil {
				return err
			}
			if list.Total != pgmodel.ListTotalCap || len(list.Items) != 100 {
				t.Fatalf("all=%v: the total must stop at the list cap %d, got total=%d items=%d", all, pgmodel.ListTotalCap, list.Total, len(list.Items))
			}
			if slices.Contains(exportTaskIds(list.Items), hidden) {
				t.Fatalf("all=%v: a task of a deleted user must stay hidden", all)
			}
		}
		if _, err := New().Detail(ctx, hidden); errorKey(err) != "export.task_not_found" {
			t.Fatalf("a task of a deleted user must not be found, got %v", err)
		}
		deep, err := New().List(ctx, &model.ExportTaskListInput{Page: pgmodel.ListTotalCap/100 + 1, PageSize: 100})
		if err != nil || len(deep.Items) != 1 {
			t.Fatalf("the task past the capped total must stay reachable, got %+v err=%v", deep, err)
		}
		return nil
	})
}
