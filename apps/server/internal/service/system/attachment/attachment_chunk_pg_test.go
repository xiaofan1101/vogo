package attachment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/antivirus"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/pgtest"
	"vogo/internal/test/uploadtest"
	"vogo/utility/snowflake"
)

// chunkTestFile 是 2 片多一点的文本文件，每片内容不同，用来确认按序号拼接。
func chunkTestFile() []byte {
	size := 2*consts.AttachmentChunkBytes + 5
	content := make([]byte, size)
	for index := range content {
		content[index] = byte('a' + index/int(consts.AttachmentChunkBytes))
	}
	return content
}

func chunkOf(content []byte, index int) []byte {
	start := int64(index) * consts.AttachmentChunkBytes
	end := min(start+consts.AttachmentChunkBytes, int64(len(content)))
	return content[start:end]
}

func chunkStartInput(name string, content []byte) model.AttachmentChunkStartInput {
	sum := sha256.Sum256(chunkOf(content, 0))
	return model.AttachmentChunkStartInput{Name: name, Size: int64(len(content)), LastModified: 1_765_000_000_000, HeadSHA256: hex.EncodeToString(sum[:])}
}

func chunkFileHeader(t *testing.T, data []byte) *multipart.FileHeader {
	t.Helper()
	var file *multipart.FileHeader
	gtest.C(t, func(gt *gtest.T) { file = uploadtest.File(gt, "blob", data) })
	return file
}

// chunkTestTenant 用默认租户（有套餐，配额检查能通过）和一个新的用户编号；分片上传的事务都已提交，
// 测试结束时按用户删掉留下的续传记录、分片登记、附件和补偿记录。
func chunkTestTenant(t *testing.T) (string, int64) {
	t.Helper()
	pgtest.RequireDB(t)
	tenantId, userId := consts.DefaultTenantId, snowflake.GenID()
	t.Cleanup(func() {
		ctx := context.Background()
		err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
			var rows []entity.SysAttachmentChunkUpload
			if err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkUpload{TenantId: tenantId, CreatedBy: userId}).Scan(&rows); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			uploads, queueIds := []int64{}, []int64{}
			for _, row := range rows {
				uploads = append(uploads, row.Id)
				if row.QueueId != 0 {
					queueIds = append(queueIds, row.QueueId)
				}
			}
			if len(queueIds) > 0 {
				// 合并的补偿记录不关联附件（附件登记前就写入），按续传记录上的补偿记录编号删除。
				if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenantId}).WhereIn("id", queueIds).Delete(); err != nil {
					return err
				}
			}
			if len(uploads) > 0 {
				if _, err := dao.SysAttachmentChunkPart.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkPart{TenantId: tenantId}).WhereIn("upload_id", uploads).Delete(); err != nil {
					return err
				}
				if _, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkUpload{TenantId: tenantId}).WhereIn("id", uploads).Delete(); err != nil {
					return err
				}
			}
			if _, err := dao.SysLog.Ctx(ctx).TX(tx).Where(do.SysLog{TenantId: tenantId, UserId: userId}).Delete(); err != nil {
				return err
			}
			attachments, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenantId, CreatedBy: userId}).Fields("id").Array()
			if err != nil || len(attachments) == 0 {
				return err
			}
			if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenantId}).WhereIn("attachment_id", attachments).Delete(); err != nil {
				return err
			}
			_, err = dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenantId}).WhereIn("id", attachments).Delete()
			return err
		})
		if err != nil {
			t.Errorf("clean up chunk upload fixture: %v", err)
		}
	})
	return tenantId, userId
}

func chunkTestService(scanner antivirus.Scanner, scannerErr error) *Service {
	service := attachmentServiceWithScanner(scanner, scannerErr)
	service.runChunkMerge = func(merge func()) { merge() }
	return service
}

// chunkTestContext 模拟经过操作日志中间件的请求：开始上传要用执行前写下的那条日志的编号（这里只给编号，不写日志行，
// 写入结果时找不到日志就不写）。要核对日志内容的测试用 auditedChunkRequest。
func chunkTestContext(tenantId string, userId int64) context.Context {
	ctx, _ := operlog.WithRecorder(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantId, UserID: userId, Language: "zh-CN"}), snowflake.GenID())
	return ctx
}

