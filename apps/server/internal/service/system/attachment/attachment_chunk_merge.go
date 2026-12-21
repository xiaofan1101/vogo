package attachment

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/objectstore"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

// chunkFailureReasonMaxRunes 是写进续传记录的失败原因（第三方原文部分）的最大字数。
const chunkFailureReasonMaxRunes = 200

// errChunkPartsLost 表示已收到的分片在存储里找不到了（本地文件被删、对象存储的分片上传已不存在），只能重新上传。
var errChunkPartsLost = inputerror.Invalid("upload.chunk_parts_lost")

// CompleteChunkUpload 在分片收齐后开始合并（后台执行），立即返回合并中的状态，浏览器随后轮询状态。
// 已在合并、已完成或已失败时直接返回当前状态，重复请求没有副作用；合并心跳已过期时由本服务器接手重新合并。
func (s *Service) CompleteChunkUpload(ctx context.Context, uploadId int64) (*model.AttachmentChunkState, error) {
	current := bizctx.Current(ctx)
	row, err := loadOwnChunkUpload(ctx, current.TenantID, current.UserID, uploadId)
	if err != nil {
		return nil, err
	}
	var token int64
	switch row.Status {
	case chunkUploadStatusUploading:
		token, err = beginChunkMerge(ctx, row)
	case chunkUploadStatusMerging:
		token, err = claimStaleChunkMerge(ctx, row)
	}
	if err != nil {
		return nil, err
	}
	if token != 0 {
		s.launchChunkMerge(ctx, row.TenantId, row.Id, token)
	}
	return loadChunkUploadState(ctx, current.TenantID, current.UserID, uploadId)
}

// beginChunkMerge 在同一事务里核对分片已收齐，把记录改成合并中并发给这次合并一个编号（返回 0 表示没有开始）；缺片时报出还差几片。
func beginChunkMerge(ctx context.Context, row entity.SysAttachmentChunkUpload) (int64, error) {
	var token int64
	err := WithAttachmentTenantTransaction(ctx, row.TenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		where := do.SysAttachmentChunkUpload{TenantId: row.TenantId, Id: row.Id, Status: chunkUploadStatusUploading}
		value, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(where).Fields("id").LockUpdate().Value()
		if err != nil || value.IsEmpty() {
			return err
		}
		received, err := dao.SysAttachmentChunkPart.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkPart{TenantId: row.TenantId, UploadId: row.Id}).Count()
		if err != nil {
			return err
		}
		if received < row.ChunkCount {
			return inputerror.Invalid("upload.chunk_incomplete", i18n.Params{"missing": row.ChunkCount - received})
		}
		claimed := snowflake.GenID()
		if _, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(where).Data(do.SysAttachmentChunkUpload{
			Status: chunkUploadStatusMerging, HeartbeatAt: gtime.Now(), MergeToken: claimed, Error: "", TextParams: i18n.ParamsJSON(nil),
		}).Update(); err != nil {
			return err
		}
		token = claimed
		return nil
	})
	return token, err
}

// claimStaleChunkMerge 心跳过期时以「心跳仍是过期的」为条件接手：更新心跳并换一个合并编号，多台服务器同时查询时只有一台接手，
// 原来的合并（如果还活着）之后的心跳、登记和记录失败都因编号不符而不生效。返回 0 表示没有接手。
func claimStaleChunkMerge(ctx context.Context, row entity.SysAttachmentChunkUpload) (int64, error) {
	now := time.Now()
	if !chunkMergeStale(row, now) {
		return 0, nil
	}
	var token int64
	err := WithAttachmentTenantTransaction(ctx, row.TenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		claimed := snowflake.GenID()
		result, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkUpload{TenantId: row.TenantId, Id: row.Id, Status: chunkUploadStatusMerging}).
			WhereLT("heartbeat_at", gtime.New(now.Add(-attachmentChunkMergeStaleAfter))).
			Data(do.SysAttachmentChunkUpload{HeartbeatAt: gtime.New(now), MergeToken: claimed}).Update()
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			return err
		}
		token = claimed
		return nil
	})
	return token, err
}

func chunkMergeStale(row entity.SysAttachmentChunkUpload, now time.Time) bool {
	return row.HeartbeatAt == nil || row.HeartbeatAt.Time.Before(now.Add(-attachmentChunkMergeStaleAfter))
}

