package attachment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemconfig "vogo/internal/service/system/config"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/snowflake"
)

// 大文件分片上传与断点续传（文件管理页）。
//
// 浏览器把文件按 consts.AttachmentChunkBytes 切片，先传第 0 片再并发传其余分片。服务器为每个文件保存一条续传记录
// （sys_attachment_chunk_upload）和已收到的分片（sys_attachment_chunk_part），分片存放在：
//   - 本地存储：存储根目录/<租户>/.chunks/<续传记录 ID>/<序号>.part，合并时按序拼接、扫描后写成最终文件；
//   - S3、MinIO、OSS：对象存储自带的分片上传，收到第 0 片时按识别出的类型开始，合并时由桶拼成最终对象，再读回扫描。
//
// 合并在后台执行，浏览器轮询状态；合并的服务器定时更新心跳，心跳过期视为中断，查询状态时重新合并。
// 超过 attachmentChunkIdleExpiry 没有新分片的记录由每小时的运维清理任务删除（连同分片）。

const (
	chunkUploadStatusUploading = "uploading"
	chunkUploadStatusMerging   = "merging"
	chunkUploadStatusDone      = "done"
	chunkUploadStatusFailed    = "failed"

	// attachmentChunkMaxCount 是对象存储分片上传的分片数上限。
	attachmentChunkMaxCount = 10000
	// attachmentChunkIdleExpiry 是续传记录在最后一次收到分片后保留的时间：1 Mbps 连续传 5 GB 约 11.4 小时，
	// 每收到一片重新计时；晚上中断、第二天继续不用重传。
	attachmentChunkIdleExpiry = 24 * time.Hour
	// attachmentChunkMergeStaleAfter：超过 2 分钟没有更新心跳（见 attachmentChunkHeartbeatInterval）视为合并中断
	// （服务器重启），查询状态时由收到查询的服务器重新合并。
	attachmentChunkMergeStaleAfter = 2 * time.Minute
	// attachmentChunkMaxActivePerUser 是每个用户同时未完成（上传中、合并中）的大文件数，限制占用的临时空间。
	attachmentChunkMaxActivePerUser = 20
	// attachmentChunkDirName 是本地存储里放分片的目录，在租户目录下，与按日期命名的附件目录区分。
	attachmentChunkDirName = ".chunks"
	// attachmentChunkCleanupBatch 是清理任务每个租户每次处理的过期记录数。
	attachmentChunkCleanupBatch = 100
)

// attachmentChunkHeartbeatInterval 是合并的服务器更新心跳的间隔（30 秒），要远小于 attachmentChunkMergeStaleAfter。
// 用变量保存，测试调短后不用等 30 秒。
var attachmentChunkHeartbeatInterval = 30 * time.Second