func uploadChunks(t *testing.T, ctx context.Context, service *Service, uploadId int64, content []byte, indexes ...int) {
	t.Helper()
	for _, index := range indexes {
		if err := service.UploadChunk(ctx, model.AttachmentChunkInput{UploadID: uploadId, Index: index, File: chunkFileHeader(t, chunkOf(content, index))}); err != nil {
			t.Fatalf("upload chunk %d: %v", index, err)
		}
	}
}

func loadChunkRow(t *testing.T, tenantId string, uploadId int64) entity.SysAttachmentChunkUpload {
	t.Helper()
	var row entity.SysAttachmentChunkUpload
	err := WithAttachmentTenantTransaction(context.Background(), tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		return dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: uploadId}).Scan(&row)
	})
	// 记录已删除时返回零值。
	if err != nil && !pgmodel.IsNoRows(err) {
		t.Fatalf("load chunk upload: %v", err)
	}
	return row
}

func chunkDirExists(t *testing.T, row entity.SysAttachmentChunkUpload) bool {
	t.Helper()
	locator, err := chunkUploadLocator(row)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := localChunkDir(locator, row.TenantId, row.Id)
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(dir)
	return err == nil
}

func assertChunkError(t *testing.T, err error, want string) {
	t.Helper()
	_, shown, ok := inputerror.ClientText(context.Background(), err)
	if !ok || shown != want {
		t.Fatalf("want error %q, got %q (ok=%v err=%v)", want, shown, ok, err)
	}
}

// 分片可以乱序上传（第 0 片除外的顺序不限）；重新选中同一文件时返回原记录和已收到的分片；收齐后合并成附件，内容按序号拼接，
// 分片目录和分片登记随之删除。
func TestChunkUploadResumesAndMergesIntoAttachmentPostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	ctx := chunkTestContext(tenantId, userId)
	service := chunkTestService(nil, nil)
	content := chunkTestFile()
	input := chunkStartInput("big-report.txt", content)

	state, err := service.StartChunkUpload(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if state.Status != chunkUploadStatusUploading || state.ChunkCount != 3 || state.ChunkSize != consts.AttachmentChunkBytes || len(state.ReceivedChunks) != 0 {
		t.Fatalf("a new upload must start empty with 3 chunks, got %+v", state)
	}
	uploadChunks(t, ctx, service, state.UploadID, content, 0, 2)

	resumed, err := service.StartChunkUpload(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.UploadID != state.UploadID || len(resumed.ReceivedChunks) != 2 || resumed.ReceivedChunks[0] != 0 || resumed.ReceivedChunks[1] != 2 {
		t.Fatalf("selecting the same file again must resume the same upload, got %+v", resumed)
	}
	_, err = service.CompleteChunkUpload(ctx, state.UploadID)
	assertChunkError(t, err, "还有 1 片没有上传")

	uploadChunks(t, ctx, service, state.UploadID, content, 1)
	if _, err := service.CompleteChunkUpload(ctx, state.UploadID); err != nil {
		t.Fatal(err)
	}
	done, err := service.ChunkUploadStatus(ctx, state.UploadID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != chunkUploadStatusDone || done.AttachmentID == 0 || done.Error != "" {
		t.Fatalf("the merged upload must be registered as an attachment, got %+v", done)
	}
	var attachment entity.SysAttachment
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		return dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: tenantId, Id: done.AttachmentID}).Scan(&attachment)
	}); err != nil {
		t.Fatal(err)
	}
	merged, err := os.ReadFile(attachment.Path)
	if err != nil {
		t.Fatal(err)
	}
	if attachment.Name != "big-report.txt" || attachment.Size != int64(len(content)) || attachment.CreatedBy != userId || !bytes.Equal(merged, content) {
		t.Fatalf("the attachment must hold the chunks in order, name=%q size=%d createdBy=%d equal=%v", attachment.Name, attachment.Size, attachment.CreatedBy, bytes.Equal(merged, content))
	}
	row := loadChunkRow(t, tenantId, state.UploadID)
	if chunkDirExists(t, row) {
		t.Fatal("merged chunks must be removed from storage")
	}
	_, err = service.StartChunkUpload(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	err = service.UploadChunk(ctx, model.AttachmentChunkInput{UploadID: state.UploadID, Index: 0, File: chunkFileHeader(t, chunkOf(content, 0))})
	assertChunkError(t, err, "这个文件已开始合并或已结束，不能再上传")
}

