package storage

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemattachment "vogo/internal/service/system/attachment"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

const (
	storageMigrationRunning = "running"
	storageMigrationDone    = "done"
	storageMigrationStopped = "stopped"
	// storageMigrationBatchSize 是每次定时处理最多复制的文件数，控制单次执行时长。
	storageMigrationBatchSize = 20
	storageMigrationListLimit = 20
	// storageMigrationMaxRetries 是连续写不进目标存储的定时处理次数上限，约 5 分钟后停止迁移。
	storageMigrationMaxRetries  = 30
	storageMigrationRunningUniq = "uk_sys_storage_migration_running"
)

// storageMigrationSourceError 是读取源对象失败：文件本身有问题，跳过并计入失败数。
type storageMigrationSourceError struct{ err error }

func (e storageMigrationSourceError) Error() string { return e.err.Error() }
func (e storageMigrationSourceError) Unwrap() error { return e.err }

// storageMigrationRetryError 是写目标存储或数据库的失败，多为暂时性：本批停下、不推进进度，下次再试。
type storageMigrationRetryError struct{ err error }

func (e storageMigrationRetryError) Error() string { return e.err.Error() }
func (e storageMigrationRetryError) Unwrap() error { return e.err }

// sourceReadCloser 把读取源对象过程中的错误标为源文件错误。
type sourceReadCloser struct{ io.ReadCloser }

func (r sourceReadCloser) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		err = storageMigrationSourceError{err: err}
	}
	return n, err
}

type migratableAttachment struct {
	Id       int64  `json:"id"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type"`
	Driver   string `json:"driver"`
	Path     string `json:"path"`
}

// Usage 统计每个存储配置在全部租户下保存的文件数和大小，回收站里的文件同样占用存储。
func (s *Service) Usage(ctx context.Context) ([]model.StorageConfigUsage, error) {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return nil, err
	}
	scopes, err := tenancy.ListTenantScopes(ctx, false)
	if err != nil {
		return nil, err
	}
	totals := map[int64]*model.StorageConfigUsage{}
	for _, scope := range scopes {
		if err := addTenantStorageUsage(ctx, scope.Id, totals); err != nil {
			return nil, err
		}
	}
	result := make([]model.StorageConfigUsage, 0, len(totals))
	for _, item := range totals {
		result = append(result, *item)
	}
	slices.SortFunc(result, func(a, b model.StorageConfigUsage) int { return int(a.ConfigId - b.ConfigId) })
	return result, nil
}

func addTenantStorageUsage(ctx context.Context, tenantId string, totals map[int64]*model.StorageConfigUsage) error {
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var rows []struct {
			StorageConfigId int64 `json:"storage_config_id"`
			FileCount       int64 `json:"file_count"`
			TotalSize       int64 `json:"total_size"`
		}
		// 读附件用量（attachment 的 sys_attachment_usage），不数附件表。
		if err := dao.SysAttachmentUsage.Ctx(ctx).TX(tx).Where(do.SysAttachmentUsage{TenantId: tenantId}).
			Fields("storage_config_id, file_count, total_size").Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			item := totals[row.StorageConfigId]
			if item == nil {
				item = &model.StorageConfigUsage{ConfigId: row.StorageConfigId}
				totals[row.StorageConfigId] = item
			}
			item.FileCount += row.FileCount
			item.TotalSize += row.TotalSize
		}
		return nil
	})
}