var chunkHeadSHA256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// StartChunkUpload 开始或继续一个大文件的分片上传。同一用户的同一文件还在上传或合并时返回原来的续传记录和已收到的分片；
// 否则按当前配置检查大小上限、后缀、病毒扫描上限和存储配额（计入本租户其他未完成的大文件），再建续传记录。
// 一次上传只有开始这次请求的一条操作日志：新建续传记录时记下日志编号并让日志保持「结果待确认」，上传结束时写入结果；
// 继续上传的请求另记一条「继续上传」。
func (s *sAttachment) StartChunkUpload(ctx context.Context, input model.AttachmentChunkStartInput) (*model.AttachmentChunkState, error) {
	current := bizctx.Current(ctx)
	tenantId, userId := current.TenantID, current.UserID
	if strings.TrimSpace(tenantId) == "" || userId == 0 {
		return nil, inputerror.New(consts.CodeParamInvalid, "attachment.storage_params_invalid")
	}
	name := sanitizeUploadFilename(input.Name)
	if input.Size <= 0 || input.LastModified < 0 || !chunkHeadSHA256Pattern.MatchString(input.HeadSHA256) {
		return nil, inputerror.Invalid("upload.chunk_file_invalid")
	}
	logId, err := operlog.Reserved(ctx)
	if err != nil {
		return nil, err
	}
	key := do.SysAttachmentChunkUpload{
		TenantId: tenantId, CreatedBy: userId, FileName: name, FileSize: input.Size,
		LastModified: input.LastModified, HeadSha256: input.HeadSHA256,
	}
	if state, found, err := s.resumeChunkUpload(ctx, tenantId, key); err != nil || found {
		return state, err
	}
	if err := s.ensureUploadScannable(ctx, input.Size); err != nil {
		return nil, err
	}
	storage, err := DefaultStorageConfig(ctx)
	if err != nil {
		return nil, err
	}
	driver, err := AttachmentDriverFor(storage)
	if err != nil {
		return nil, err
	}
	attachmentId := snowflake.GenID()
	// Plan 按当前配置检查大小上限和后缀，并定下合并后文件的路径。
	_, locator, err := driver.Plan(ctx, tenantId, attachmentId, AttachmentUploadSource{Name: name, Size: input.Size, multipart: true})
	if err != nil {
		return nil, err
	}
	snapshot, err := EncodeAttachmentObjectLocator(locator)
	if err != nil {
		return nil, err
	}
	// 大小已按上传上限检查过（最大 5120 MB），这里算片数不会溢出。
	chunkCount := (input.Size + consts.AttachmentChunkBytes - 1) / consts.AttachmentChunkBytes
	if chunkCount > attachmentChunkMaxCount {
		return nil, inputerror.Invalid("upload.too_large")
	}
	uploadId := snowflake.GenID()
	row := key
	row.Id = uploadId
	row.ChunkSize = consts.AttachmentChunkBytes
	row.ChunkCount = chunkCount
	row.StorageConfigId = storage.Id
	row.AttachmentId = attachmentId
	row.Locator = snapshot
	row.Status = chunkUploadStatusUploading
	row.ActiveAt = gtime.Now()
	row.OperLogId = logId
	err = WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		if err := ensureChunkUploadCapacityTx(ctx, tx, tenantId, userId, input.Size); err != nil {
			return err
		}
		if _, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
			return err
		}
		// 开始上传就把存储标为已使用：分片已经写进这个存储，之后不能删除它或改存储位置。
		return MarkStorageConfigInUseTx(ctx, tx, storage)
	})
	if isChunkUploadDuplicate(err) {
		// 同一文件同时开始了两次（两个标签页），用先建好的那条。
		state, found, resumeErr := s.resumeChunkUpload(ctx, tenantId, key)
		if resumeErr != nil || found {
			return state, resumeErr
		}
	}
	if err != nil {
		return nil, err
	}
	operlog.Defer(ctx)
	return &model.AttachmentChunkState{
		UploadID: uploadId, ChunkSize: consts.AttachmentChunkBytes, ChunkCount: int(chunkCount),
		ReceivedChunks: []int{}, Status: chunkUploadStatusUploading,
	}, nil
}

// resumeChunkUpload 找同一用户同一文件未完成的续传记录；上传中的记录重新开始计时。
func (s *sAttachment) resumeChunkUpload(ctx context.Context, tenantId string, key do.SysAttachmentChunkUpload) (*model.AttachmentChunkState, bool, error) {
	var state *model.AttachmentChunkState
	err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var row entity.SysAttachmentChunkUpload
		if err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(key).
			WhereIn("status", []string{chunkUploadStatusUploading, chunkUploadStatusMerging}).
			LockUpdate().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == 0 {
			return nil
		}
		if row.Status == chunkUploadStatusUploading {
			if _, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
				Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: row.Id}).
				Data(do.SysAttachmentChunkUpload{ActiveAt: gtime.Now()}).Update(); err != nil {
				return err
			}
		}
		built, err := chunkUploadStateTx(ctx, tx, row)
		state = built
		return err
	})
	if err != nil || state == nil {
		return nil, false, err
	}
	operlog.ReportAction(ctx, "resume")
	return state, true, nil
}

