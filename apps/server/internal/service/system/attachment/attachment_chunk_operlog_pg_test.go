package attachment

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/antivirus"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

// auditedChunkRequest 模拟一次经过操作日志中间件的开始上传请求：执行前写下「结果待确认」的日志，
// 返回带记录器的上下文、记录器和日志编号。
func auditedChunkRequest(t *testing.T, tenantId string, userId int64) (context.Context, *operlog.Recorder, int64) {
	t.Helper()
	logId := snowflake.GenID()
	err := WithAttachmentTenantTransaction(context.Background(), tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{
			Id: logId, TenantId: tenantId, UserId: userId, Status: 3, Method: http.MethodPost, Url: "/admin/attachment/chunk/begin",
		}).Insert()
		return err
	})
	if err != nil {
		t.Fatalf("reserve operation log: %v", err)
	}
	ctx, recorder := operlog.WithRecorder(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantId, UserID: userId, Language: "zh-CN"}), logId)
	return ctx, recorder, logId
}

func loadChunkAuditLog(t *testing.T, tenantId string, logId int64) entity.SysLog {
	t.Helper()
	var row entity.SysLog
	err := WithAttachmentTenantTransaction(context.Background(), tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		return dao.SysLog.Ctx(ctx).TX(tx).Where(do.SysLog{TenantId: tenantId, Id: logId}).Scan(&row)
	})
	if err != nil {
		t.Fatalf("load operation log: %v", err)
	}
	return row
}

func assertChunkAuditLog(t *testing.T, row entity.SysLog, status int, result string) {
	t.Helper()
	finished := row.FinishedAt != nil
	if row.Status != status || finished != (status != 3) || !strings.Contains(row.ResponseBody, result) {
		t.Fatalf("operation log status=%d finished=%v body=%q, want status %d with %q", row.Status, finished, row.ResponseBody, status, result)
	}
}

// 一次大文件上传只有开始上传那一条操作日志：传分片和合并期间保持「结果待确认」，登记成附件后写入成功和附件编号。
// 重新选中同一文件是用户又操作了一次，另记一条「继续上传」，不改变上传那一条。
func TestChunkUploadKeepsOneOperationLogUntilMergedPostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	service := chunkTestService(nil, nil)
	content := chunkTestFile()
	input := chunkStartInput("audited.txt", content)

	beginCtx, beginRecorder, logId := auditedChunkRequest(t, tenantId, userId)
	state, err := service.StartChunkUpload(beginCtx, input)
	if err != nil {
		t.Fatal(err)
	}
	if !beginRecorder.Deferred() || loadChunkRow(t, tenantId, state.UploadID).OperLogId != logId {
		t.Fatalf("a new upload must keep its own log pending, deferred=%v", beginRecorder.Deferred())
	}
	ctx := chunkTestContext(tenantId, userId)
	uploadChunks(t, ctx, service, state.UploadID, content, 0)

	resumeCtx, resumeRecorder, _ := auditedChunkRequest(t, tenantId, userId)
	if _, err := service.StartChunkUpload(resumeCtx, input); err != nil {
		t.Fatal(err)
	}
	// 继续上传只改日志标题，不算对象变更（带变更的日志不能手动删除）。
	if resumeRecorder.Deferred() || resumeRecorder.Action() != "resume" || len(resumeRecorder.Changes()) != 0 {
		t.Fatalf("resuming must be logged as its own action, deferred=%v action=%q changes=%+v", resumeRecorder.Deferred(), resumeRecorder.Action(), resumeRecorder.Changes())
	}
	if loadChunkRow(t, tenantId, state.UploadID).OperLogId != logId {
		t.Fatal("resuming must not replace the log of the upload")
	}

	uploadChunks(t, ctx, service, state.UploadID, content, 1, 2)
	assertChunkAuditLog(t, loadChunkAuditLog(t, tenantId, logId), 3, "")
	if _, err := service.CompleteChunkUpload(ctx, state.UploadID); err != nil {
		t.Fatal(err)
	}
	done, err := service.ChunkUploadStatus(ctx, state.UploadID)
	if err != nil || done.Status != chunkUploadStatusDone {
		t.Fatalf("merge must finish, got %+v err=%v", done, err)
	}
	assertChunkAuditLog(t, loadChunkAuditLog(t, tenantId, logId), 1, `"attachmentId":"`+strconv.FormatInt(done.AttachmentID, 10)+`"`)
}

// 上传没有完成时，开始上传那条日志在上传结束时记失败和原因：检出病毒、用户取消、超过 24 小时没有继续。
// 扫描服务暂时不可用时上传还能继续，日志保持「结果待确认」。
func TestChunkUploadOperationLogRecordsWhyTheUploadEndedPostgres(t *testing.T) {
	tenantId, userId := chunkTestTenant(t)
	ctx := chunkTestContext(tenantId, userId)
	content := chunkTestFile()
	start := func(service *sAttachment, name string) (int64, int64) {
		t.Helper()
		beginCtx, _, logId := auditedChunkRequest(t, tenantId, userId)
		state, err := service.StartChunkUpload(beginCtx, chunkStartInput(name, content))
		if err != nil {
			t.Fatal(err)
		}
		return state.UploadID, logId
	}

	unavailable := chunkTestService(nil, errors.New("clamd 未配置"))
	retryId, retryLog := start(unavailable, "retry.txt")
	uploadChunks(t, ctx, unavailable, retryId, content, 0, 1, 2)
	if _, err := unavailable.CompleteChunkUpload(ctx, retryId); err != nil {
		t.Fatal(err)
	}
	assertChunkAuditLog(t, loadChunkAuditLog(t, tenantId, retryLog), 3, "")

	infected := chunkTestService(&fakeUploadScanner{verdict: antivirus.Verdict{Infected: true, Signature: "Test.Signature"}}, nil)
	badId, badLog := start(infected, "infected.txt")
	uploadChunks(t, ctx, infected, badId, content, 0, 1, 2)
	if _, err := infected.CompleteChunkUpload(ctx, badId); err != nil {
		t.Fatal(err)
	}
	assertChunkAuditLog(t, loadChunkAuditLog(t, tenantId, badLog), 2, "文件包含病毒或恶意内容，已拒绝上传")

	service := chunkTestService(nil, nil)
	cancelId, cancelLog := start(service, "cancel.txt")
	if err := service.CancelChunkUpload(ctx, cancelId); err != nil {
		t.Fatal(err)
	}
	assertChunkAuditLog(t, loadChunkAuditLog(t, tenantId, cancelLog), 2, "已取消上传")

	expiredId, expiredLog := start(service, "expired.txt")
	if err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: expiredId}).
			Data(do.SysAttachmentChunkUpload{ActiveAt: gtime.New(time.Now().Add(-25 * time.Hour))}).Update()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := service.cleanupExpiredChunkUploads(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	assertChunkAuditLog(t, loadChunkAuditLog(t, tenantId, expiredLog), 2, "超过 24 小时没有继续上传，已清理")
}
