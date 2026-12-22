package attachment_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	systemattachment "vogo/internal/service/system/attachment"
	systemmaintenance "vogo/internal/service/system/maintenance"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// uploadBlockTimeout 是等上传走到写入存储那一步的最长时间。
const uploadBlockTimeout = 10 * time.Second

// errUploadInterrupted 是测试让写入存储中途失败时上传源返回的错误。
var errUploadInterrupted = errors.New("upload interrupted")

// blockedUpload 是一次停在中途的上传：停在写入存储之前（上传源第一次被打开时；系统生成的文件不做内容识别和病毒扫描，
// 第一次打开就是写入存储），或停在内容已全部写进存储、还没登记附件时。到了停的地方通知测试并等待放行。
type blockedUpload struct {
	paused    chan struct{}
	release   chan bool // true 写入完整内容，false 让写入失败
	result    chan uploadResult
	pauseOnce sync.Once
}

func (u *blockedUpload) pause() bool {
	u.pauseOnce.Do(func() { close(u.paused) })
	return <-u.release
}

// pausedReader 先交出全部内容，到返回 EOF 之前停下：这时内容已全部写进存储，上传还没登记附件。
type pausedReader struct {
	content *strings.Reader
	upload  *blockedUpload
}

func (r *pausedReader) Read(buffer []byte) (int, error) {
	if r.content.Len() > 0 {
		return r.content.Read(buffer)
	}
	if !r.upload.pause() {
		return 0, errUploadInterrupted
	}
	return 0, io.EOF
}

type uploadResult struct {
	id  int64
	err error
}

// startBlockedUpload 在后台上传 content，返回时上传已登记上传中的记录、停在写入存储之前。
func startBlockedUpload(t *testing.T, ctx context.Context, content string) *blockedUpload {
	t.Helper()
	return startPausedUpload(t, ctx, content, false)
}

// startPausedUpload 在后台上传 content，返回时上传停在写入存储之前（afterWrite 为 false）或内容已全部写进存储、还没登记附件时。
func startPausedUpload(t *testing.T, ctx context.Context, content string, afterWrite bool) *blockedUpload {
	t.Helper()
	upload := &blockedUpload{paused: make(chan struct{}), release: make(chan bool, 1), result: make(chan uploadResult, 1)}
	source := systemattachment.AttachmentUploadSource{Name: "report.csv", Size: int64(len(content)), MimeType: "text/csv", GeneratedByServer: true,
		Open: func() (io.ReadCloser, error) {
			if afterWrite {
				return io.NopCloser(&pausedReader{content: strings.NewReader(content), upload: upload}), nil
			}
			if !upload.pause() {
				return nil, errUploadInterrupted
			}
			return io.NopCloser(strings.NewReader(content)), nil
		}}
	go func() {
		id, err := systemattachment.TestStoreAttachmentSource(ctx, source)
		upload.result <- uploadResult{id: id, err: err}
	}()
	select {
	case <-upload.paused:
	case result := <-upload.result:
		t.Fatalf("the upload ended before it paused: id=%d err=%v", result.id, result.err)
	case <-time.After(uploadBlockTimeout):
		t.Fatal("the upload never reached its pause")
	}
	// 进程中途退出的场景不放行：测试结束时让写入失败，后台上传随之结束。
	t.Cleanup(func() {
		select {
		case upload.release <- false:
		default:
		}
		<-upload.result
	})
	return upload
}

// finish 放行写入，返回上传结果。
func (u *blockedUpload) finish(t *testing.T, write bool) uploadResult {
	t.Helper()
	u.release <- write
	select {
	case result := <-u.result:
		u.result <- result // 留给 Cleanup 读取
		return result
	case <-time.After(uploadBlockTimeout):
		t.Fatal("the upload did not finish after it was released")
		return uploadResult{}
	}
}