// ensureChunkUploadCapacityTx 在建续传记录的同一事务里检查用户未完成的大文件数，以及「已用 + 本租户所有未完成大文件 + 本文件」
// 不超过存储配额。先锁住租户行（与登记附件复核配额用同一把锁），同一租户同时开始的上传依次检查，不会一起超额。
func ensureChunkUploadCapacityTx(ctx context.Context, tx gdb.TX, tenantId string, userId, size int64) error {
	tenant, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenantId}).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if tenant.IsEmpty() {
		return inputerror.Invalid("attachment.tenant_unavailable")
	}
	unfinished := []string{chunkUploadStatusUploading, chunkUploadStatusMerging}
	active, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
		Where(do.SysAttachmentChunkUpload{TenantId: tenantId, CreatedBy: userId}).WhereIn("status", unfinished).Count()
	if err != nil {
		return err
	}
	pending, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
		Where(do.SysAttachmentChunkUpload{TenantId: tenantId}).WhereIn("status", unfinished).Sum("file_size")
	if err != nil {
		return err
	}
	if active >= attachmentChunkMaxActivePerUser {
		return inputerror.Invalid("upload.chunk_too_many_active", i18n.Params{"max": attachmentChunkMaxActivePerUser})
	}
	return tenantruntime.Service().EnsureQuotaAvailable(ctx, tenantId, "max_storage", bytesToMegabytes(int64(pending)+size))
}

// ensureUploadScannable 在开始上传时拒绝超过病毒扫描上限的文件，不必传完才失败；扫描配置无效时同扫描一样拒绝。
func (s *sAttachment) ensureUploadScannable(ctx context.Context, size int64) error {
	config, err := systemconfig.Config().AntivirusConfig(ctx)
	if err != nil {
		g.Log().Errorf(ctx, "上传文件病毒扫描配置无效，已拒绝上传 error=%s", safelog.DiagnosticError(err))
		return errUploadScanUnavailable
	}
	if config.Enabled && size > config.MaxBytes {
		return errUploadScanTooLarge
	}
	return nil
}

func isChunkUploadDuplicate(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "uk_sys_attachment_chunk_upload_active_file"
}

// UploadChunk 收下一片：核对续传记录属于本人且还在上传、序号和大小正确；第 0 片还核对哈希并识别文件类型。
// 分片写进存储后再登记为已收到，重复上传同一片时覆盖。
func (s *sAttachment) UploadChunk(ctx context.Context, input model.AttachmentChunkInput) error {
	current := bizctx.Current(ctx)
	tenantId, userId := current.TenantID, current.UserID
	if input.File == nil {
		return inputerror.New(consts.CodeParamMissing, "upload.file_required")
	}
	row, err := loadOwnChunkUpload(ctx, tenantId, userId, input.UploadID)
	if err != nil {
		return err
	}
	if row.Status != chunkUploadStatusUploading {
		return inputerror.Invalid("upload.chunk_upload_closed")
	}
	expected, err := expectedChunkSize(row, input.Index)
	if err != nil {
		return err
	}
	if input.File.Size != expected {
		return inputerror.Invalid("upload.size_mismatch")
	}
	chunk, err := openChunk(input.File, expected)
	if err != nil {
		return err
	}
	defer chunk.file.Close()
	mimeType := ""
	if input.Index == 0 {
		if chunk.sha256 != row.HeadSha256 {
			return inputerror.Invalid("upload.chunk_head_mismatch")
		}
		head := make([]byte, min(expected, attachmentSniffBytes))
		if _, err := chunk.file.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
			return inputerror.Wrap(err, "attachment.upload_open_failed")
		}
		if mimeType, err = detectAttachmentContent(row.FileName, head); err != nil {
			return err
		}
	}
	locator, err := chunkUploadLocator(row)
	if err != nil {
		return err
	}
	stored, err := s.storeChunk(ctx, row, locator, input.Index, chunk, mimeType)
	if err != nil {
		return err
	}
	if err := recordChunkPart(ctx, tenantId, row.Id, input.Index, expected, stored, mimeType); err != nil {
		// 续传记录已被取消或开始合并：这一片作废，只删本次写的临时文件，不碰已登记的分片。
		stored.discard()
		return err
	}
	return nil
}