// StartMigration 把源配置下的全部文件迁到目标配置，由定时任务分批复制。
// 源配置不能是默认配置（新上传仍会写入），目标配置必须启用并通过连通性测试。
func (s *Service) StartMigration(ctx context.Context, sourceId, targetId int64) (int64, error) {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return 0, err
	}
	if sourceId == targetId {
		return 0, inputerror.Invalid("storage.migration_target_same")
	}
	source, err := systemattachment.LoadStorageConfig(ctx, sourceId)
	if err != nil {
		return 0, err
	}
	if source.IsDefault {
		return 0, inputerror.Invalid("storage.migration_source_is_default")
	}
	target, err := systemattachment.LoadStorageConfig(ctx, targetId)
	if err != nil {
		return 0, err
	}
	if target.Status != consts.StatusEnabled {
		return 0, inputerror.Invalid("storage.migration_target_disabled")
	}
	if sameObjectStore(source, target) {
		return 0, inputerror.Invalid("storage.migration_same_location")
	}
	if err := probeStorage(ctx, target); err != nil {
		return 0, storageConnectivityError(ctx, err)
	}
	total, err := countMigratableAttachments(ctx, sourceId)
	if err != nil {
		return 0, err
	}
	if total == 0 {
		return 0, inputerror.Invalid("storage.migration_nothing")
	}
	id := snowflake.GenID()
	// 目标随迁移开始标为已使用，之后不能删除或修改存储位置。
	err = tenancy.WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		// 锁住源配置再查一次是不是默认：设默认（SetDefault）也先锁这一行、再数正在运行的迁移，
		// 两边同时操作时按锁排队，不会出现「源配置成了默认、新上传写进去，迁移却还在跑」。
		locked, err := loadStorageConfigTx(ctx, tx, sourceId)
		if err != nil {
			return err
		}
		if locked.IsDefault {
			return inputerror.Invalid("storage.migration_source_is_default")
		}
		if _, err := pgmodel.PublicTX(ctx, tx, dao.SysStorageMigration).Data(do.SysStorageMigration{
			Id: id, SourceConfigId: sourceId, TargetConfigId: targetId, Status: storageMigrationRunning,
			TotalCount: total, CreatedBy: bizctx.UserID(ctx),
		}).Insert(); err != nil {
			return err
		}
		return systemattachment.MarkStorageConfigInUseTx(ctx, tx, target)
	})
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && string(pqErr.Code) == "23505" && pqErr.Constraint == storageMigrationRunningUniq {
		return 0, inputerror.Invalid("storage.migration_running")
	}
	return id, err
}

func countMigratableAttachments(ctx context.Context, sourceId int64) (int, error) {
	scopes, err := tenancy.ListTenantScopes(ctx, false)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, scope := range scopes {
		err := tenancy.WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			count, err := migratableAttachmentsQuery(ctx, tx, scope.Id, sourceId, 0).Count()
			total += count
			return err
		})
		if err != nil {
			return 0, err
		}
	}
	return total, nil
}

// migratableAttachmentsQuery 选出源配置下可以迁移的附件。删除队列里还有未完成记录
// （待删除、处理中、失败待重试、已取消）或已请求永久删除的附件由删除流程处理，迁移不改动。
func migratableAttachmentsQuery(ctx context.Context, tx gdb.TX, tenantId string, sourceId, afterId int64) *gdb.Model {
	return dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().
		Where(do.SysAttachment{TenantId: tenantId, StorageConfigId: sourceId}).
		WhereGT("id", afterId).WhereNotIn("id", deleteQueueHeldAttachments(ctx, tx, tenantId))
}

func deleteQueueHeldAttachments(ctx context.Context, tx gdb.TX, tenantId string) *gdb.Model {
	return dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Fields("attachment_id").
		Where(do.SysAttachmentDeleteQueue{TenantId: tenantId}).
		Where("(status <> ? OR purge_requested)", systemattachment.AttachmentQueueStatusDone)
}

// sameObjectStore 判断两个配置是否把文件存在同一个位置；迁移到同一位置会覆盖或误删源对象。
func localStorageRoot(path string) string {
	if canonical, err := systemattachment.CanonicalAttachmentPath(path); err == nil {
		return canonical
	}
	return filepath.Clean(path)
}

func sameObjectStore(a, b systemattachment.StorageConfig) bool {
	if a.Driver == "local" || b.Driver == "local" {
		return a.Driver == b.Driver && localStorageRoot(a.LocalPath) == localStorageRoot(b.LocalPath)
	}
	return strings.EqualFold(strings.TrimRight(a.Endpoint, "/"), strings.TrimRight(b.Endpoint, "/")) && a.Bucket == b.Bucket
}

