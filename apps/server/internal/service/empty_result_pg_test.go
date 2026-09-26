package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"vogo/hack/cli/generator"
	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

func newEmptyResultTestTenant(t *testing.T) string {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	ctx := context.Background()
	tenantID := "empty_scan_" + strconv.FormatInt(utility.GenID(), 10)
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
		VALUES ($1, $2, 'shared', 'shared', 1)`, tenantID, "empty result regression"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		for _, query := range []string{
			"DELETE FROM shared.sys_cron_log WHERE tenant_id=$1",
			"DELETE FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1",
			"DELETE FROM shared.sys_attachment WHERE tenant_id=$1",
			"DELETE FROM public.tenant WHERE id=$1",
		} {
			if _, err := g.DB().Exec(ctx, query, tenantID); err != nil {
				t.Errorf("cleanup empty-result fixture: %v", err)
			}
		}
	})
	return tenantID
}

func TestCronLogListScopesToSelectedTaskPostgres(t *testing.T) {
	tenantID := newEmptyResultTestTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	now := time.Now()
	for _, item := range []struct {
		id           int64
		taskName     string
		invokeTarget string
	}{
		{utility.GenID(), "数据清理", "cleanup_primary"},
		{utility.GenID(), "数据清理归档", "cleanup_archive"},
		{utility.GenID(), "数据清理", "cleanup_secondary"},
	} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_cron_log
			(id, tenant_id, task_name, invoke_target, status, started_at, task_id, definition_version, trigger_kind, request_id)
			VALUES ($1, $2, $3, $4, 1, $5, $1, 1, 'manual', $6)`, item.id, tenantID, item.taskName, item.invokeTarget, now, fmt.Sprint(item.id)); err != nil {
			t.Fatal(err)
		}
	}

	var output *model.CronLogListOutput
	err := Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = Cron().LogList(ctx, &model.CronLogListInput{
			Page: 1, PageSize: 10, Status: -1, TaskName: "数据清理", InvokeTarget: "cleanup_primary",
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if output.Total != 1 || len(output.Items) != 1 || output.Items[0].InvokeTarget != "cleanup_primary" {
		t.Fatalf("selected task logs = %+v, total=%d; want only cleanup_primary", output.Items, output.Total)
	}
}

func TestEmptyAttachmentDeleteQueuePostgres(t *testing.T) {
	tenantID := newEmptyResultTestTenant(t)
	item, found, claimed, err := Attachment().claimAttachmentDeleteQueueItem(context.Background(), tenantID)
	if err != nil || found || claimed || item.Id != 0 {
		t.Fatalf("empty queue: id=%d found=%v claimed=%v err=%v", item.Id, found, claimed, err)
	}
}

func TestDeleteMissingAttachmentIsIdempotentPostgres(t *testing.T) {
	tenantID := newEmptyResultTestTenant(t)
	err := Tenant().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		return deleteAttachmentsTx(ctx, tx, tenantID, 0, []int64{utility.GenID()})
	})
	if err != nil {
		t.Fatalf("deleting an absent attachment must be a no-op: %v", err)
	}
}