// storedChunk 是写进存储、还没登记的一片。对象存储已上传完（commit 为空）；本地存储写在临时文件里，
// 登记时在锁住续传记录、确认仍在上传中之后才改名成正式分片，迟到的重复请求不会覆盖或删掉已登记的分片。
type storedChunk struct {
	etag    string
	commit  func() error
	discard func()
}

// storeChunk 把一片写进存储：对象存储直接上传这一片，本地存储先写临时文件。
func (s *sAttachment) storeChunk(ctx context.Context, row entity.SysAttachmentChunkUpload, locator AttachmentObjectLocator, index int, chunk receivedChunk, mimeType string) (storedChunk, error) {
	if _, err := chunk.file.Seek(0, io.SeekStart); err != nil {
		return storedChunk{}, inputerror.Wrap(err, "attachment.upload_open_failed")
	}
	if strings.EqualFold(locator.Driver, "local") {
		temp, target, err := writeLocalChunk(locator, row.TenantId, row.Id, index, chunk.file, chunk.size)
		if err != nil {
			return storedChunk{}, err
		}
		return storedChunk{
			commit: func() error {
				if err := os.Rename(temp, target); err != nil {
					return inputerror.Wrap(err, "attachment.local_save_failed")
				}
				return nil
			},
			// 续传记录已取消时分片目录也已删除：删掉临时文件后目录为空就一并删掉。
			discard: func() {
				_ = os.Remove(temp)
				_ = os.Remove(filepath.Dir(temp))
			},
		}, nil
	}
	uploadID := row.RemoteUploadId
	if uploadID == "" {
		if index != 0 {
			return storedChunk{}, inputerror.Invalid("upload.chunk_first_required")
		}
		var err error
		if uploadID, err = s.startRemoteChunkUpload(ctx, row, locator, mimeType); err != nil {
			return storedChunk{}, err
		}
	}
	store, err := s.objectStore(ctx, locator)
	if err != nil {
		return storedChunk{}, err
	}
	// 从片头开始读（核对哈希时已读到末尾）；分片编号从 1 开始。
	etag, err := store.UploadPart(ctx, locator.Path, uploadID, index+1, io.NewSectionReader(chunk.file, 0, chunk.size), chunk.size)
	if err != nil {
		return storedChunk{}, ObjectStorageError("storage.multipart_part_rejected", err)
	}
	return storedChunk{etag: etag, discard: func() {}}, nil
}

// startRemoteChunkUpload 收到第 0 片时按识别出的类型在对象存储开始分片上传。开始请求在事务外发出，
// 再以「还没有 UploadId」为条件登记；两个请求同时开始时，晚登记的一方放弃自己开始的上传，改用已登记的那个。
func (s *sAttachment) startRemoteChunkUpload(ctx context.Context, row entity.SysAttachmentChunkUpload, locator AttachmentObjectLocator, mimeType string) (string, error) {
	store, err := s.objectStore(ctx, locator)
	if err != nil {
		return "", err
	}
	uploadID, err := store.CreateMultipart(ctx, locator.Path, attachmentServedContentType(mimeType))
	if err != nil {
		return "", ObjectStorageError("storage.multipart_create_rejected", err)
	}
	var stored string
	err = WithAttachmentTenantTransaction(ctx, row.TenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkUpload{TenantId: row.TenantId, Id: row.Id, Status: chunkUploadStatusUploading, RemoteUploadId: ""}).
			Data(do.SysAttachmentChunkUpload{RemoteUploadId: uploadID, MimeType: mimeType}).Update()
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected == 1 {
			stored = uploadID
			return err
		}
		value, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkUpload{TenantId: row.TenantId, Id: row.Id, Status: chunkUploadStatusUploading}).
			Fields("remote_upload_id").Value()
		if err != nil {
			return err
		}
		stored = value.String()
		return nil
	})
	if err != nil || stored != uploadID {
		if abortErr := store.AbortMultipart(ctx, locator.Path, uploadID); abortErr != nil {
			g.Log().Warningf(ctx, "放弃多余的对象存储分片上传失败 error=%s", safelog.DiagnosticError(abortErr))
		}
	}
	if err != nil {
		return "", err
	}
	if stored == "" {
		return "", inputerror.Invalid("upload.chunk_upload_closed")
	}
	return stored, nil
}