// Migrations 返回最近的存储迁移及其进度；进度说明存的是编码和参数，按查看人的语言渲染。
func (s *Service) Migrations(ctx context.Context) ([]model.StorageMigrationItem, error) {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return nil, err
	}
	var rows []entity.SysStorageMigration
	if err := pgmodel.Public(ctx, dao.SysStorageMigration).OrderDesc("created_at").OrderDesc("id").
		Limit(storageMigrationListLimit).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.StorageMigrationItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.StorageMigrationItem{
			Id: row.Id, SourceConfigId: row.SourceConfigId, TargetConfigId: row.TargetConfigId, Status: row.Status,
			TotalCount: row.TotalCount, MigratedCount: row.MigratedCount, FailedCount: row.FailedCount,
			LastError: i18n.Stored(ctx, row.LastError, systemattachment.StorageMigrationTextParams(row.TextParams)), CreatedAt: viewtime.Format(row.CreatedAt), FinishedAt: viewtime.Format(row.FinishedAt),
		})
	}
	return items, nil
}

// StopMigration 停止进行中的迁移；已迁移的文件保持在目标存储，未迁移的仍在源存储。
func (s *Service) StopMigration(ctx context.Context, id int64) error {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return err
	}
	result, err := pgmodel.Public(ctx, dao.SysStorageMigration).
		Where(do.SysStorageMigration{Id: id, Status: storageMigrationRunning}).
		Data(do.SysStorageMigration{Status: storageMigrationStopped, LastError: "storage.migration_stopped_by_admin", TextParams: i18n.ParamsJSON(nil), FinishedAt: gtime.Now()}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return inputerror.Invalid("storage.migration_not_running")
	}
	return nil
}

const storageMigrationLockKey = "storage-migration-batch"