// uploadQueueRow 读出租户唯一的一条删除队列记录（本次上传登记的）。
func uploadQueueRow(t *testing.T, tenantID string) gdb.Record {
	t.Helper()
	rows, err := g.DB().GetAll(context.Background(), `SELECT id,attachment_id,status,path FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("the upload must keep exactly one queue record, got %v", rows.List())
	}
	return rows[0]
}

func assertUploadQueueRow(t *testing.T, step string, row gdb.Record, status string, attachmentID int64) {
	t.Helper()
	if row["status"].String() != status || row["attachment_id"].Int64() != attachmentID {
		t.Fatalf("%s: queue record %v, want status %s with attachment %d", step, row.Map(), status, attachmentID)
	}
}

// assertNoTenantOrphans 用每天的数据完整性巡检的同一套查询巡检租户。
func assertNoTenantOrphans(t *testing.T, tenantID, step string) {
	t.Helper()
	found, err := systemmaintenance.ScanTenantOrphans(context.Background(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("%s: the orphan scan reports %v", step, found)
	}
}

// newUploadQueueTenant 建一个存储不限额的租户，默认存储换成临时目录，返回租户和上传用的上下文。
func newUploadQueueTenant(t *testing.T) (string, context.Context) {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET quota_max_storage=0 WHERE id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
	original, err := systemattachment.DefaultStorageConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if original.Driver != "local" {
		t.Fatalf("the default storage must be local, got %q", original.Driver)
	}
	if _, err := g.DB().Exec(ctx, "UPDATE public.sys_storage_config SET local_path=$1 WHERE id=$2", t.TempDir(), original.Id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "UPDATE public.sys_storage_config SET local_path=$1, in_use=$2 WHERE id=$3",
			original.LocalPath, original.InUse, original.Id); err != nil {
			t.Errorf("restore the default storage: %v", err)
		}
	})
	return tenantID, bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID(), Language: "zh-CN"})
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// 上传进行中（附件还没登记）时，删除队列里的上传中记录不带附件编号，孤儿巡检报不出指向不存在附件的记录。上传成功时登记附件的
// 同一事务把记录标为完成、写上附件编号，之后它是这个附件的定位快照。修复前上传中的记录一开始就带着还不存在的附件编号，
// 巡检恰好在上传期间运行就报 sys_attachment_delete_queue.attachment_id->sys_attachment。
func TestUploadInProgressLeavesNoOrphanAndSucceedsPostgres(t *testing.T) {
	tenantID, ctx := newUploadQueueTenant(t)
	upload := startBlockedUpload(t, ctx, "id,name\n1,a\n")

	assertUploadQueueRow(t, "uploading", uploadQueueRow(t, tenantID), "provisioning", 0)
	assertNoTenantOrphans(t, tenantID, "uploading")

	result := upload.finish(t, true)
	if result.err != nil || result.id == 0 {
		t.Fatalf("the upload must succeed, got id=%d err=%v", result.id, result.err)
	}
	row := uploadQueueRow(t, tenantID)
	assertUploadQueueRow(t, "uploaded", row, systemattachment.AttachmentQueueStatusDone, result.id)
	if !fileExists(row["path"].String()) {
		t.Fatal("the uploaded file must be kept")
	}
	assertNoTenantOrphans(t, tenantID, "uploaded")
}

// 写入存储后登记附件失败（这里是写入期间配额被别的上传用完）：上传中的记录改为待删除，仍不带附件编号；删除队列删掉已写入的
// 文件后记录标为完成，按终态队列的保留期删除。每一步孤儿巡检都报不出孤儿。写入存储本身失败时一样处理。
func TestUploadFailuresAreCompensatedWithoutOrphansPostgres(t *testing.T) {
	for _, failure := range []string{"registration", "transfer"} {
		t.Run(failure, func(t *testing.T) {
			tenantID, ctx := newUploadQueueTenant(t)
			upload := startBlockedUpload(t, ctx, "id,name\n1,a\n")
			path := uploadQueueRow(t, tenantID)["path"].String()

			var result uploadResult
			if failure == "registration" {
				if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET quota_max_storage=1 WHERE id=$1", tenantID); err != nil {
					t.Fatal(err)
				}
				if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.sys_attachment (id,tenant_id,name,url,size) VALUES($1,$2,'used.bin','used',$3)`,
					snowflake.GenID(), tenantID, 1<<20); err != nil {
					t.Fatal(err)
				}
				// 配额读附件用量：直接写进附件表的文件由核对计入用量。
				if _, err := systemattachment.ReconcileAttachmentUsage(context.Background(), tenantID); err != nil {
					t.Fatal(err)
				}
				result = upload.finish(t, true)
				if message, ok := inputerror.Message(result.err); !ok || message.Key != "tenant.quota_exceeded" {
					t.Fatalf("registering beyond the quota must fail, got id=%d err=%v", result.id, result.err)
				}
				if !fileExists(path) {
					t.Fatal("the transfer must have written the file before registration failed")
				}
			} else {
				if result = upload.finish(t, false); result.err == nil {
					t.Fatalf("an interrupted transfer must fail the upload, got attachment %d", result.id)
				}
			}
			assertUploadQueueRow(t, "failed", uploadQueueRow(t, tenantID), "pending", 0)
			assertNoTenantOrphans(t, tenantID, "failed")

			if err := systemattachment.Default().ProcessDeleteQueue(context.Background()); err != nil {
				t.Fatal(err)
			}
			assertUploadQueueRow(t, "compensated", uploadQueueRow(t, tenantID), systemattachment.AttachmentQueueStatusDone, 0)
			if fileExists(path) {
				t.Fatal("the compensation must delete the written file")
			}
			assertNoTenantOrphans(t, tenantID, "compensated")

			assertQueueRetentionDeletes(t, tenantID)
		})
	}
}

