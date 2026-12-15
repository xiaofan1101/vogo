package backup

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// backupFileOpenTimeout 是等恢复打开备份文件的最长时间。
const backupFileOpenTimeout = 10 * time.Second

// 备份上传只经备份存放位置的对象存储客户端发出，这个客户端受出站地址策略保护：存储地址指向本机等内网地址时，
// 上传失败且请求根本到不了那个地址。防的是有存储配置权限的人把备份地址指向内网服务，借备份上传探测或攻击内网。
func TestTenantBackupUploadToAPrivateAddressIsBlockedPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	var reached atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	storageID := createBackupS3Config(t, ctx, fmt.Sprintf("内网备份 %d", snowflake.GenID()), server.URL)
	tenantID := fmt.Sprintf("bkssrf_%d", snowflake.GenID()%1_000_000_000)
	local := filepath.Join(t.TempDir(), tenantID+"-test.json")
	if err := os.WriteFile(local, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := syncTenantBackupObject(ctx, tenantID, local, storageID); err == nil {
		t.Error("uploading a backup to a loopback storage address must fail")
	}
	if count := reached.Load(); count != 0 {
		t.Errorf("a backup upload to a loopback address must be blocked before it is sent, the server got %d requests", count)
	}
	// 对照：换成放行本机地址的客户端后同一次上传能到达，说明上面拦下它的是出站地址策略，不是别的配置问题。
	useLoopbackObjectStorageClient(t)
	if _, err := syncTenantBackupObject(ctx, tenantID, local, storageID); err != nil || reached.Load() == 0 {
		t.Fatalf("the same upload must reach the storage once loopback is allowed, err=%v", err)
	}
}

// 恢复先在事务外读完、解析完备份文件，再开恢复事务；读备份记录、领取任务的短事务也在读文件前提交。
// 防的是读一个很大（或很慢）的备份文件期间一直占着数据库连接和事务，拖住其他请求。
// 备份文件换成命名管道：后台任务恢复时读文件会停在那里，这时本库不能有停在事务中的会话。
func TestTenantRestoreReadsTheBackupFileOutsideAnyTransactionPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx, _ := operlog.WithRecorder(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1}), 0)
	pipe := filepath.Join(t.TempDir(), tenantID+"-backup.json")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	backupID := fmt.Sprint(snowflake.GenID())
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_backup_record (id,tenant_id,type,status,path,driver) VALUES ($1,$2,'manual','success',$3,'local')`,
		backupID, tenantID, pipe); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE id=$1", backupID); err != nil {
			t.Errorf("cleanup backup record: %v", err)
		}
	})

	t.Cleanup(func() {
		for _, table := range []string{"tenant_restore", "tenant_maintenance"} {
			_, _ = g.DB().Exec(context.Background(), "DELETE FROM public."+table+" WHERE tenant_id=$1", tenantID)
		}
	})
	if _, err := TenantBackup().Restore(ctx, &model.TenantBackupRestoreInput{Id: backupID}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- TenantBackup().ProcessRestores(context.Background())
	}()
	writer := openWhenRestoreReads(t, pipe, done)
	t.Cleanup(func() { _ = writer.Close() })
	assertNoSessionInTransaction(t)
	// 写入另一个租户的快照：恢复读到后按「租户不匹配」拒绝，不会真的改数据。
	if _, err := writer.WriteString(`{"tenantId":"another_tenant"}`); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if reason, _, ok := inputerror.ClientText(ctx, <-done); !ok || reason != "backup.tenant_mismatch" {
		t.Fatalf("the restore must read the backup file it was given and reject the other tenant's snapshot, got %s", reason)
	}
}

// openWhenRestoreReads 等恢复打开命名管道读取，返回写端；恢复没读文件就结束时测试失败。
func openWhenRestoreReads(t *testing.T, pipe string, done <-chan error) *os.File {
	t.Helper()
	deadline := time.Now().Add(backupFileOpenTimeout)
	for time.Now().Before(deadline) {
		// 非阻塞地打开写端：还没有读的一方时返回 ENXIO。
		writer, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			return writer
		}
		if !errors.Is(err, syscall.ENXIO) {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			t.Fatalf("the restore finished without reading the backup file: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Fatal("the restore never opened the backup file")
	return nil
}

// assertNoSessionInTransaction 本库没有停在事务中等客户端的会话。
func assertNoSessionInTransaction(t *testing.T) {
	t.Helper()
	sessions, err := g.DB().GetAll(context.Background(), `SELECT pid, state, left(query, 160) AS query FROM pg_stat_activity
		WHERE datname = current_database() AND pid <> pg_backend_pid() AND state LIKE 'idle in transaction%'`)
	if err != nil {
		t.Errorf("read database sessions: %v", err)
		return
	}
	if len(sessions) != 0 {
		t.Errorf("no transaction may stay open while the backup file is read, got %v", sessions.List())
	}
}

// 租户正在清除数据（purging）时拒绝恢复：清除已经删了一部分数据，再把租户标回正常会得到一个缺数据的租户。
func TestRestoringATenantBeingPurgedIsRejectedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		purging := fmt.Sprintf("restore_purge_%d", snowflake.GenID()%1_000_000_000)
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.tenant (id,name,status,deleted_at,archive_status,archived_at,purge_after)
			VALUES ($1,$1,1,NOW(),'purging',NOW(),NOW()-INTERVAL '1 minute')`, purging); err != nil {
			return err
		}
		err := restoreTenantMetadataTx(ctx, tx, purging)
		if reason, _, ok := inputerror.ClientText(ctx, err); !ok || reason != "backup.tenant_purging" {
			return fmt.Errorf("restoring a tenant being purged must return backup.tenant_purging, got %v", err)
		}
		return nil
	})
}

// 清除任务领取租户（锁住租户行、archived 改成 purging）还没提交时开始恢复：恢复要锁住租户行等它提交，读到 purging 后拒绝。
// 不加锁时恢复读到旧的 archived，等清除提交后照样把租户改回正常，清除接着删数据，租户被标成正常却缺了数据。
func TestRestoreWaitsForAPurgeClaimInProgressPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant SET deleted_at=NOW(),archive_status='archived',archived_at=NOW(),purge_after=NOW()-INTERVAL '1 minute'
		WHERE id=$1`, tenantID); err != nil {
		t.Fatal(err)
	}

	contenderErr, err := pgtest.ContendWithHeldLocks(ctx, func(ctx context.Context, tx gdb.TX) error {
		// 与清除任务领取租户（maintenance.ClaimTenantPurge）相同的写入，先不提交。
		_, err := tx.ExecContext(ctx, `UPDATE public.tenant SET archive_status='purging',updated_at=NOW()
			WHERE id=$1 AND archive_status='archived' AND deleted_at IS NOT NULL`, tenantID)
		return err
	}, func() error {
		return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			return restoreTenantMetadataTx(ctx, tx, tenantID)
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if reason, _, ok := inputerror.ClientText(ctx, contenderErr); !ok || reason != "backup.tenant_purging" {
		t.Errorf("a restore racing the purge claim must wait for it and be rejected, got %v", contenderErr)
	}
	state, err := g.DB().GetOne(ctx, "SELECT archive_status, deleted_at IS NOT NULL AS deleted FROM public.tenant WHERE id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if state["archive_status"].String() != "purging" || !state["deleted"].Bool() {
		t.Errorf("the tenant being purged must stay deleted and purging, got %v", state.Map())
	}
}