// recordChunkPart 锁住续传记录确认仍在上传中，再把这一片转成正式分片、登记为已收到并重新开始计时；不在上传中时拒绝。
func recordChunkPart(ctx context.Context, tenantId string, uploadId int64, index int, size int64, stored storedChunk, mimeType string) error {
	return WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		value, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: uploadId, Status: chunkUploadStatusUploading}).
			Fields("id").LockUpdate().Value()
		if err != nil {
			return err
		}
		if value.IsEmpty() {
			return inputerror.Invalid("upload.chunk_upload_closed")
		}
		if stored.commit != nil {
			if err := stored.commit(); err != nil {
				return err
			}
		}
		if _, err := dao.SysAttachmentChunkPart.Ctx(ctx).TX(tx).
			Data(do.SysAttachmentChunkPart{Id: snowflake.GenID(), TenantId: tenantId, UploadId: uploadId, ChunkIndex: index, Size: size, Etag: stored.etag}).
			OnConflict("tenant_id", "upload_id", "chunk_index").OnDuplicate("size", "etag", "updated_at").Save(); err != nil {
			return err
		}
		touched := do.SysAttachmentChunkUpload{ActiveAt: gtime.Now()}
		if mimeType != "" {
			touched.MimeType = mimeType
		}
		_, err = dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: uploadId}).Data(touched).Update()
		return err
	})
}

// ChunkUploadStatus 返回续传记录的状态；合并中但心跳已过期时由本服务器接手重新合并。
func (s *sAttachment) ChunkUploadStatus(ctx context.Context, uploadId int64) (*model.AttachmentChunkState, error) {
	current := bizctx.Current(ctx)
	row, err := loadOwnChunkUpload(ctx, current.TenantID, current.UserID, uploadId)
	if err != nil {
		return nil, err
	}
	if row.Status == chunkUploadStatusMerging {
		token, err := claimStaleChunkMerge(ctx, row)
		if err != nil {
			return nil, err
		}
		if token != 0 {
			s.launchChunkMerge(ctx, row.TenantId, row.Id, token)
		}
	}
	return loadChunkUploadState(ctx, current.TenantID, current.UserID, uploadId)
}

// CancelChunkUpload 取消上传：放弃对象存储里的分片上传或删除本地分片，再删除续传记录。合并中不能取消；
// 已完成的记录只删记录，附件保留。
func (s *sAttachment) CancelChunkUpload(ctx context.Context, uploadId int64) error {
	current := bizctx.Current(ctx)
	row, err := loadOwnChunkUpload(ctx, current.TenantID, current.UserID, uploadId)
	if err != nil {
		return err
	}
	if row.Status == chunkUploadStatusMerging && !chunkMergeStale(row, time.Now()) {
		return inputerror.Invalid("upload.chunk_merging")
	}
	removed, err := s.removeChunkUpload(ctx, row, i18n.M("upload.chunk_cancelled"), nil)
	if err != nil {
		return err
	}
	if !removed {
		return inputerror.Invalid("upload.chunk_upload_closed")
	}
	return nil
}