// launchChunkMerge 在请求之外合并：新上下文只带业务上下文（租户、用户、语言、trace），浏览器断开或请求结束都不会中断合并。
func (s *Service) launchChunkMerge(ctx context.Context, tenantId string, uploadId, token int64) {
	mergeCtx := bizctx.WithValues(context.Background(), bizctx.Current(ctx))
	run := s.runChunkMerge
	if run == nil {
		run = func(merge func()) { go merge() }
	}
	run(func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				g.Log().Errorf(mergeCtx, "大文件合并异常退出 uploadId=%d panic=%v", uploadId, recovered)
			}
		}()
		s.mergeChunkUpload(mergeCtx, tenantId, uploadId, token)
	})
}

// errChunkMergeCrashed 是合并过程意外中止（panic）时记下的原因；分片保留，可以重试合并。
var errChunkMergeCrashed = inputerror.Internal("upload.chunk_merge_crashed")

func (s *Service) mergeChunkUpload(ctx context.Context, tenantId string, uploadId, token int64) {
	ctx = withScanSlotWait(ctx)
	err := func() (err error) {
		stop := keepChunkMergeAlive(ctx, tenantId, uploadId, token)
		defer stop()
		// 合并意外中止时也要停掉心跳、改回可重试的状态，否则记录一直停在合并中，既不能接手也不能取消。
		defer func() {
			if recovered := recover(); recovered != nil {
				g.Log().Errorf(ctx, "大文件合并异常中止 uploadId=%d panic=%v", uploadId, recovered)
				err = errChunkMergeCrashed
			}
		}()
		return s.mergeChunkUploadOnce(ctx, tenantId, uploadId, token)
	}()
	if err != nil {
		s.failChunkMerge(ctx, tenantId, uploadId, token, err)
		return
	}
	if err := s.tenantRuntimeSvc.NotifyQuotaThreshold(ctx, tenantId, "max_storage"); err != nil {
		g.Log().Warningf(ctx, "生成存储配额通知失败 error=%s", safelog.DiagnosticError(err))
	}
}

// keepChunkMergeAlive 合并期间定时更新心跳（只更新本次合并编号的记录），返回停止函数。
func keepChunkMergeAlive(ctx context.Context, tenantId string, uploadId, token int64) func() {
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(attachmentChunkHeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
					_, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
						Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: uploadId, Status: chunkUploadStatusMerging, MergeToken: token}).
						Data(do.SysAttachmentChunkUpload{HeartbeatAt: gtime.Now()}).Update()
					return err
				})
				if err != nil {
					g.Log().Warningf(ctx, "更新大文件合并心跳失败 uploadId=%d error=%s", uploadId, safelog.DiagnosticError(err))
				}
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}

// mergeChunkUploadOnce 合并并登记附件。按合并时的配置再查一次大小上限、后缀、扫描上限和配额（上传途中管理员可能改过），
// 合并、扫描（最终文件写进存储前登记上传补偿记录，中途失败或服务器重启时由补偿流程删除可能已写成的文件），最后在一个事务里
// 登记附件、把记录改成已完成并删除分片登记。重试时沿用同一条补偿记录，对象存储已拼好的对象不再重复拼。
func (s *Service) mergeChunkUploadOnce(ctx context.Context, tenantId string, uploadId, token int64) error {
	row, parts, err := loadChunkMergeInput(ctx, tenantId, uploadId, token)
	if err != nil {
		return err
	}
	if len(parts) != row.ChunkCount {
		return errChunkPartsLost
	}
	locator, err := chunkUploadLocator(row)
	if err != nil {
		return err
	}
	storage, err := LoadStorageConfig(ctx, row.StorageConfigId)
	if err != nil {
		return err
	}
	source := AttachmentUploadSource{Name: row.FileName, Size: row.FileSize, MimeType: row.MimeType, multipart: true}
	if err := s.recheckChunkUpload(ctx, tenantId, source); err != nil {
		return err
	}
	var queueId int64
	if strings.EqualFold(locator.Driver, "local") {
		queueId, err = s.mergeLocalChunks(ctx, row, locator, source)
	} else {
		queueId, err = s.mergeRemoteChunks(ctx, row, locator, parts)
	}
	if err == nil {
		err = finalizeChunkMerge(ctx, row, queueId, storage, chunkMergedObject(row, locator, storage))
	}
	if errors.Is(err, errAttachmentUploadReclaimed) {
		// 补偿记录已被清理任务领走：领走时最终对象可能还没写成，或之前一次合并写成后服务器停了、由这次接手。
		queueReclaimedUploadCleanup(ctx, tenantId, locator)
	}
	if err != nil {
		return err
	}
	if strings.EqualFold(locator.Driver, "local") {
		if dir, err := localChunkDir(locator, tenantId, row.Id); err == nil {
			if err := os.RemoveAll(dir); err != nil {
				g.Log().Warningf(ctx, "删除已合并的本地分片失败 uploadId=%d error=%s", row.Id, safelog.DiagnosticError(err))
			}
		}
	}
	return nil
}