// 续传记录只给开始上传的本人用；分片的序号、大小和第 0 片内容都要与开始时一致。
func TestChunkUploadRejectsForeignAndMismatchedChunksPostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	ctx := chunkTestContext(tenantId, userId)
	service := chunkTestService(nil, nil)
	content := chunkTestFile()
	state, err := service.StartChunkUpload(ctx, chunkStartInput("mismatch.txt", content))
	if err != nil {
		t.Fatal(err)
	}

	_, otherUser := chunkTestTenant(t)
	other := chunkTestContext(tenantId, otherUser)
	_, err = service.ChunkUploadStatus(other, state.UploadID)
	assertChunkError(t, err, "上传记录不存在或已过期，请重新上传")
	err = service.UploadChunk(other, model.AttachmentChunkInput{UploadID: state.UploadID, Index: 0, File: chunkFileHeader(t, chunkOf(content, 0))})
	assertChunkError(t, err, "上传记录不存在或已过期，请重新上传")

	changed := bytes.Clone(chunkOf(content, 0))
	changed[0] = 'z'
	err = service.UploadChunk(ctx, model.AttachmentChunkInput{UploadID: state.UploadID, Index: 0, File: chunkFileHeader(t, changed)})
	assertChunkError(t, err, "文件内容与开始上传时不一致，请重新选择文件")
	err = service.UploadChunk(ctx, model.AttachmentChunkInput{UploadID: state.UploadID, Index: 2, File: chunkFileHeader(t, chunkOf(content, 1))})
	assertChunkError(t, err, "上传文件大小不一致")
	err = service.UploadChunk(ctx, model.AttachmentChunkInput{UploadID: state.UploadID, Index: 3, File: chunkFileHeader(t, []byte("x"))})
	assertChunkError(t, err, "分片序号无效")
}

// 取消删除分片目录和记录；超过 24 小时没有新分片的记录由清理任务删除，还在传的不动。
func TestChunkUploadCancelAndExpiryRemoveChunksPostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	ctx := chunkTestContext(tenantId, userId)
	service := chunkTestService(nil, nil)
	content := chunkTestFile()

	cancelled, err := service.StartChunkUpload(ctx, chunkStartInput("cancel.txt", content))
	if err != nil {
		t.Fatal(err)
	}
	uploadChunks(t, ctx, service, cancelled.UploadID, content, 0)
	before := loadChunkRow(t, tenantId, cancelled.UploadID)
	if !chunkDirExists(t, before) {
		t.Fatal("received chunks must be stored")
	}
	if err := service.CancelChunkUpload(ctx, cancelled.UploadID); err != nil {
		t.Fatal(err)
	}
	if chunkDirExists(t, before) || loadChunkRow(t, tenantId, cancelled.UploadID).Id != 0 {
		t.Fatal("cancel must remove the chunks and the record")
	}

	expired, err := service.StartChunkUpload(ctx, chunkStartInput("expired.txt", content))
	if err != nil {
		t.Fatal(err)
	}
	active, err := service.StartChunkUpload(ctx, chunkStartInput("active.txt", content))
	if err != nil {
		t.Fatal(err)
	}
	uploadChunks(t, ctx, service, expired.UploadID, content, 0)
	expiredRow := loadChunkRow(t, tenantId, expired.UploadID)
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: expired.UploadID}).
			Data(do.SysAttachmentChunkUpload{ActiveAt: gtime.New(time.Now().Add(-25 * time.Hour))}).Update()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := service.cleanupExpiredChunkUploads(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if chunkDirExists(t, expiredRow) || loadChunkRow(t, tenantId, expired.UploadID).Id != 0 {
		t.Fatal("an upload idle for over 24 hours must be removed with its chunks")
	}
	if loadChunkRow(t, tenantId, active.UploadID).Id == 0 {
		t.Fatal("an upload still in progress must be kept")
	}
}