// removeChunkUpload 先以「状态（及 idleBefore 时最后活动时间）没变」为条件把记录标为失败，阻止并发的上传和合并，
// 再清理存储里的分片，最后删除记录和分片登记。存储清理失败时保留失败的记录，由清理任务过期后重试。
// 条件不满足（记录刚被继续、合并或删除）时返回 false。
func (s *sAttachment) removeChunkUpload(ctx context.Context, row entity.SysAttachmentChunkUpload, reason i18n.Message, idleBefore *gtime.Time) (bool, error) {
	if row.Status != chunkUploadStatusDone {
		where := do.SysAttachmentChunkUpload{TenantId: row.TenantId, Id: row.Id, Status: row.Status}
		claimed := false
		err := WithAttachmentTenantTransaction(ctx, row.TenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
			query := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(where)
			if idleBefore != nil {
				query = query.WhereLT("active_at", idleBefore)
			}
			if row.Status == chunkUploadStatusMerging {
				query = query.WhereLT("heartbeat_at", gtime.Now().Add(-attachmentChunkMergeStaleAfter))
			}
			data := do.SysAttachmentChunkUpload{Status: chunkUploadStatusFailed}
			if row.Status != chunkUploadStatusFailed {
				data.Error, data.TextParams = reason.Key, i18n.ParamsJSON(reason.Params)
			}
			result, err := query.Data(data).Update()
			if err != nil {
				return err
			}
			affected, err := result.RowsAffected()
			if err != nil || affected != 1 {
				return err
			}
			claimed = true
			if row.Status == chunkUploadStatusFailed {
				return nil
			}
			return finishChunkUploadLogTx(ctx, tx, row, &reason)
		})
		if err != nil || !claimed {
			return false, err
		}
		if err := s.discardChunkUploadStorage(ctx, row); err != nil {
			return false, err
		}
	}
	err := WithAttachmentTenantTransaction(ctx, row.TenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.SysAttachmentChunkPart.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkPart{TenantId: row.TenantId, UploadId: row.Id}).Delete(); err != nil {
			return err
		}
		_, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkUpload{TenantId: row.TenantId, Id: row.Id}).Delete()
		return err
	})
	return err == nil, err
}

// finishChunkUploadLogTx 在续传记录改为最终状态的同一事务里，把结果写进开始上传时那条操作日志：
// failure 为 nil 表示已登记成附件，否则是失败原因（合并失败、取消、过期）。
func finishChunkUploadLogTx(ctx context.Context, tx gdb.TX, row entity.SysAttachmentChunkUpload, failure *i18n.Message) error {
	outcome := operlog.Outcome{Succeeded: true, Result: map[string]any{
		"status": chunkUploadStatusDone, "attachmentId": strconv.FormatInt(row.AttachmentId, 10),
	}}
	if failure != nil {
		outcome = operlog.Outcome{Result: map[string]any{
			"status": chunkUploadStatusFailed, "error": i18n.Render(ctx, *failure),
		}}
	}
	return operlog.FinishTx(ctx, tx, row.TenantId, row.OperLogId, outcome)
}

// discardChunkUploadStorage 清理一条没有登记成附件的续传记录占用的存储，可重复调用：删除本地分片目录或放弃对象存储的分片上传；
// 合并时登记过上传补偿记录的，交给补偿流程删除可能已写成的最终文件（只处理仍是上传中的补偿记录，不会删到已登记的附件）。
func (s *sAttachment) discardChunkUploadStorage(ctx context.Context, row entity.SysAttachmentChunkUpload) error {
	locator, err := chunkUploadLocator(row)
	if err != nil {
		return err
	}
	if strings.EqualFold(locator.Driver, "local") {
		dir, err := localChunkDir(locator, row.TenantId, row.Id)
		if err != nil {
			return err
		}
		if err := os.RemoveAll(dir); err != nil {
			return inputerror.Wrap(err, "attachment.local_delete_failed")
		}
	} else if row.RemoteUploadId != "" {
		store, err := s.objectStore(ctx, locator)
		if err != nil {
			return err
		}
		if err := store.AbortMultipart(ctx, locator.Path, row.RemoteUploadId); err != nil {
			return ObjectStorageError("storage.multipart_abort_rejected", err)
		}
	}
	if row.QueueId == 0 {
		return nil
	}
	return WithAttachmentTenantTransaction(ctx, row.TenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentDeleteQueue{Id: row.QueueId, TenantId: row.TenantId, Status: attachmentQueueStatusProvisioning}).
			Data(do.SysAttachmentDeleteQueue{Status: attachmentQueueStatusPending, QueuedAt: gtime.Now()}).Update()
		return err
	})
}