// withStorageMigrationLock 同一时间只允许一个迁移批次复制文件。两个批次读到同一游标会复制同一个附件到同一目标路径，
// 后改指向失败的一方会删掉先完成一方刚迁好的对象。批次跨多个短事务并包含外部 I/O，不能用事务锁，
// 这里用一个专用连接持有会话级 advisory lock；拿不到锁说明已有批次在运行（包括租约过期后仍在复制的旧批次），本次跳过。
func withStorageMigrationLock(ctx context.Context, run func() error) error {
	db, err := g.DB().Master()
	if err != nil {
		return err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var locked bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1,0))", storageMigrationLockKey).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		g.Log().Info(ctx, "已有存储迁移批次在运行，本次跳过")
		return nil
	}
	defer func() {
		if _, err := conn.ExecContext(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(hashtextextended($1,0))", storageMigrationLockKey); err != nil {
			g.Log().Warningf(ctx, "释放存储迁移锁失败，关闭该连接 error=%s", safelog.DiagnosticError(err))
			// 会话锁随连接存在，解锁失败时丢弃这个连接，不能把仍持有锁的连接放回连接池。
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()
	return run()
}

// ProcessStorageMigrationsCron 按租户编号和附件编号顺序继续正在运行的迁移，每次最多复制一批文件。
func ProcessStorageMigrationsCron(ctx context.Context) error {
	return withStorageMigrationLock(ctx, func() error { return processRunningStorageMigration(ctx) })
}

func processRunningStorageMigration(ctx context.Context) error {
	var migration entity.SysStorageMigration
	if err := pgmodel.Public(ctx, dao.SysStorageMigration).Where(do.SysStorageMigration{Status: storageMigrationRunning}).
		Scan(&migration); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if migration.Id == 0 {
		return nil
	}
	return processStorageMigration(ctx, migration)
}

func processStorageMigration(ctx context.Context, migration entity.SysStorageMigration) error {
	target, err := systemattachment.LoadStorageConfig(ctx, migration.TargetConfigId)
	if err != nil {
		if inputerror.IsClientError(err) {
			return stopStorageMigration(ctx, migration.Id, i18n.M("storage.migration_target_missing_stopped"))
		}
		return err
	}
	if target.Status != consts.StatusEnabled {
		return stopStorageMigration(ctx, migration.Id, i18n.M("storage.migration_target_disabled_stopped"))
	}
	driver, err := systemattachment.AttachmentDriverFor(target)
	if err != nil {
		return err
	}
	scopes, err := tenancy.ListTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	// 游标按字节序比较租户编号，遍历顺序必须一致，不能依赖数据库排序规则。
	slices.SortFunc(scopes, func(a, b tenancy.ScopeInfo) int { return strings.Compare(a.Id, b.Id) })
	budget := storageMigrationBatchSize
	for _, scope := range scopes {
		if scope.Id < migration.CursorTenantId {
			continue
		}
		// 租户在维护中时这一批停在它前面：游标不越过它，解除维护后下一轮从它接着迁移。跳过它接着做后面的租户会把
		// 游标推过去，最后整个迁移标成完成，它的附件就留在了源存储。
		inMaintenance, err := tenancy.InMaintenance(ctx, scope.Id)
		if err != nil || inMaintenance {
			return err
		}
		afterId := int64(0)
		if scope.Id == migration.CursorTenantId {
			afterId = migration.CursorAttachmentId
		}
		var rows []migratableAttachment
		if err := tenancy.WithTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			return migratableAttachmentsQuery(ctx, tx, scope.Id, migration.SourceConfigId, afterId).
				Fields("id, name, size, mime_type, driver, path").OrderAsc("id").Limit(budget).Scan(&rows)
		}); err != nil {
			return err
		}
		for _, row := range rows {
			// 管理员随时可能停止迁移，每个文件前都重新确认，停止后本批剩下的文件不再复制。
			running, err := storageMigrationRunningNow(ctx, migration.Id)
			if err != nil || !running {
				return err
			}
			copyErr := relocateAttachment(ctx, scope.Id, migration.SourceConfigId, target, driver, row)
			var retry storageMigrationRetryError
			if errors.As(copyErr, &retry) {
				return pauseStorageMigration(ctx, migration, scope.Id, row.Id, retry.err)
			}
			if err := recordStorageMigrationProgress(ctx, migration.Id, scope.Id, row.Id, copyErr); err != nil {
				return err
			}
		}
		budget -= len(rows)
		if budget == 0 {
			return nil
		}
	}
	_, err = pgmodel.Public(ctx, dao.SysStorageMigration).
		Where(do.SysStorageMigration{Id: migration.Id, Status: storageMigrationRunning}).
		Data(do.SysStorageMigration{Status: storageMigrationDone, FinishedAt: gtime.Now()}).Update()
	return err
}

func storageMigrationRunningNow(ctx context.Context, id int64) (bool, error) {
	count, err := pgmodel.Public(ctx, dao.SysStorageMigration).Where(do.SysStorageMigration{Id: id, Status: storageMigrationRunning}).Count()
	return count > 0, err
}

// stopStorageMigration 停止迁移并写下原因（编码和参数），读出时按查看人的语言渲染。
func stopStorageMigration(ctx context.Context, id int64, reason i18n.Message) error {
	_, err := pgmodel.Public(ctx, dao.SysStorageMigration).
		Where(do.SysStorageMigration{Id: id, Status: storageMigrationRunning}).
		Data(do.SysStorageMigration{Status: storageMigrationStopped, LastError: reason.Key, TextParams: i18n.ParamsJSON(reason.Params), FinishedAt: gtime.Now()}).Update()
	return err
}

// storageMigrationReasonMaxRunes 是进度说明里原文（没有登记编码的报错文字）的最大字符数。
const storageMigrationReasonMaxRunes = 500

// storageMigrationFailureReason 返回写进迁移记录的失败原因：能告诉调用方的报错用它自己的编码和参数；
// 其余是内部错误（数据库、网络、存储服务的原始响应），细节只写服务端日志，原因用 fallbackKey 的通用提示。
func storageMigrationFailureReason(cause error, fallbackKey string) i18n.Message {
	if inputerror.IsClientErrorCode(gerror.Code(cause).Code()) {
		return safelog.PublicMessage(cause, storageMigrationReasonMaxRunes)
	}
	return i18n.M(fallbackKey)
}