// 扫描服务暂时不可用时合并失败但保留分片，改回上传中并给出原因，恢复后重试合并成功；检出病毒时记录改成失败，
// 删除分片，不登记附件。
func TestChunkMergeRetriesTransientFailuresAndDiscardsInfectedFilesPostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	ctx := chunkTestContext(tenantId, userId)
	content := chunkTestFile()

	unavailable := chunkTestService(nil, errors.New("clamd 未配置"))
	state, err := unavailable.StartChunkUpload(ctx, chunkStartInput("retry.txt", content))
	if err != nil {
		t.Fatal(err)
	}
	uploadChunks(t, ctx, unavailable, state.UploadID, content, 0, 1, 2)
	if _, err := unavailable.CompleteChunkUpload(ctx, state.UploadID); err != nil {
		t.Fatal(err)
	}
	retry, err := unavailable.ChunkUploadStatus(ctx, state.UploadID)
	if err != nil {
		t.Fatal(err)
	}
	if retry.Status != chunkUploadStatusUploading || retry.Error != "文件安全扫描暂不可用，请稍后重试" || len(retry.ReceivedChunks) != 3 {
		t.Fatalf("a transient failure must keep the chunks for a retry, got %+v", retry)
	}
	clean := chunkTestService(&fakeUploadScanner{}, nil)
	if _, err := clean.CompleteChunkUpload(ctx, state.UploadID); err != nil {
		t.Fatal(err)
	}
	if done, err := clean.ChunkUploadStatus(ctx, state.UploadID); err != nil || done.Status != chunkUploadStatusDone {
		t.Fatalf("the retried merge must succeed, got %+v err=%v", done, err)
	}

	infected := chunkTestService(&fakeUploadScanner{verdict: antivirus.Verdict{Infected: true, Signature: "Test.Signature"}}, nil)
	bad, err := infected.StartChunkUpload(ctx, chunkStartInput("infected.txt", content))
	if err != nil {
		t.Fatal(err)
	}
	uploadChunks(t, ctx, infected, bad.UploadID, content, 0, 1, 2)
	if _, err := infected.CompleteChunkUpload(ctx, bad.UploadID); err != nil {
		t.Fatal(err)
	}
	failed, err := infected.ChunkUploadStatus(ctx, bad.UploadID)
	if err != nil {
		t.Fatal(err)
	}
	row := loadChunkRow(t, tenantId, bad.UploadID)
	if failed.Status != chunkUploadStatusFailed || failed.Error != "文件包含病毒或恶意内容，已拒绝上传" || chunkDirExists(t, row) {
		t.Fatalf("an infected file must fail without keeping chunks, got %+v", failed)
	}
	if _, err := os.Stat(mustLocator(t, row).Path); !os.IsNotExist(err) {
		t.Fatalf("an infected file must not be written to storage, stat err=%v", err)
	}
	count, err := countAttachments(ctx, tenantId, row.AttachmentId)
	if err != nil || count != 0 {
		t.Fatalf("an infected file must not be registered, count=%d err=%v", count, err)
	}
	// 本地存储先扫描再登记补偿记录：检出病毒的文件不留下补偿记录。
	var queued int
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		queued, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenantId, Path: mustLocator(t, row).Path}).Count()
		return err
	}); err != nil || row.QueueId != 0 || queued != 0 {
		t.Fatalf("an infected local file must leave no compensation record, queue=%d queued=%d err=%v", row.QueueId, queued, err)
	}
}

func mustLocator(t *testing.T, row entity.SysAttachmentChunkUpload) AttachmentObjectLocator {
	t.Helper()
	locator, err := chunkUploadLocator(row)
	if err != nil {
		t.Fatal(err)
	}
	return locator
}

func countAttachments(ctx context.Context, tenantId string, id int64) (int, error) {
	var count int
	err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		count, err = dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenantId, Id: id}).Count()
		return err
	})
	return count, err
}

// capturedMerges 收下要在后台执行的合并，由测试决定何时执行，模拟慢合并、服务器中途停顿等情况。
type capturedMerges struct {
	mu     sync.Mutex
	merges []func()
}

func (c *capturedMerges) run(merge func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.merges = append(c.merges, merge)
}