func loadOwnChunkUpload(ctx context.Context, tenantId string, userId, uploadId int64) (entity.SysAttachmentChunkUpload, error) {
	var row entity.SysAttachmentChunkUpload
	if strings.TrimSpace(tenantId) == "" || userId == 0 || uploadId <= 0 {
		return row, inputerror.Invalid("upload.chunk_upload_not_found")
	}
	err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		return dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: uploadId, CreatedBy: userId}).Scan(&row)
	})
	if err != nil && !pgmodel.IsNoRows(err) {
		return row, err
	}
	// 别人的续传记录与不存在的记录返回同样的提示。
	if row.Id == 0 {
		return row, inputerror.Invalid("upload.chunk_upload_not_found")
	}
	return row, nil
}

func loadChunkUploadState(ctx context.Context, tenantId string, userId, uploadId int64) (*model.AttachmentChunkState, error) {
	var state *model.AttachmentChunkState
	err := WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var row entity.SysAttachmentChunkUpload
		if err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkUpload{TenantId: tenantId, Id: uploadId, CreatedBy: userId}).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == 0 {
			return inputerror.Invalid("upload.chunk_upload_not_found")
		}
		built, err := chunkUploadStateTx(ctx, tx, row)
		state = built
		return err
	})
	return state, err
}

// chunkUploadStateTx 组装返回给浏览器的状态：上传中列出已收到的分片序号，完成给出附件 ID，有失败原因时按请求语言给出。
func chunkUploadStateTx(ctx context.Context, tx gdb.TX, row entity.SysAttachmentChunkUpload) (*model.AttachmentChunkState, error) {
	state := &model.AttachmentChunkState{
		UploadID: row.Id, ChunkSize: int64(row.ChunkSize), ChunkCount: row.ChunkCount,
		ReceivedChunks: []int{}, Status: row.Status,
	}
	if row.Status == chunkUploadStatusUploading {
		indexes, err := dao.SysAttachmentChunkPart.Ctx(ctx).TX(tx).
			Where(do.SysAttachmentChunkPart{TenantId: row.TenantId, UploadId: row.Id}).
			Fields("chunk_index").Order("chunk_index ASC").Array()
		if err != nil {
			return nil, err
		}
		for _, index := range indexes {
			state.ReceivedChunks = append(state.ReceivedChunks, index.Int())
		}
	}
	if row.Status == chunkUploadStatusDone {
		state.AttachmentID = row.AttachmentId
	}
	if row.Error != "" {
		state.Error = i18n.Stored(ctx, row.Error, StorageMigrationTextParams(row.TextParams))
	}
	return state, nil
}

// expectedChunkSize 返回第 index 片应有的大小：除最后一片外都是 chunk_size。
func expectedChunkSize(row entity.SysAttachmentChunkUpload, index int) (int64, error) {
	if index < 0 || index >= row.ChunkCount {
		return 0, inputerror.Invalid("upload.chunk_index_invalid")
	}
	if index < row.ChunkCount-1 {
		return int64(row.ChunkSize), nil
	}
	return row.FileSize - int64(row.ChunkSize)*int64(row.ChunkCount-1), nil
}

// receivedChunk 是收到的一片：打开的上传文件（可以重新从头读）、大小和内容的 SHA-256。
type receivedChunk struct {
	file   multipart.File
	size   int64
	sha256 string
}