// pauseStorageMigration 记录一次写不进目标的失败，不推进进度；连续失败达到上限时停止迁移。
func pauseStorageMigration(ctx context.Context, migration entity.SysStorageMigration, tenantId string, attachmentId int64, cause error) error {
	g.Log().Warningf(ctx, "存储迁移写入目标失败 tenant=%s attachment=%d error=%s", tenantId, attachmentId, safelog.DiagnosticError(cause))
	reason := i18n.Params{"reason": storageMigrationFailureReason(cause, "storage.migration_see_server_log")}
	if migration.ConsecutiveFailures+1 >= storageMigrationMaxRetries {
		return stopStorageMigration(ctx, migration.Id, i18n.M("storage.migration_write_failed_stopped", reason))
	}
	_, err := pgmodel.Public(ctx, dao.SysStorageMigration).
		Where(do.SysStorageMigration{Id: migration.Id, Status: storageMigrationRunning}).
		Data(do.SysStorageMigration{
			ConsecutiveFailures: gdb.Raw("consecutive_failures+1"),
			LastError:           "storage.migration_write_failed_retrying",
			TextParams:          i18n.ParamsJSON(reason),
		}).Update()
	return err
}

func recordStorageMigrationProgress(ctx context.Context, id int64, tenantId string, attachmentId int64, copyErr error) error {
	data := do.SysStorageMigration{CursorTenantId: tenantId, CursorAttachmentId: attachmentId}
	if copyErr == nil {
		data.MigratedCount = gdb.Raw("migrated_count+1")
		data.ConsecutiveFailures = 0
	} else {
		if !inputerror.IsClientErrorCode(gerror.Code(copyErr).Code()) {
			g.Log().Warningf(ctx, "存储迁移复制文件失败 tenant=%s attachment=%d error=%s", tenantId, attachmentId, safelog.DiagnosticError(copyErr))
		}
		data.FailedCount = gdb.Raw("failed_count+1")
		data.LastError = "storage.migration_attachment_failed"
		data.TextParams = i18n.ParamsJSON(i18n.Params{"id": strconv.FormatInt(attachmentId, 10),
			"reason": storageMigrationFailureReason(copyErr, "storage.migration_copy_failed_see_log")})
	}
	// 停止后的记录保持停止时的进度。
	_, err := pgmodel.Public(ctx, dao.SysStorageMigration).Where(do.SysStorageMigration{Id: id, Status: storageMigrationRunning}).Data(data).Update()
	return err
}