func (s *Service) recheckChunkUpload(ctx context.Context, tenantId string, source AttachmentUploadSource) error {
	if err := checkPlannedUploadSize(ctx, source); err != nil {
		return err
	}
	allowed, err := uploadAllowedExtensionsStrict(ctx)
	if err != nil {
		return err
	}
	if err := validateUploadExtension(source.Name, allowed); err != nil {
		return err
	}
	if err := s.ensureUploadScannable(ctx, source.Size); err != nil {
		return err
	}
	return s.tenantRuntimeSvc.EnsureQuotaAvailable(ctx, tenantId, "max_storage", bytesToMegabytes(source.Size))
}

func loadChunkMergeInput(ctx context.Context, tenantId string, uploadId, token int64) (entity.SysAttachmentChunkUpload, []entity.SysAttachmentChunkPart, error) {
	var row entity.SysAttachmentChunkUpload
	var parts []entity.SysAttachmentChunkPart
	err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: uploadId, Status: chunkUploadStatusMerging, MergeToken: token}).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == 0 {
			return inputerror.Invalid("upload.chunk_upload_closed")
		}
		return dao.SysAttachmentChunkPart.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkPart{TenantId: tenantId, UploadId: uploadId}).Order("chunk_index ASC").Scan(&parts)
	})
	if pgmodel.IsNoRows(err) {
		err = nil
	}
	return row, parts, err
}

// ensureChunkMergeQueue 第一次合并时登记上传补偿记录并记到续传记录上；重试时沿用，补偿记录已被清理任务领走（上传超过 6 小时）
// 时本次上传作废。
func ensureChunkMergeQueue(ctx context.Context, row entity.SysAttachmentChunkUpload, locator AttachmentObjectLocator) (int64, error) {
	if row.QueueId != 0 {
		var status string
		err := WithAttachmentTenantTransaction(ctx, row.TenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
			value, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
				Where(do.SysAttachmentDeleteQueue{Id: row.QueueId, TenantId: row.TenantId}).Fields("status").Value()
			status = value.String()
			return err
		})
		if err != nil {
			return 0, err
		}
		if status != attachmentQueueStatusProvisioning {
			return 0, errAttachmentUploadReclaimed
		}
		return row.QueueId, nil
	}
	snapshot, err := EncodeAttachmentObjectLocator(locator)
	if err != nil {
		return 0, err
	}
	queueId := snowflake.GenID()
	err = WithAttachmentTenantTransaction(ctx, row.TenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		if err := insertProvisioningQueueRowTx(ctx, tx, row.TenantId, queueId, locator, snapshot); err != nil {
			return err
		}
		result, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkUpload{TenantId: row.TenantId, Id: row.Id, Status: chunkUploadStatusMerging, MergeToken: row.MergeToken, QueueId: 0}).
			Data(do.SysAttachmentChunkUpload{QueueId: queueId}).Update()
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			if err == nil {
				err = inputerror.Invalid("upload.chunk_upload_closed")
			}
			return err
		}
		return nil
	})
	return queueId, err
}