func TestMissingSingleRecordsReturnBusinessErrorsPostgres(t *testing.T) {
	tenantID := newEmptyResultTestTenant(t)
	missingID := utility.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: missingID})
	for _, test := range []struct {
		name string
		want string
		run  func(context.Context, gdb.TX) error
	}{
		{"category", "内容分类不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := lockCmsCategoryTx(ctx, tx, tenantID, missingID)
			return err
		}},
		{"page", "页面不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := lockCmsPageTx(ctx, tx, tenantID, missingID)
			return err
		}},
		{"page slug", "页面不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := lockCmsPageBySlugTx(ctx, tx, tenantID, "missing")
			return err
		}},
		{"member level", "会员等级不存在", func(ctx context.Context, tx gdb.TX) error {
			return validateMemberLevel(ctx, tx, tenantID, missingID, 0)
		}},
		{"member group", "会员分组不存在", func(ctx context.Context, tx gdb.TX) error {
			return validateMemberGroup(ctx, tx, tenantID, missingID)
		}},
		{"member avatar", "头像", func(ctx context.Context, tx gdb.TX) error {
			return validateMemberAvatarAttachment(ctx, tx, tenantID, missingID)
		}},
		{"menu", "菜单不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := loadMenuMutationStateTx(ctx, tx, tenantID, missingID)
			return err
		}},
		{"role", "角色不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := loadRoleProtectionStateTx(ctx, tx, tenantID, missingID)
			return err
		}},
		{"user", "用户不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := loadUserProtectionState(ctx, tenantID, missingID, true)
			return err
		}},
		{"current profile", "用户不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := User().GetCurrentProfile(ctx)
			return err
		}},
		{"export actor", "会话已过期", func(ctx context.Context, tx gdb.TX) error {
			return validateAdminCSVExportActorTx(ctx, tx, tenantID, missingID, 1)
		}},
		{"member session", "会员会话已失效", func(ctx context.Context, tx gdb.TX) error {
			_, err := validatePortalMemberTx(ctx, tx, model.MemberPortalAuthenticatedInput{
				TenantId: tenantID, MemberId: missingID, Username: "missing", SessionId: "missing", SessionVersion: 1,
			}, false)
			return err
		}},
		{"cron log", "任务日志不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := Cron().LogDetail(ctx, missingID)
			return err
		}},
		{"sms template", "短信模板不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := SMS().Preview(ctx, &model.SmsPreviewInput{TemplateId: missingID})
			return err
		}},
		{"run cron", "定时任务不存在", func(ctx context.Context, tx gdb.TX) error {
			return Cron().RunNow(ctx, missingID, "missing-cron-request-12345")
		}},
		{"enable cron", "定时任务不存在", func(ctx context.Context, tx gdb.TX) error {
			return Cron().SetStatus(ctx, []int64{missingID}, 1)
		}},
		{"export detail", "导出任务不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := ExportTask().Detail(ctx, missingID)
			return err
		}},
		{"export download", "导出文件不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := ExportTask().Download(ctx, missingID)
			return err
		}},
		{"generation config", "生成配置不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := Gen().Detail(ctx, missingID)
			return err
		}},
		{"data scope actor", "会话已过期", func(ctx context.Context, tx gdb.TX) error {
			_, err := Role().currentDataScopeTx(ctx, tx)
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := Tenant().WithTenantContext(ctx, tenantID, test.run)
			if err == nil || errors.Is(err, sql.ErrNoRows) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("missing record: got %v, want business error containing %q", err, test.want)
			}
		})
	}
}

func TestMissingDeletesAreIdempotentPostgres(t *testing.T) {
	tenantID := newEmptyResultTestTenant(t)
	missingID := utility.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	for _, test := range []struct {
		name string
		run  func(context.Context) error
	}{
		{"member level", func(ctx context.Context) error { return Member().LevelDelete(ctx, []int64{missingID}) }},
		{"member group", func(ctx context.Context) error { return Member().GroupDelete(ctx, []int64{missingID}) }},
		{"member menu", func(ctx context.Context) error { return Member().MenuDelete(ctx, []int64{missingID}) }},
		{"sms variable", func(ctx context.Context) error { return SMS().VariableDelete(ctx, []int64{missingID}) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error { return test.run(ctx) })
			if err != nil {
				t.Fatalf("deleting an absent record must be a no-op: %v", err)
			}
		})
	}
}

