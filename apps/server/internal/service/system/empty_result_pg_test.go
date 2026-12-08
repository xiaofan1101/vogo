package system

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
	systemguard "vogo/internal/service/system/guard"
	systemmaintenance "vogo/internal/service/system/maintenance"
	systemmenu "vogo/internal/service/system/menu"
	systemrole "vogo/internal/service/system/role"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestEmptyAttachmentDeleteQueuePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	item, found, claimed, err := systemattachment.Attachment().ClaimAttachmentDeleteQueueItem(context.Background(), tenantID)
	if err != nil || found || claimed || item.Id != 0 {
		t.Fatalf("empty queue: id=%d found=%v claimed=%v err=%v", item.Id, found, claimed, err)
	}
}

func TestDeleteMissingAttachmentIsIdempotentPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	err := tenancy.Service().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		return systemattachment.DeleteAttachmentsTx(ctx, tx, tenantID, 0, []int64{snowflake.GenID()})
	})
	if err != nil {
		t.Fatalf("deleting an absent attachment must be a no-op: %v", err)
	}
}

func TestMissingSingleRecordsReturnBusinessErrorsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	missingID := snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: missingID})
	for _, test := range []struct {
		name string
		want string
		run  func(context.Context, gdb.TX) error
	}{

		{"menu", "菜单不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := systemmenu.LoadMenuMutationStateTx(ctx, tx, tenantID, missingID)
			return err
		}},
		{"role", "角色不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := systemrole.LoadRoleProtectionStateTx(ctx, tx, tenantID, missingID)
			return err
		}},
		{"user", "用户不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := systemguard.LoadUserProtectionState(ctx, tenantID, missingID, true)
			return err
		}},
		{"current profile", "用户不存在", func(ctx context.Context, tx gdb.TX) error {
			_, err := systemuser.User().GetCurrentProfile(ctx)
			return err
		}},
		{"export actor", "会话已过期", func(ctx context.Context, tx gdb.TX) error {
			return systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantID, missingID, 1)
		}},

		{"data scope actor", "会话已过期", func(ctx context.Context, tx gdb.TX) error {
			_, err := systemaccess.CurrentDataScopeTx(ctx, tx)
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := tenancy.Service().WithTenantContext(ctx, tenantID, test.run)
			if err == nil || errors.Is(err, sql.ErrNoRows) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("missing record: got %v, want business error containing %q", err, test.want)
			}
		})
	}
}

func TestAttachmentQueueClaimBoundariesPostgres(t *testing.T) {
	emptyTenantID, taskTenantID := pgtest.NewTenant(t), pgtest.NewTenant(t)
	queueID, attachmentID := snowflake.GenID(), snowflake.GenID()
	root := t.TempDir()
	path := filepath.Join(root, taskTenantID, "test.txt")
	locator, err := systemattachment.EncodeAttachmentObjectLocator(systemattachment.AttachmentObjectLocator{Driver: "local", Path: path, LocalRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_attachment_delete_queue
		(id, tenant_id, attachment_id, driver, path, url, status) VALUES ($1, $2, $3, 'local', $4, $5, 'pending')`,
		queueID, taskTenantID, attachmentID, path, locator); err != nil {
		t.Fatal(err)
	}
	if _, found, claimed, err := systemattachment.Attachment().ClaimAttachmentDeleteQueueItem(ctx, emptyTenantID); err != nil || found || claimed {
		t.Fatalf("another tenant's task must not be claimed: found=%v claimed=%v err=%v", found, claimed, err)
	}
	err = tenancy.Service().WithTenantContext(ctx, taskTenantID, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.QueryContext(ctx, "SELECT id FROM sys_attachment_delete_queue WHERE tenant_id=$1 AND id=$2 FOR UPDATE", taskTenantID, queueID); err != nil {
			return err
		}
		if _, found, claimed, err := systemattachment.Attachment().ClaimAttachmentDeleteQueueItem(context.Background(), taskTenantID); err != nil || found || claimed {
			t.Errorf("a locked task must be skipped: found=%v claimed=%v err=%v", found, claimed, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	item, found, claimed, err := systemattachment.Attachment().ClaimAttachmentDeleteQueueItem(ctx, taskTenantID)
	if err != nil || !found || !claimed || item.Id != queueID || item.LeaseAt == nil {
		t.Fatalf("claim after empty tenant: item=%+v found=%v claimed=%v err=%v", item, found, claimed, err)
	}
	if _, found, claimed, err := systemattachment.Attachment().ClaimAttachmentDeleteQueueItem(ctx, taskTenantID); err != nil || found || claimed {
		t.Fatalf("an active lease must not be claimed twice: found=%v claimed=%v err=%v", found, claimed, err)
	}
}

func TestSingleRecordQueriesPreserveDatabaseErrorsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID()})
	for _, test := range []struct {
		name string
		run  func(context.Context, gdb.TX) error
	}{

		{"user info", func(ctx context.Context, tx gdb.TX) error {
			_, err := systemuser.User().GetUserInfo(ctx, bizctx.UserID(ctx))
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	if claimed, err := systemmaintenance.ClaimTenantPurge(ctx, tenantID); err != nil || claimed {
		t.Errorf("active tenant is not purgeable: claimed=%v err=%v", claimed, err)
	}
	if completed, err := systemmaintenance.PurgeTenantDataBatch(ctx, tenancy.ScopeInfo{Id: tenantID}); err != nil || completed {
		t.Errorf("active tenant is not purged: completed=%v err=%v", completed, err)
	}
}

func TestSessionVersionReturningPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	rollback := errors.New("rollback session-version fixtures")
	err := tenancy.Service().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		userID := snowflake.GenID()
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{
			Id: userID, TenantId: tenantID, Username: "scan-test", Password: "unused-in-session-test", Status: 1,
		}).Insert(); err != nil {
			return err
		}
		for _, want := range []int64{2, 3} {
			got, err := systemsession.BumpSessionVersionTx(ctx, tx, tenantID, systemsession.SessionPrincipalAdmin, userID)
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