func (c *capturedMerges) take(t *testing.T, index int) func() {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.merges) <= index {
		t.Fatalf("merge %d was not launched, got %d", index, len(c.merges))
	}
	return c.merges[index]
}

// 合并开始后才到的重复分片请求被拒绝，已登记的分片文件保持原样，合并照常成功。
func TestChunkUploadLateDuplicateKeepsRegisteredChunkPostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	ctx := chunkTestContext(tenantId, userId)
	merges := &capturedMerges{}
	service := chunkTestService(nil, nil)
	service.runChunkMerge = merges.run
	content := chunkTestFile()
	state, err := service.StartChunkUpload(ctx, chunkStartInput("late.txt", content))
	if err != nil {
		t.Fatal(err)
	}
	uploadChunks(t, ctx, service, state.UploadID, content, 0, 1, 2)
	if _, err := service.CompleteChunkUpload(ctx, state.UploadID); err != nil {
		t.Fatal(err)
	}

	err = service.UploadChunk(ctx, model.AttachmentChunkInput{UploadID: state.UploadID, Index: 1, File: chunkFileHeader(t, chunkOf(content, 1))})
	assertChunkError(t, err, "这个文件已开始合并或已结束，不能再上传")
	row := loadChunkRow(t, tenantId, state.UploadID)
	dir, err := localChunkDir(mustLocator(t, row), tenantId, row.Id)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("the registered chunks must stay untouched and no temporary file may remain, got %d entries", len(entries))
	}

	merges.take(t, 0)()
	if done, err := service.ChunkUploadStatus(ctx, state.UploadID); err != nil || done.Status != chunkUploadStatusDone {
		t.Fatalf("the merge must still succeed, got %+v err=%v", done, err)
	}
}

// 同一用户同时开始很多个大文件时，未完成数的上限在锁内检查，不会一起超额。
func TestChunkUploadCapacityIsCheckedUnderLockPostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	ctx := chunkTestContext(tenantId, userId)
	service := chunkTestService(nil, nil)
	content := chunkTestFile()
	var wg sync.WaitGroup
	var mu sync.Mutex
	started, rejected := 0, 0
	for index := range attachmentChunkMaxActivePerUser + 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.StartChunkUpload(ctx, chunkStartInput(fmt.Sprintf("parallel-%d.txt", index), content))
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				started++
				return
			}
			if _, shown, _ := inputerror.ClientText(context.Background(), err); shown == fmt.Sprintf("未完成的大文件已有 %d 个，请先完成或取消一些再上传", attachmentChunkMaxActivePerUser) {
				rejected++
				return
			}
			t.Errorf("unexpected begin error: %v", err)
		}()
	}
	wg.Wait()
	if started != attachmentChunkMaxActivePerUser || rejected != 5 {
		t.Fatalf("exactly %d uploads may start, started=%d rejected=%d", attachmentChunkMaxActivePerUser, started, rejected)
	}
}

// 合并心跳过期被接手后，原来的合并（服务器停顿后恢复）不能再改记录；接手的合并成功，只登记一个附件。
func TestStaleChunkMergeTakeoverFencesTheOriginalMergePostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	ctx := chunkTestContext(tenantId, userId)
	merges := &capturedMerges{}
	service := chunkTestService(nil, nil)
	service.runChunkMerge = merges.run
	content := chunkTestFile()
	state, err := service.StartChunkUpload(ctx, chunkStartInput("takeover.txt", content))
	if err != nil {
		t.Fatal(err)
	}
	uploadChunks(t, ctx, service, state.UploadID, content, 0, 1, 2)
	if _, err := service.CompleteChunkUpload(ctx, state.UploadID); err != nil {
		t.Fatal(err)
	}
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: state.UploadID}).
			Data(do.SysAttachmentChunkUpload{HeartbeatAt: gtime.New(time.Now().Add(-5 * time.Minute))}).Update()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ChunkUploadStatus(ctx, state.UploadID); err != nil {
		t.Fatal(err)
	}

	merges.take(t, 0)()
	if stale := loadChunkRow(t, tenantId, state.UploadID); stale.Status != chunkUploadStatusMerging || stale.Error != "" {
		t.Fatalf("the original merge must not change a record taken over by another merge, got status=%s error=%q", stale.Status, stale.Error)
	}
	merges.take(t, 1)()
	row := loadChunkRow(t, tenantId, state.UploadID)
	count, err := countAttachments(ctx, tenantId, row.AttachmentId)
	if row.Status != chunkUploadStatusDone || err != nil || count != 1 {
		t.Fatalf("the merge that took over must register exactly one attachment, status=%s count=%d err=%v", row.Status, count, err)
	}
}

