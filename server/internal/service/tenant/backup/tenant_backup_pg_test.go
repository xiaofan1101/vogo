package backup

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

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
	local := filepath.Join(t.TempDir(), tenantID+"-test.zip")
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

// 已删除、还没清除的租户：数据冻结，平台不设维护也能人工备份，后台读快照要放行；开始清除以后不再读。
func TestBackupSnapshotReadsADeletedTenantUntilPurgePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant SET deleted_at=NOW(),archive_status='archived',archived_at=NOW(),purge_after=NOW()+INTERVAL '30 days' WHERE id=$1`, tenantID); err != nil {
		t.Fatal(err)
	}
	read := 0
	if err := readTenantSnapshotTx(ctx, tenantID, func(context.Context, gdb.TX) error { read++; return nil }); err != nil || read != 1 {
		t.Fatalf("a deleted tenant that is not purged yet must be readable, read=%d err=%v", read, err)
	}
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant SET archive_status='purging' WHERE id=$1`, tenantID); err != nil {
		t.Fatal(err)
	}
	if err := readTenantSnapshotTx(ctx, tenantID, func(context.Context, gdb.TX) error { read++; return nil }); err == nil || read != 1 {
		t.Fatalf("a tenant being purged must not be read, read=%d err=%v", read, err)
	}
}
