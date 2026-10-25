package exporttask

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func insertFixtureExportTask(ctx context.Context, tx gdb.TX, owner int64) (int64, error) {
	id := utility.GenID()
	envelope := exportTaskEnvelope{ActorUserId: owner, ActorSessionVersion: 1, Filters: map[string]any{}}
	_, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: id, TenantId: consts.DefaultTenantId, ExportType: "user", Query: gjson.New(envelope), Status: "queued", CreatedBy: owner}).Insert()
	return id, err
}

func exportTaskIds(items []model.ExportTaskItem) []int64 {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.Id)
	}
	return ids
}

func TestExportTaskAuditViewListsEveryUsersTasksPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		mine, err := insertFixtureExportTask(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		theirs, err := insertFixtureExportTask(ctx, tx, f.User)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"system:export:list"}); err != nil {
			return err
		}
		if _, err := ExportTask().List(ctx, &model.ExportTaskListInput{Page: 1, PageSize: 100, All: true}); err == nil {
			t.Fatal("listing everyone's exports requires the audit permission")
		}
		own, err := ExportTask().List(ctx, &model.ExportTaskListInput{Page: 1, PageSize: 100})
		if err != nil {
			return err
		}
		if ids := exportTaskIds(own.Items); !slices.Contains(ids, mine) || slices.Contains(ids, theirs) {
			t.Fatalf("users see only their own exports, got %v", ids)
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"system:export:list", "system:export:audit"}); err != nil {
			return err
		}
		all, err := ExportTask().List(ctx, &model.ExportTaskListInput{Page: 1, PageSize: 100, All: true})
		if err != nil {
			return err
		}
		if ids := exportTaskIds(all.Items); !slices.Contains(ids, mine) || !slices.Contains(ids, theirs) {
			t.Fatalf("auditors see every user's exports, got %v", ids)
		}
		for _, item := range all.Items {
			if item.Id == theirs && item.CreatedByName != "删除回归用户" {
				t.Fatalf("audit view must show who submitted the export, got %+v", item)
			}
		}
		if _, err := ExportTask().Detail(ctx, theirs); err != nil {
			t.Fatalf("auditors can open another user's export details: %v", err)
		}
		return nil
	})
}

func TestExportCompletionNotifiesTheSubmitterPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		task := entity.SysExportTask{Id: utility.GenID(), TenantId: consts.DefaultTenantId, ExportType: "user", CreatedBy: f.User}
		notifyExportFinished(ctx, task, exportOutcome{Succeeded: true, RowCount: 3, RetentionDays: 7})
		notice, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, SourceKind: "task", SourceKey: exportNoticeKey(task.Id)}).One()
		if err != nil {
			return err
		}
		if notice.IsEmpty() || !strings.Contains(notice["title"].String(), "导出完成") || !strings.Contains(notice["content"].String(), "3") {
			t.Fatalf("the submitter must get a completion notice, got %v", notice)
		}
		recipients, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: consts.DefaultTenantId, NoticeId: notice["id"].Int64(), UserId: f.User}).Count()
		if err != nil || recipients != 1 {
			t.Fatalf("the notice must reach the submitter's inbox, got %d %v", recipients, err)
		}
		return nil
	})
}