// 未启用扫描时本地文件已写成，但进程在登记前停止。接手时配置已生效，必须重新扫描实际待登记的成品。
func TestLocalChunkRetryScansExistingFileBeforeRegistrationPostgres(t *testing.T) {
	tenantID, userID := chunkTestTenant(t)
	ctx := chunkTestContext(tenantID, userID)
	service := chunkTestService(nil, nil)
	content := []byte("local document")
	state, err := service.StartChunkUpload(ctx, chunkStartInput("existing.txt", content))
	if err != nil {
		t.Fatal(err)
	}
	uploadChunks(t, ctx, service, state.UploadID, content, 0)
	row := loadChunkRow(t, tenantID, state.UploadID)
	if _, err := beginChunkMerge(ctx, row); err != nil {
		t.Fatal(err)
	}
	row = loadChunkRow(t, tenantID, state.UploadID)
	locator := mustLocator(t, row)
	if _, err := service.mergeLocalChunks(ctx, row, locator, AttachmentUploadSource{Name: row.FileName, Size: row.FileSize, multipart: true}); err != nil {
		t.Fatal(err)
	}
	// 重试时仅剩成品，不能依赖原分片可读。
	dir, err := localChunkDir(locator, tenantID, state.UploadID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(localChunkPath(dir, 0)); err != nil {
		t.Fatal(err)
	}
	if err := WithAttachmentTenantTransaction(ctx, tenantID, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkUpload{TenantId: tenantID, Id: state.UploadID}).
			Data(do.SysAttachmentChunkUpload{HeartbeatAt: gtime.New(time.Now().Add(-5 * time.Minute))}).Update()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	scanner := &fakeUploadScanner{verdict: antivirus.Verdict{Infected: true}}
	retry, err := chunkTestService(scanner, nil).ChunkUploadStatus(ctx, state.UploadID)
	if err != nil || retry.Status != chunkUploadStatusFailed || retry.AttachmentID != 0 || len(scanner.scanned) != 1 || !bytes.Equal(scanner.scanned[0], content) {
		t.Fatalf("retry must reject the infected final file: %+v err=%v scans=%d", retry, err, len(scanner.scanned))
	}
	// 已有成品由上传补偿队列清理，不能直接删除可能已被另一个合并任务登记的文件。
	if err := service.ProcessDeleteQueue(ctx); err != nil {
		t.Fatal(err)
	}
	if count, err := countAttachments(ctx, tenantID, row.AttachmentId); err != nil || count != 0 || fileExists(locator.Path) {
		t.Fatalf("rejected retry left a file or attachment, count=%d err=%v", count, err)
	}
}

type panickingScanner struct{}

func (panickingScanner) Timeout() time.Duration { return time.Second }

func (panickingScanner) Scan(context.Context, io.Reader, int64) (antivirus.Verdict, error) {
	panic("scanner crashed")
}

// 合并中途意外中止（panic）时心跳停止，记录改回上传中并给出原因，可以重试，不会一直停在合并中。
func TestChunkMergePanicLeavesRetryableRecordPostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	ctx := chunkTestContext(tenantId, userId)
	service := chunkTestService(panickingScanner{}, nil)
	content := chunkTestFile()
	state, err := service.StartChunkUpload(ctx, chunkStartInput("panic.txt", content))
	if err != nil {
		t.Fatal(err)
	}
	uploadChunks(t, ctx, service, state.UploadID, content, 0, 1, 2)
	if _, err := service.CompleteChunkUpload(ctx, state.UploadID); err != nil {
		t.Fatal(err)
	}
	retry, err := service.ChunkUploadStatus(ctx, state.UploadID)
	if err != nil || retry.Status != chunkUploadStatusUploading || retry.Error != "合并文件时出错，请重试" {
		t.Fatalf("a crashed merge must become retryable, got %+v err=%v", retry, err)
	}
}