// mergeLocalChunks 先扫描按序拼接的分片，通过后再登记上传补偿记录、写成最终文件（先写临时文件再改名）：检出病毒的文件
// 不留下任何记录。上次合并已写成最终文件时，按当前策略扫描实际要登记的成品。
func (s *Service) mergeLocalChunks(ctx context.Context, row entity.SysAttachmentChunkUpload, locator AttachmentObjectLocator, source AttachmentUploadSource) (int64, error) {
	if info, err := os.Stat(locator.Path); err == nil && info.Mode().IsRegular() && info.Size() == row.FileSize {
		queueID, err := ensureChunkMergeQueue(ctx, row, locator)
		if err != nil {
			return 0, err
		}
		return queueID, s.scanMergedObject(ctx, row, locator)
	}
	dir, err := localChunkDir(locator, row.TenantId, row.Id)
	if err != nil {
		return 0, err
	}
	paths := make([]string, row.ChunkCount)
	for index := range paths {
		paths[index] = localChunkPath(dir, index)
		expected, err := expectedChunkSize(row, index)
		if err != nil {
			return 0, err
		}
		if info, err := os.Stat(paths[index]); err != nil || !info.Mode().IsRegular() || info.Size() != expected {
			return 0, errChunkPartsLost
		}
	}
	source.Open = func() (io.ReadCloser, error) { return &chunkFilesReader{paths: paths}, nil }
	if err := s.scanUploadedSource(ctx, source); err != nil {
		return 0, err
	}
	queueId, err := ensureChunkMergeQueue(ctx, row, locator)
	if err != nil {
		return 0, err
	}
	// Relocating 只用于写文件：先写同目录临时文件再改名，不留下写了一半的最终文件。
	write := source
	write.Relocating = true
	return queueId, SaveAttachmentSource(write, locator.Path)
}

// mergeRemoteChunks 先登记上传补偿记录（拼好的对象在扫描前就在桶里，中途失败由补偿流程删除），再让对象存储按序拼成
// 最终对象并读回扫描。完成请求重试时对象存储里已没有这次上传，确认最终对象存在且大小正确后继续。
func (s *Service) mergeRemoteChunks(ctx context.Context, row entity.SysAttachmentChunkUpload, locator AttachmentObjectLocator, parts []entity.SysAttachmentChunkPart) (int64, error) {
	if row.RemoteUploadId == "" {
		return 0, errChunkPartsLost
	}
	store, err := s.objectStore(ctx, locator)
	if err != nil {
		return 0, err
	}
	queueId, err := ensureChunkMergeQueue(ctx, row, locator)
	if err != nil {
		return 0, err
	}
	objectParts := make([]objectstore.Part, 0, len(parts))
	for _, part := range parts {
		objectParts = append(objectParts, objectstore.Part{Number: part.ChunkIndex + 1, ETag: part.Etag})
	}
	err = store.CompleteMultipart(ctx, locator.Path, row.RemoteUploadId, objectParts)
	if errors.Is(err, objectstore.ErrUploadNotFound) {
		size, headErr := store.Head(ctx, locator.Path)
		if errors.Is(headErr, objectstore.ErrNotFound) {
			return 0, errChunkPartsLost
		}
		if headErr != nil {
			return 0, ObjectStorageError("storage.object_head_rejected", headErr)
		}
		if size != row.FileSize {
			return 0, errChunkPartsLost
		}
	} else if err != nil {
		return 0, ObjectStorageError("storage.multipart_complete_rejected", err)
	}
	return queueId, s.scanMergedObject(ctx, row, locator)
}

func (s *Service) scanMergedObject(ctx context.Context, row entity.SysAttachmentChunkUpload, locator AttachmentObjectLocator) error {
	target := AttachmentSignTarget{ID: row.AttachmentId, Name: row.FileName, Size: row.FileSize, MimeType: row.MimeType, Driver: locator.Driver, Locator: locator}
	return s.scanFile(ctx, row.FileName, row.FileSize, func(ctx context.Context) (io.ReadCloser, error) {
		stream, err := s.OpenAttachmentTarget(ctx, row.TenantId, target)
		if err != nil {
			return nil, err
		}
		return stream.Reader, nil
	})
}

func chunkMergedObject(row entity.SysAttachmentChunkUpload, locator AttachmentObjectLocator, storage StorageConfig) *StoredAttachmentObject {
	object := &StoredAttachmentObject{
		Name: row.FileName, Size: row.FileSize, Ext: strings.TrimPrefix(strings.ToLower(filepath.Ext(row.FileName)), "."),
		MimeType: row.MimeType, Driver: locator.Driver, Path: locator.Path,
	}
	if !strings.EqualFold(locator.Driver, "local") {
		object.Url = remoteAttachmentObjectURL(storage, locator.Path)
	}
	return object
}