// relocateAttachment 把一个附件复制到目标存储，成功后附件改指向新对象并登记新的定位快照；源对象保留。
// 源文件读不到或文件已进入删除流程时返回普通错误（跳过并计入失败）；写目标存储或数据库失败时
// 返回 storageMigrationRetryError，由调用方暂停本批稍后重试。
func relocateAttachment(ctx context.Context, tenantId string, sourceId int64, target systemattachment.StorageConfig, driver systemattachment.AttachmentStorageDriver, row migratableAttachment) error {
	var current systemattachment.AttachmentSignTarget
	if err := systemattachment.WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		snapshots, err := systemattachment.AttachmentLocatorSnapshotsTx(ctx, tx, tenantId, []int64{row.Id})
		if err != nil {
			return err
		}
		locator, err := systemattachment.AttachmentLocatorFromSnapshot(snapshots[row.Id], row.Driver, row.Path)
		if err != nil {
			return err
		}
		current = systemattachment.AttachmentSignTarget{ID: row.Id, Name: row.Name, Size: row.Size, MimeType: row.MimeType, Driver: row.Driver, Locator: locator}
		return nil
	}); err != nil {
		return retryUnlessClientError(err)
	}
	source := systemattachment.AttachmentUploadSource{
		Name: row.Name, Size: row.Size, MimeType: row.MimeType, GeneratedByServer: true, Relocating: true,
		Open: func() (io.ReadCloser, error) {
			stream, err := systemattachment.Default().OpenAttachmentTarget(ctx, tenantId, current)
			if err != nil {
				return nil, storageMigrationSourceError{err: err}
			}
			return sourceReadCloser{stream.Reader}, nil
		},
	}
	object, locator, err := driver.Plan(ctx, tenantId, row.Id, source)
	if systemattachment.IsObjectExceedsSinglePut(err) {
		return storageMigrationSourceError{err: err}
	}
	if err != nil {
		return storageMigrationRetryError{err: err}
	}
	snapshot, err := systemattachment.EncodeAttachmentObjectLocator(locator)
	if err != nil {
		return storageMigrationRetryError{err: err}
	}
	// 保存失败时驱动不会留下完整对象；附件仍指向源对象。
	if err := driver.Save(ctx, object, locator, source); err != nil {
		var sourceErr storageMigrationSourceError
		if errors.As(err, &sourceErr) {
			return sourceErr
		}
		return storageMigrationRetryError{err: err}
	}
	err = systemattachment.WithAttachmentTenantTransaction(ctx, tenantId, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		return repointAttachmentTx(ctx, tx, tenantId, sourceId, target, row.Id, object, locator, snapshot)
	})
	if err != nil {
		removeRelocatedObject(ctx, tenantId, locator)
		return retryUnlessClientError(err)
	}
	return nil
}

// retryUnlessClientError 业务校验失败（快照损坏、文件已进入删除流程等）跳过该文件，其余按暂时性失败重试。
func retryUnlessClientError(err error) error {
	if inputerror.IsClientError(err) {
		return err
	}
	return storageMigrationRetryError{err: err}
}

func repointAttachmentTx(ctx context.Context, tx gdb.TX, tenantId string, sourceId int64, target systemattachment.StorageConfig, id int64, object *systemattachment.StoredAttachmentObject, locator systemattachment.AttachmentObjectLocator, snapshot string) error {
	// 复制期间可能有人请求永久删除；锁住该附件的删除队列后再核对一次。
	queue, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenantId, AttachmentId: id}).
		Fields("status, purge_requested").LockUpdate().All()
	if err != nil {
		return err
	}
	for _, row := range queue {
		if row["status"].String() != systemattachment.AttachmentQueueStatusDone || row["purge_requested"].Bool() {
			return inputerror.Invalid("storage.migration_file_deleting")
		}
	}
	result, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().
		Where(do.SysAttachment{TenantId: tenantId, Id: id, StorageConfigId: sourceId}).
		Data(do.SysAttachment{Driver: object.Driver, Path: object.Path, Url: object.Url, StorageConfigId: target.Id}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return inputerror.Invalid("storage.migration_file_changed")
	}
	if err := systemattachment.MoveAttachmentUsageTx(ctx, tx, tenantId, id, sourceId, target.Id); err != nil {
		return err
	}
	if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{
		Id: snowflake.GenID(), TenantId: tenantId, AttachmentId: id, Driver: locator.Driver, Path: locator.Path,
		Url: snapshot, Status: systemattachment.AttachmentQueueStatusDone, ProcessedAt: gtime.Now(),
	}).Insert(); err != nil {
		return err
	}
	return systemattachment.MarkStorageConfigInUseTx(ctx, tx, target)
}

// removeRelocatedObject 改指向失败时尽力删除已复制到目标存储的对象，附件仍指向源对象。
func removeRelocatedObject(ctx context.Context, tenantId string, locator systemattachment.AttachmentObjectLocator) {
	// 定时任务超时取消时仍要清理，不能沿用已取消的上下文。
	if err := systemattachment.DeleteAttachmentObjectByLocatorOutsideTransaction(context.WithoutCancel(ctx), tenantId, locator); err != nil {
		g.Log().Warningf(ctx, "存储迁移清理未完成的目标对象失败 tenant=%s error=%s", tenantId, safelog.DiagnosticError(err))
	}
}
