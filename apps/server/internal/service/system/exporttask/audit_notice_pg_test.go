package exporttask

import (
	"context"
	"fmt"
	"github.com/gogf/gf/v2/os/gtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/base/i18n"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

func insertFixtureExportTask(ctx context.Context, tx gdb.TX, owner int64) (int64, error) {
	id := snowflake.GenID()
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
		task := entity.SysExportTask{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, ExportType: "user", CreatedBy: f.User}
		notifyExportFinished(ctx, task, exportOutcome{Succeeded: true, RowCount: 3, RetentionDays: 7})
		notice, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, SourceKind: "task", SourceKey: exportNoticeKey(task)}).
			Fields("id,title,content,text_params::text AS text_params").One()
		if err != nil {
			return err
		}
		params := notice["text_params"].String()
		if notice.IsEmpty() || notice["title"].String() != "export.inbox_succeeded_title" ||
			i18n.Stored(ctx, notice["title"].String(), params) != "导出完成：用户" || !strings.Contains(i18n.Stored(ctx, notice["content"].String(), params), "3") {
			t.Fatalf("the submitter must get a completion notice, got %v", notice)
		}
		recipients, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: consts.DefaultTenantId, NoticeId: notice["id"].Int64(), UserId: f.User}).Count()
		if err != nil || recipients != 1 {
			t.Fatalf("the notice must reach the submitter's inbox, got %d %v", recipients, err)
		}
		return nil
	})
}

func TestExportRetryOutcomeIsNotifiedAgainPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		task := entity.SysExportTask{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, ExportType: "user", CreatedBy: f.User, StartedAt: gtime.NewFromTime(time.Now().Add(-time.Minute))}
		notifyExportFinished(ctx, task, exportOutcome{Reason: i18n.M("export.failed_retry_later")})
		// 重试后同一任务再次执行，结果仍要通知提交人。
		task.StartedAt = gtime.Now()
		notifyExportFinished(ctx, task, exportOutcome{Succeeded: true, RowCount: 2, RetentionDays: 7})
		count, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, SourceKind: "task"}).
			WhereLike("source_key", fmt.Sprintf("export:%d%%", task.Id)).Count()
		if err != nil {
			return err
		}
		if count != 2 {
			t.Fatalf("each run of a retried export must notify the submitter, got %d notices", count)
		}
		return nil
	})
}