func TestAttachmentQueueClaimBoundariesPostgres(t *testing.T) {
	emptyTenantID, taskTenantID := newEmptyResultTestTenant(t), newEmptyResultTestTenant(t)
	queueID, attachmentID := utility.GenID(), utility.GenID()
	root := t.TempDir()
	path := filepath.Join(root, taskTenantID, "test.txt")
	locator, err := encodeAttachmentObjectLocator(attachmentObjectLocator{Driver: "local", Path: path, LocalRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_attachment_delete_queue
		(id, tenant_id, attachment_id, driver, path, url, status) VALUES ($1, $2, $3, 'local', $4, $5, 'pending')`,
		queueID, taskTenantID, attachmentID, path, locator); err != nil {
		t.Fatal(err)
	}
	if _, found, claimed, err := Attachment().claimAttachmentDeleteQueueItem(ctx, emptyTenantID); err != nil || found || claimed {
		t.Fatalf("another tenant's task must not be claimed: found=%v claimed=%v err=%v", found, claimed, err)
	}
	err = Tenant().WithTenantContext(ctx, taskTenantID, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.QueryContext(ctx, "SELECT id FROM sys_attachment_delete_queue WHERE tenant_id=$1 AND id=$2 FOR UPDATE", taskTenantID, queueID); err != nil {
			return err
		}
		if _, found, claimed, err := Attachment().claimAttachmentDeleteQueueItem(context.Background(), taskTenantID); err != nil || found || claimed {
			t.Errorf("a locked task must be skipped: found=%v claimed=%v err=%v", found, claimed, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	item, found, claimed, err := Attachment().claimAttachmentDeleteQueueItem(ctx, taskTenantID)
	if err != nil || !found || !claimed || item.Id != queueID || item.LeaseAt == nil {
		t.Fatalf("claim after empty tenant: item=%+v found=%v claimed=%v err=%v", item, found, claimed, err)
	}
	if _, found, claimed, err := Attachment().claimAttachmentDeleteQueueItem(ctx, taskTenantID); err != nil || found || claimed {
		t.Fatalf("an active lease must not be claimed twice: found=%v claimed=%v err=%v", found, claimed, err)
	}
}

func TestSingleRecordQueriesPreserveDatabaseErrorsPostgres(t *testing.T) {
	tenantID := newEmptyResultTestTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: utility.GenID()})
	for _, test := range []struct {
		name string
		run  func(context.Context, gdb.TX) error
	}{
		{"category", func(ctx context.Context, tx gdb.TX) error {
			_, err := lockCmsCategoryTx(ctx, tx, tenantID, utility.GenID())
			return err
		}},
		{"user info", func(ctx context.Context, tx gdb.TX) error {
			_, err := User().GetUserInfo(ctx, bizctx.UserID(ctx))
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
				// Only this transaction loses access to business tables; no schema or data is changed.
				if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO pg_catalog"); err != nil {
					return err
				}
				return test.run(ctx, tx)
			})
			var cause *pq.Error
			if !errors.As(err, &cause) || (cause.Code != "42P01" && cause.Code != "25P02") {
				t.Fatalf("database failure was hidden or relabeled: %v", err)
			}
		})
	}
}

func TestEmptyBackgroundClaimsPostgres(t *testing.T) {
	tenantID := newEmptyResultTestTenant(t)
	ctx := context.Background()
	if task, claimed, err := ExportTask().claimNext(ctx, tenantID); err != nil || claimed || task.Id != 0 {
		t.Errorf("empty export queue: id=%d claimed=%v err=%v", task.Id, claimed, err)
	}
	if claimed, err := claimTenantPurge(ctx, tenantID); err != nil || claimed {
		t.Errorf("active tenant is not purgeable: claimed=%v err=%v", claimed, err)
	}
	if completed, err := purgeTenantDataBatch(ctx, tenantScope{Id: tenantID, SchemaMode: "shared", SchemaName: "shared"}); err != nil || completed {
		t.Errorf("active tenant is not purged: completed=%v err=%v", completed, err)
	}
}

func TestGeneratedMenuLookupFirstAndRepeatPostgres(t *testing.T) {
	tenantID := newEmptyResultTestTenant(t)
	rollback := errors.New("rollback generated-menu fixtures")
	err := Tenant().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		data := generator.TplDataV2{EntityName: "ScanFixture", ModulePath: "tests", ShortTable: "scan_fixture"}
		for range 2 {
			if err := ensureGeneratedMenuTx(ctx, tx, tenantID, 0, data); err != nil {
				return err
			}
			count, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantID}).Count()
			if err != nil {
				return err
			}
			if count != 5 {
				return fmt.Errorf("generated menu count=%d, want one menu and four buttons", count)
			}
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("first/repeat generated-menu lookup: %v", err)
	}
}

func TestSessionVersionReturningPostgres(t *testing.T) {
	tenantID := newEmptyResultTestTenant(t)
	rollback := errors.New("rollback session-version fixtures")
	err := Tenant().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		userID := utility.GenID()
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{
			Id: userID, TenantId: tenantID, Username: "scan-test", Password: "unused-in-session-test", Status: 1,
		}).Insert(); err != nil {
			return err
		}
		for _, want := range []int64{2, 3} {
			got, err := bumpSessionVersionTx(ctx, tx, tenantID, sessionPrincipalAdmin, userID)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("session version=%d, want %d", got, want)
			}
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("session-version RETURNING: %v", err)
	}
}