// finalizeChunkMerge 在一个事务里登记附件（同普通上传：核对补偿记录仍是上传中、复核配额、标记存储已使用），
// 把续传记录改成已完成并删除分片登记。续传记录已不在合并中，或合并已被接手（编号不符）时整体回滚。
func finalizeChunkMerge(ctx context.Context, row entity.SysAttachmentChunkUpload, queueId int64, storage StorageConfig, object *StoredAttachmentObject) error {
	attachmentRow := newStoredAttachmentRow(row.TenantId, row.AttachmentId, row.CreatedBy, storage.Id, object, false)
	return WithAttachmentTenantTransaction(ctx, row.TenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		if err := finalizeAttachmentUploadTx(ctx, tx, row.TenantId, queueId, storage, attachmentRow, object.Size); err != nil {
			return err
		}
		result, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkUpload{TenantId: row.TenantId, Id: row.Id, Status: chunkUploadStatusMerging, MergeToken: row.MergeToken}).
			Data(do.SysAttachmentChunkUpload{Status: chunkUploadStatusDone, ActiveAt: gtime.Now(), Error: "", TextParams: i18n.ParamsJSON(nil)}).Update()
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			if err == nil {
				err = inputerror.Invalid("upload.chunk_upload_closed")
			}
			return err
		}
		if _, err := dao.SysAttachmentChunkPart.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkPart{TenantId: row.TenantId, UploadId: row.Id}).Delete(); err != nil {
			return err
		}
		return finishChunkUploadLogTx(ctx, tx, row, nil)
	})
}

// failChunkMerge 记下失败原因。文件或配置不合格（病毒、超限、类型、配额、上传超时被回收、分片丢失）时记录改成失败并清理分片和
// 可能已写成的文件；其余（存储或网络暂时不可用、扫描服务不可用）改回上传中、保留分片，浏览器可以重试合并。
// 续传记录已不在合并中，或合并已被别的服务器接手（编号不符）时不做任何事。
func (s *Service) failChunkMerge(ctx context.Context, tenantId string, uploadId, token int64, cause error) {
	g.Log().Warningf(ctx, "大文件合并失败 uploadId=%d error=%s", uploadId, safelog.DiagnosticError(cause))
	reason := safelog.PublicMessage(cause, chunkFailureReasonMaxRunes)
	permanent := chunkMergeFailurePermanent(cause)
	status := chunkUploadStatusUploading
	if permanent {
		status = chunkUploadStatusFailed
	}
	var row entity.SysAttachmentChunkUpload
	err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		where := do.SysAttachmentChunkUpload{TenantId: tenantId, Id: uploadId, Status: chunkUploadStatusMerging, MergeToken: token}
		result, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(where).Data(do.SysAttachmentChunkUpload{
			Status: status, Error: reason.Key, TextParams: i18n.ParamsJSON(reason.Params), ActiveAt: gtime.Now(),
		}).Update()
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			return err
		}
		if err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: uploadId}).Scan(&row); err != nil {
			return err
		}
		if !permanent {
			return nil
		}
		return finishChunkUploadLogTx(ctx, tx, row, &reason)
	})
	if err != nil {
		g.Log().Warningf(ctx, "记录大文件合并失败原因失败 uploadId=%d error=%s", uploadId, safelog.DiagnosticError(err))
		return
	}
	if !permanent || row.Id == 0 {
		return
	}
	if err := s.discardChunkUploadStorage(ctx, row); err != nil {
		g.Log().Warningf(ctx, "清理合并失败的大文件分片失败，过期后由清理任务重试 uploadId=%d error=%s", uploadId, safelog.DiagnosticError(err))
	}
}

// chunkMergeFailurePermanent 判断合并失败是否由文件或配置不合格造成（重试也不会成功）。
func chunkMergeFailurePermanent(err error) bool {
	switch gerror.Code(err).Code() {
	case consts.CodeParamInvalid, consts.CodeQuotaExceeded:
		return true
	default:
		return false
	}
}

// chunkFilesReader 按序读出多个分片文件，同一时间只打开一个文件。
type chunkFilesReader struct {
	// 扫描超时可能在另一个协程关闭当前分片。
	mu      sync.Mutex
	paths   []string
	next    int
	current *os.File
}

func (r *chunkFilesReader) Read(buffer []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for {
		if r.current == nil {
			if r.next >= len(r.paths) {
				return 0, io.EOF
			}
			file, err := os.Open(r.paths[r.next])
			if err != nil {
				return 0, err
			}
			r.current, r.next = file, r.next+1
		}
		n, err := r.current.Read(buffer)
		if errors.Is(err, io.EOF) {
			closeErr := r.current.Close()
			r.current = nil
			if closeErr != nil {
				return n, closeErr
			}
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

func (r *chunkFilesReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next = len(r.paths)
	if r.current == nil {
		return nil
	}
	err := r.current.Close()
	r.current = nil
	return err
}
