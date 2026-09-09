package service

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

func TestDeletedAttachmentConcurrentRestorePurgeAndWorkerAcknowledgementPostgres(t *testing.T) {
	parsed, err := url.Parse(os.Getenv(pgtest.PostgresDSNEnv))
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" || err != nil || !strings.HasPrefix(parsed.Path, "/vogo_deleted_test_") {
		t.Skip("requires a dedicated vogo_deleted_test_* database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root := t.TempDir()
	path := filepath.Join(root, consts.DefaultTenantId, "race.txt")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	locator := attachmentObjectLocator{Version: 1, Driver: "local", Path: path, LocalRoot: root, CredentialRef: "none"}
	raw, err := encodeAttachmentObjectLocator(locator)
	if err != nil {
		t.Fatal(err)
	}
	id, queueID := utility.GenID(), utility.GenID()
	var actor int64
	err = Tenant().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		value, err := dao.AdminRole.Ctx(ctx).TX(tx).As("r").InnerJoin("admin_user_role ur", "ur.role_id=r.id AND ur.tenant_id=r.tenant_id AND ur.deleted_at IS NULL").Where("r.tenant_id", consts.DefaultTenantId).Where("r.code", consts.RoleCodePlatformSuperAdmin).Fields("ur.user_id").Limit(1).Value()
		if err != nil {
			return err
		}
		actor = value.Int64()
		if actor <= 0 {
			return errors.New("missing test administrator")
		}
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(do.SysAttachment{Id: id, TenantId: consts.DefaultTenantId, Name: "race.txt", Url: "/race.txt", Driver: "local", Path: path, Size: 4, CreatedBy: actor, DeletedBy: actor, DeletedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		_, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{Id: queueID, TenantId: consts.DefaultTenantId, AttachmentId: id, Driver: "local", Path: path, Url: raw, Status: attachmentQueueStatusDone}).Insert()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := Tenant().WithTenantContext(context.Background(), consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
			if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Id: id}).Delete(); err != nil {
				return err
			}
			_, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: consts.DefaultTenantId, Id: queueID}).Delete()
			return err
		}); err != nil {
			t.Error(err)
		}
	})
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: actor})
	input := &model.DeletedDataMutationInput{Resource: "system:attachment", Ids: []int64{id}}
	start, results := make(chan struct{}), make(chan error, 2)
	go func() { <-start; results <- DeletedData().Restore(ctx, input) }()
	go func() { <-start; results <- DeletedData().Purge(ctx, input) }()
	close(start)
	successes := 0
	for i := 0; i < 2; i++ {
		if err := <-results; err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent restore/purge succeeded %d times", successes)
	}
	var active bool
	err = Tenant().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		count, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Id: id}).Count()
		active = count == 1
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if active {
		if err := Tenant().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
			return Attachment().Delete(ctx, []int64{id})
		}); err != nil {
			t.Fatal(err)
		}
		if err := DeletedData().Purge(ctx, input); err != nil {
			t.Fatal(err)
		}
	}
	item, found, claimed, err := Attachment().claimAttachmentDeleteQueueItem(ctx, consts.DefaultTenantId)
	if err != nil || !found || !claimed || item.Id != queueID {
		t.Fatalf("claim test purge: found=%v claimed=%v err=%v", found, claimed, err)
	}
	if err := DeletedData().Restore(ctx, input); err == nil {
		t.Fatal("restoration raced past a worker claim")
	}
	if err := Attachment().finishAttachmentDeleteQueueItem(ctx, consts.DefaultTenantId, queueID, item.LeaseAt.Clone().Add(-time.Minute), nil); err != nil {
		t.Fatal(err)
	}
	err = Tenant().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		queue, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: consts.DefaultTenantId, Id: queueID}).Fields("status").One()
		if err != nil {
			return err
		}
		if queue["status"].String() != attachmentQueueStatusProcessing {
			return errors.New("stale worker acknowledged the current lease")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := deleteAttachmentObjectByLocatorOutsideTransaction(ctx, consts.DefaultTenantId, item.Locator); err != nil {
		t.Fatal(err)
	}
	if err := Attachment().finishAttachmentDeleteQueueItem(ctx, consts.DefaultTenantId, queueID, item.LeaseAt, nil); err != nil {
		t.Fatal(err)
	}
	err = Tenant().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		count, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Id: id}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("successful object cleanup retained deleted metadata")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDeletedAttachmentRetainsObjectAndPurgesOnlyAfterCleanupPostgres(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, consts.DefaultTenantId, "file.txt")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	locator := attachmentObjectLocator{Version: 1, Driver: "local", Path: path, LocalRoot: root, CredentialRef: "none"}
	raw, err := encodeAttachmentObjectLocator(locator)
	if err != nil {
		t.Fatal(err)
	}
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		id, queueID := utility.GenID(), utility.GenID()
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(do.SysAttachment{Id: id, TenantId: consts.DefaultTenantId, Name: "file.txt", Url: "/test-file.txt", Driver: "local", Path: path, Size: 4, CreatedBy: f.actor}).Insert(); err != nil {
			return err
		}
		if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{Id: queueID, TenantId: consts.DefaultTenantId, AttachmentId: id, Driver: "local", Path: path, Url: raw, Status: attachmentQueueStatusDone}).Insert(); err != nil {
			return err
		}
		if err := Tenant().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
			return Attachment().Delete(ctx, []int64{id})
		}); err != nil {
			return err
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal("soft deletion removed the object")
		}
		input := &model.DeletedDataMutationInput{Resource: "system:attachment", Ids: []int64{id}}
		if err := DeletedData().Restore(ctx, input); err != nil {
			return err
		}
		if err := Tenant().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
			return Attachment().Delete(ctx, []int64{id})
		}); err != nil {
			return err
		}
		preview, err := DeletedData().Preview(ctx, input, "purge")
		if err != nil {
			return err
		}
		if !preview.Deferred {
			t.Fatal("file purge must be deferred")
		}
		queue := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: consts.DefaultTenantId, Id: queueID})
		state, err := queue.Fields("purge_requested").One()
		if err != nil {
			return err
		}
		if state["purge_requested"].Bool() {
			t.Fatal("preview queued a real purge")
		}
		if err := DeletedData().Purge(ctx, input); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, input); err == nil {
			t.Fatal("purge request allowed restore")
		}
		count, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Id: id}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			t.Fatal("metadata removed before storage acknowledgement")
		}
		if err := deleteAttachmentObjectByLocatorOutsideTransaction(ctx, consts.DefaultTenantId, locator); err != nil {
			return err
		}
		if _, err := queue.Data(do.SysAttachmentDeleteQueue{Status: attachmentQueueStatusDone}).Update(); err != nil {
			return err
		}
		if err := finalizeAttachmentPurgeTx(ctx, tx, consts.DefaultTenantId, queueID); err != nil {
			return err
		}
		count, err = dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Id: id}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			t.Fatal("acknowledged purge retained metadata")
		}
		return nil
	})
}

func TestDeletedAttachmentRejectsMissingOrChangedLocalFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, consts.DefaultTenantId, "file.txt")
	proof := deletedAttachmentProof{size: 4, locator: attachmentObjectLocator{Version: 1, Driver: "local", Path: path, LocalRoot: root, CredentialRef: "none"}}
	if err := verifyDeletedAttachmentObject(context.Background(), consts.DefaultTenantId, proof); err == nil {
		t.Fatal("missing file passed verification")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyDeletedAttachmentObject(context.Background(), consts.DefaultTenantId, proof); err == nil {
		t.Fatal("changed size passed verification")
	}
}