// 进程在上传中途退出：上传中的记录一直停在上传中。超过等待时间（6 小时）后删除队列把它当补偿领走，删掉可能已写了一部分的文件，
// 记录标为完成、不带附件编号，按终态队列的保留期删除；每一步孤儿巡检都报不出孤儿。
func TestUploadAbandonedByAnExitedProcessIsCompensatedPostgres(t *testing.T) {
	tenantID, ctx := newUploadQueueTenant(t)
	startBlockedUpload(t, ctx, "id,name\n1,a\n")
	row := uploadQueueRow(t, tenantID)
	path := row["path"].String()
	// 退出的进程已写了一部分文件。
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("id,na"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.sys_attachment_delete_queue SET created_at=NOW()-INTERVAL '7 hours' WHERE id=$1", row["id"].Int64()); err != nil {
		t.Fatal(err)
	}
	assertNoTenantOrphans(t, tenantID, "abandoned")

	if err := systemattachment.Default().ProcessDeleteQueue(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertUploadQueueRow(t, "reclaimed", uploadQueueRow(t, tenantID), systemattachment.AttachmentQueueStatusDone, 0)
	if fileExists(path) {
		t.Fatal("the partly written file of the exited upload must be deleted")
	}
	assertNoTenantOrphans(t, tenantID, "reclaimed")

	assertQueueRetentionDeletes(t, tenantID)
}

// assertQueueRetentionDeletes 把已完成的记录推到终态队列保留期（30 天）之前，按保留期清理后记录删除。
func assertQueueRetentionDeletes(t *testing.T, tenantID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, "UPDATE shared.sys_attachment_delete_queue SET processed_at=NOW()-INTERVAL '31 days' WHERE tenant_id=$1", tenantID); err != nil {
		t.Fatal(err)
	}
	if err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		return systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_attachment_delete_queue", "processed_at", tenantID, time.Now().AddDate(0, 0, -30))
	}); err != nil {
		t.Fatal(err)
	}
	left, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if left.Int() != 0 {
		t.Fatalf("the finished upload record must be deleted after the queue retention, %d left", left.Int())
	}
}
