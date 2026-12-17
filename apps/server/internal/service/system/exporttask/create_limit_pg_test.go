package exporttask

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 导出在后台逐个生成文件，不限制排队数量会让一个用户或租户挤占所有导出：每个用户最多 3 个、每个租户最多 10 个未完成任务。
func TestExportTaskCreateLimitsUnfinishedTasksPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"system:user:export", "system:export:create"}); err != nil {
			return err
		}
		// 测试库里其他用例留下的未完成任务不计入本次断言；夹具事务结束后回滚。
		if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{TenantId: consts.DefaultTenantId}).
			WhereIn("status", []string{"queued", "running"}).Data(do.SysExportTask{Status: "cancelled"}).Update(); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
		if err != nil {
			return err
		}
		create := func() (int64, error) {
			return ExportTask().Create(ctx, &model.ExportTaskCreateInput{ExportType: "user", Query: map[string]any{}, ActorUserId: f.Actor, ActorSessionVersion: version})
		}
		const tooMany = "进行中的导出任务过多，请等待完成后再试"

		ids := make([]int64, 0, 3)
		for i := 0; i < 3; i++ {
			id, err := create()
			if err != nil {
				return fmt.Errorf("export %d within the user limit: %w", i+1, err)
			}
			ids = append(ids, id)
		}
		if _, err := create(); err == nil || !strings.Contains(err.Error(), tooMany) {
			return fmt.Errorf("a fourth unfinished export of one user must be rejected, got %v", err)
		}
		failed := snowflake.GenID()
		envelope := exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version, Filters: map[string]any{}}
		if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: failed, TenantId: consts.DefaultTenantId, ExportType: "user",
			Query: gjson.New(envelope), Status: "failed", CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		if err := ExportTask().Retry(ctx, failed, version); err == nil || !strings.Contains(err.Error(), tooMany) {
			return fmt.Errorf("retrying must not queue beyond the user limit, got %v", err)
		}
		if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{TenantId: consts.DefaultTenantId, Id: ids[0]}).
			Data(do.SysExportTask{Status: "running"}).Update(); err != nil {
			return err
		}
		if _, err := create(); err == nil || !strings.Contains(err.Error(), tooMany) {
			return fmt.Errorf("running exports must count as unfinished, got %v", err)
		}
		if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{TenantId: consts.DefaultTenantId, Id: ids[0]}).
			Data(do.SysExportTask{Status: "succeeded"}).Update(); err != nil {
			return err
		}
		if _, err := create(); err != nil {
			return fmt.Errorf("a finished export must free a slot: %w", err)
		}

		// 本用户剩 2 个 + 其他用户 8 个：本用户未到上限，但租户已有 10 个未完成任务。
		if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Where(do.SysExportTask{TenantId: consts.DefaultTenantId, Id: ids[1]}).
			Data(do.SysExportTask{Status: "cancelled"}).Update(); err != nil {
			return err
		}
		for i := 0; i < 8; i++ {
			if _, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId,
				ExportType: "user", Status: "queued", CreatedBy: snowflake.GenID()}).Insert(); err != nil {
				return err
			}
		}
		if _, err := create(); err == nil || !strings.Contains(err.Error(), tooMany) {
			return fmt.Errorf("an export beyond the tenant limit must be rejected, got %v", err)
		}
		return nil
	})
}

// 两个事务同时排队时，后一个要等前一个提交后再计数；否则都看到旧数量，会一起越过上限。
func TestExportTaskCapacityIsSerializedPerTenantPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	background := context.Background()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(background, "DELETE FROM shared.sys_export_task WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup export tasks: %v", err)
		}
	})
	user := snowflake.GenID()
	for i := 0; i < maxUnfinishedExportTasksPerUser-1; i++ {
		if _, err := g.DB().Exec(background, `INSERT INTO shared.sys_export_task (id, tenant_id, export_type, status, created_by) VALUES ($1, $2, 'user', 'queued', $3)`,
			snowflake.GenID(), tenantID, user); err != nil {
			t.Fatal(err)
		}
	}
	ctx := bizctx.WithValues(background, bizctx.Values{TenantID: tenantID, UserID: user})
	reserve := func(ctx context.Context, tx gdb.TX) error {
		if err := ensureExportTaskCapacityTx(ctx, tx, tenantID, user); err != nil {
			return err
		}
		_, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: snowflake.GenID(), TenantId: tenantID, ExportType: "user", Status: "queued", CreatedBy: user}).Insert()
		return err
	}

	reserved, release := make(chan struct{}), make(chan struct{})
	firstDone, secondDone := make(chan error, 1), make(chan error, 1)
	go func() {
		firstDone <- tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			if err := reserve(ctx, tx); err != nil {
				return err
			}
			close(reserved)
			<-release
			return nil
		})
	}()
	select {
	case <-reserved:
	case err := <-firstDone:
		t.Fatalf("first reservation failed: %v", err)
	}
	go func() { secondDone <- tenancy.Service().WithTenantContext(ctx, tenantID, reserve) }()
	select {
	case err := <-secondDone:
		close(release)
		<-firstDone
		t.Fatalf("a concurrent reservation counted before the first transaction committed: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if err := <-secondDone; err == nil || !strings.Contains(err.Error(), "进行中的导出任务过多") {
		t.Fatalf("the waiting reservation must see the committed task and be rejected, got %v", err)
	}
	count, err := g.DB().GetValue(background, "SELECT COUNT(*) FROM shared.sys_export_task WHERE tenant_id=$1 AND created_by=$2 AND status IN ('queued','running')", tenantID, user)
	if err != nil {
		t.Fatal(err)
	}
	if count.Int() != maxUnfinishedExportTasksPerUser {
		t.Fatalf("unfinished exports must stop at the user limit, got %d", count.Int())
	}
}