// openChunk 打开收到的一片，边读边算 SHA-256 并核对实际大小，不把整片读进内存；调用方负责关闭文件。
func openChunk(file *multipart.FileHeader, size int64) (receivedChunk, error) {
	opened, err := file.Open()
	if err != nil {
		return receivedChunk{}, inputerror.Wrap(err, "attachment.upload_open_failed")
	}
	hasher := sha256.New()
	read, err := io.Copy(hasher, io.LimitReader(opened, size+1))
	if err != nil {
		_ = opened.Close()
		return receivedChunk{}, inputerror.Wrap(err, "attachment.upload_open_failed")
	}
	if read != size {
		_ = opened.Close()
		return receivedChunk{}, inputerror.Invalid("upload.size_mismatch")
	}
	return receivedChunk{file: opened, size: size, sha256: hex.EncodeToString(hasher.Sum(nil))}, nil
}

func chunkUploadLocator(row entity.SysAttachmentChunkUpload) (AttachmentObjectLocator, error) {
	locator, err := decodeAttachmentObjectLocator(strings.TrimSpace(row.Locator))
	if err != nil {
		return AttachmentObjectLocator{}, inputerror.Wrap(err, "attachment.locator_corrupted")
	}
	if err := validateAttachmentObjectLocator(locator); err != nil {
		return AttachmentObjectLocator{}, err
	}
	// 只处理本租户的文件：对象键和本地路径都在租户自己的目录下，不碰别的租户的分片和文件。
	if strings.EqualFold(locator.Driver, "local") {
		if _, err := resolveLocalAttachmentDownloadPathForDelete(locator.Path, locator.LocalRoot, row.TenantId); err != nil {
			return AttachmentObjectLocator{}, err
		}
	} else if err := ensureTenantObjectKey(locator.Path, row.TenantId); err != nil {
		return AttachmentObjectLocator{}, err
	}
	return locator, nil
}

// localChunkDir 返回续传记录的本地分片目录：存储根目录/<租户>/.chunks/<续传记录 ID>。
func localChunkDir(locator AttachmentObjectLocator, tenantId string, uploadId int64) (string, error) {
	if err := validateAttachmentTenantSegment(tenantId); err != nil {
		return "", err
	}
	root, err := CanonicalAttachmentPath(locator.LocalRoot)
	if err != nil {
		return "", err
	}
	if filepath.Dir(root) == root {
		return "", inputerror.Invalid("storage.local_root_forbidden")
	}
	return filepath.Join(root, tenantId, attachmentChunkDirName, strconv.FormatInt(uploadId, 10)), nil
}

func localChunkPath(dir string, index int) string {
	return filepath.Join(dir, strconv.Itoa(index)+".part")
}

// writeLocalChunk 把一片写进分片目录下的临时文件，返回临时文件和正式分片的路径；登记时再改名，
// 同一片重复上传时整体替换，不会留下写了一半的分片。
func writeLocalChunk(locator AttachmentObjectLocator, tenantId string, uploadId int64, index int, data io.Reader, size int64) (temp, target string, err error) {
	dir, err := localChunkDir(locator, tenantId, uploadId)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", "", inputerror.Wrap(err, "attachment.local_dir_create_failed")
	}
	file, err := os.CreateTemp(dir, strconv.Itoa(index)+".part.*.tmp")
	if err != nil {
		return "", "", inputerror.Wrap(err, "attachment.local_create_failed")
	}
	tempPath := file.Name()
	written, writeErr := io.Copy(file, io.LimitReader(data, size+1))
	if writeErr == nil && written != size {
		writeErr = inputerror.Invalid("upload.size_mismatch")
	}
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		_ = os.Remove(tempPath)
		return "", "", inputerror.Wrap(err, "attachment.local_save_failed")
	}
	return tempPath, localChunkPath(dir, index), nil
}
