package backup

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/datadir"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

const (
	tenantBackupWorkers       = 2
	tenantBackupMaxAttempts   = 3
	tenantBackupLeaseDuration = 30 * time.Second
	tenantBackupHeartbeat     = 10 * time.Second
	tenantBackupJobTimeout    = 30 * time.Minute
)

var errTenantBackupLeaseLost = errors.New("备份任务租约已失效")

// tenantBackupPathUnavailableKey 是记录里保存的路径不在当前备份目录内时写进记录的失败原因。
const tenantBackupPathUnavailableKey = "backup.record_path_unavailable"

type tenantBackupAttemptResult struct {
	size    int64
	storage tenantBackupStorageResult
}

// Start resumes persisted manual jobs and tenant data exports, including
// attempts interrupted by a process restart. The database lease arbitrates
// ownership across replicas.
func (s *sTenantBackup) Start(ctx context.Context) {
	s.start.Do(func() {
		for i := 0; i < tenantBackupWorkers; i++ {
			go s.exportWorker(ctx)
		}
		for i := 0; i < tenantDataExportWorkers; i++ {
			go s.runExportWorker(ctx, s.claimDataExportJob)
		}
		go s.memberRestoreWorker(ctx)
		go s.tenantRestoreWorker(ctx)
	})
}

// exportWorker 领取并执行人工备份。
func (s *sTenantBackup) exportWorker(ctx context.Context) {
	s.runExportWorker(ctx, func(ctx context.Context) (tenantBackupExportJob, error) { return s.claimExportJob(ctx, "", "") })
}

func (s *sTenantBackup) runExportWorker(ctx context.Context, claim func(context.Context) (tenantBackupExportJob, error)) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		job, err := claim(ctx)
		if err == nil && job.id != "" {
			_, err = s.executeExportJob(ctx, job)
		}
		if err != nil && ctx.Err() == nil {
			g.Log().Errorf(ctx, "租户备份任务执行失败 backupId=%s error=%s", job.id, safelog.DiagnosticError(err))
		}
		if err == nil && job.id != "" {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func ensureBackupOutsideTransaction(ctx context.Context) error {
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return errors.New("租户备份必须在请求事务之外执行")
	}
	return nil
}

// A nonempty id is used only by synchronous pre-deletion archives. Background
// workers never execute or resume a tenant deletion.
func (s *sTenantBackup) claimExportJob(ctx context.Context, id, tenant string) (job tenantBackupExportJob, err error) {
	if err = ensureBackupOutsideTransaction(ctx); err != nil {
		return job, err
	}
	var rejected error
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if id == "" {
			if err := failExpiredBackupAttemptsTx(ctx, tx); err != nil {
				return err
			}
		}
		query := pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).
			Fields("id,tenant_id,type,status,path,driver,attempts,storage_config_id").
			WhereLT("attempts", tenantBackupMaxAttempts)
		if id != "" {
			query = query.Where(do.TenantBackupRecord{Id: id, TenantId: tenant, Type: "archive", Status: "queued"})
		} else {
			query = query.Where("type", "manual").Where("(status = 'queued' AND next_attempt_at <= NOW()) OR (status = 'running' AND lease_until <= NOW())")
		}
		var row entity.TenantBackupRecord
		if err := query.Order("next_attempt_at,created_at,id").Limit(1).LockUpdateSkipLocked().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == "" {
			if id != "" {
				return errTenantBackupLeaseLost
			}
			return nil
		}
		var err error
		job, rejected, err = startTenantBackupAttemptTx(ctx, tx, row)
		return err
	})
	if err == nil {
		err = rejected
	}
	return job, err
}

// startTenantBackupAttemptTx 为已锁定的记录开始一次新尝试：新的租约标识、递增的尝试次数和独立的文件名。
// 记录里保存的路径已不在当前备份目录内时，提交失败状态并通过 rejected 返回原因。
func startTenantBackupAttemptTx(ctx context.Context, tx gdb.TX, row entity.TenantBackupRecord) (job tenantBackupExportJob, rejected error, err error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return job, nil, err
	}
	token := hex.EncodeToString(nonce[:])
	path, err := tenantBackupAttemptPath(row.Path, row.Id, row.Attempts+1, token)
	if err == nil {
		root := datadir.Path(datadir.Backups)
		_, err = validateTenantBackupDownloadPath(root, path)
	}
	if err != nil {
		// Reject a task whose persisted path no longer fits the configured root.
		// Commit its terminal state before reporting the error, otherwise every
		// worker would repeatedly pick this same row and starve healthy jobs.
		job = tenantBackupExportJob{id: row.Id, tenantId: row.TenantId}
		rejected = inputerror.Internal(tenantBackupPathUnavailableKey)
		return job, rejected, failTenantBackupAttemptTx(tx, row, tenantBackupPathUnavailableKey)
	}
	result, err := tx.Exec(`UPDATE public.tenant_backup_record
		SET status='running', attempts=attempts+1, lease_token=?,
		    lease_until=NOW() + ? * INTERVAL '1 second', started_at=NOW(), finished_at=NULL,
		    path=?, error='', updated_at=NOW()
		WHERE id=? AND tenant_id=? AND status=? AND attempts=?`,
		token, int(tenantBackupLeaseDuration/time.Second), path, row.Id, row.TenantId, row.Status, row.Attempts)
	if err = tenantBackupChangedOne(result, err); err != nil {
		return job, nil, err
	}
	job = tenantBackupExportJob{id: row.Id, tenantId: row.TenantId, path: path, driver: row.Driver, storageConfigId: row.StorageConfigId, kind: row.Type, attempt: row.Attempts + 1, lease: token, language: i18n.Lang(row.Language)}
	return job, nil, nil
}

func failExpiredBackupAttemptsTx(ctx context.Context, tx gdb.TX) error {
	var rows []entity.TenantBackupRecord
	err := pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).Fields("id,tenant_id,type,status").
		Where("(status='running' AND lease_until<=NOW() AND (type='archive' OR attempts>=?)) OR (type='archive' AND status='queued' AND created_at < NOW() - INTERVAL '30 minutes')", tenantBackupMaxAttempts).
		Order("lease_until,id").Limit(100).LockUpdateSkipLocked().Scan(&rows)
	if err != nil {
		return err
	}
	for _, row := range rows {
		reason := "backup.record_interrupted_limit"
		if row.Type == tenantDataExportType {
			reason = "backup.data_export_interrupted_limit"
		}
		if err := failTenantBackupAttemptTx(tx, row, reason); err != nil {
			return err
		}
	}
	return nil
}

// failTenantBackupAttemptTx 把记录标记为失败；reason 是失败原因的编码，列表按查看人的语言渲染。
func failTenantBackupAttemptTx(tx gdb.TX, row entity.TenantBackupRecord, reason string) error {
	return tenantBackupChangedOne(tx.Exec(`UPDATE public.tenant_backup_record
		SET status='failed', lease_token='', lease_until=NULL, finished_at=NOW(), error=?, updated_at=NOW()
		WHERE id=? AND tenant_id=? AND status=?`, reason, row.Id, row.TenantId, row.Status))
}

func tenantBackupChangedOne(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return errTenantBackupLeaseLost
	}
	return nil
}

func (s *sTenantBackup) renewExportLease(ctx context.Context, job tenantBackupExportJob) error {
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		return tenantBackupChangedOne(tx.Exec(`UPDATE public.tenant_backup_record
			SET lease_until=NOW() + ? * INTERVAL '1 second', updated_at=NOW()
			WHERE id=? AND tenant_id=? AND status='running' AND lease_token=? AND attempts=? AND lease_until>NOW()`,
			int(tenantBackupLeaseDuration/time.Second), job.id, job.tenantId, job.lease, job.attempt))
	})
}

func (s *sTenantBackup) executeExportJob(ctx context.Context, job tenantBackupExportJob) (int64, error) {
	if err := ensureBackupOutsideTransaction(ctx); err != nil {
		return 0, err
	}
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: job.tenantId})
	workCtx, cancel := context.WithTimeout(ctx, tenantBackupJobTimeout)
	defer cancel()
	result, workErr := withTenantBackupLease(workCtx, tenantBackupHeartbeat, func(ctx context.Context) error {
		return s.renewExportLease(ctx, job)
	}, func(ctx context.Context) (tenantBackupAttemptResult, error) {
		size, err := s.writeExportArtifact(ctx, job, time.Now().UTC())
		if err != nil {
			return tenantBackupAttemptResult{size: size}, err
		}
		storage, err := syncTenantBackupObject(ctx, job.tenantId, job.path, job.storageConfigId)
		return tenantBackupAttemptResult{size: size, storage: storage}, err
	})
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer finishCancel()
	finishErr := s.finishExportJob(finishCtx, job, result, workErr)
	if finishErr != nil {
		// Leave the lease in place; its expiry makes an unacknowledged attempt
		// recoverable. Never delete an artifact after an ambiguous commit outcome.
		g.Log().Errorf(finishCtx, "租户备份任务状态收尾失败 backupId=%s attempt=%d error=%s", job.id, job.attempt, safelog.DiagnosticError(finishErr))
	}
	return result.size, joinTenantBackupErrors(workErr, finishErr)
}

// joinTenantBackupErrors 合并本次尝试和收尾（或续约）的报错。只有一个时原样返回：errors.Join 的结果只能按 Unwrap() []error 展开，
// gerror 取不到里面的错误码，同步归档（删除租户前）遇到「租户不存在」这类给人看的报错，接口也只会返回「系统内部错误」。
func joinTenantBackupErrors(first, second error) error {
	if second == nil {
		return first
	}
	if first == nil {
		return second
	}
	return errors.Join(first, second)
}

// writeExportArtifact 按记录类型生成本次尝试的文件：备份是可恢复的 JSON 快照，数据导出是剔除密钥后的 zip。
func (s *sTenantBackup) writeExportArtifact(ctx context.Context, job tenantBackupExportJob, now time.Time) (int64, error) {
	if job.kind == tenantDataExportType {
		return writeTenantDataExport(ctx, job.tenantId, job.path, now, job.language)
	}
	return s.exportToPath(ctx, job.tenantId, job.path, now)
}

func (s *sTenantBackup) finishExportJob(ctx context.Context, job tenantBackupExportJob, output tenantBackupAttemptResult, workErr error) error {
	status, text := exportJobOutcome(job, workErr)
	// 数据导出成功时从完成时间起重新计算保留期；失败的记录沿用创建时的到期时间，由清理任务删除残留文件。
	retentionDays := 0
	if job.kind == tenantDataExportType && status == "success" {
		retentionDays = dataExportRetentionDays(ctx, job.tenantId)
	}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		return tenantBackupChangedOne(tx.Exec(`UPDATE public.tenant_backup_record
			SET status=?, lease_token='', lease_until=NULL, error=?, updated_at=NOW(),
			    finished_at=CASE WHEN ? THEN NULL ELSE NOW() END,
			    next_attempt_at=CASE WHEN ? THEN NOW() + ? * INTERVAL '1 second' ELSE next_attempt_at END,
			    expires_at=CASE WHEN ? THEN NOW() + ? * INTERVAL '1 day' ELSE expires_at END,
			    path=?, size=?, driver=?, object_key=?
			WHERE id=? AND tenant_id=? AND status='running' AND lease_token=? AND attempts=? AND lease_until>NOW()`,
			status, text, status == "queued", status == "queued", job.attempt*5,
			retentionDays > 0, retentionDays,
			job.path, output.size, job.driver, output.storage.ObjectKey,
			job.id, job.tenantId, job.lease, job.attempt))
	})
}

// exportJobOutcome 决定一次尝试结束后的状态：人工备份和数据导出失败后自动重试，最多 3 次；删除前归档不重试。
// text 是写进记录的说明的编码（具体报错只记日志），列表按查看人的语言渲染。
func exportJobOutcome(job tenantBackupExportJob, workErr error) (status, text string) {
	if workErr == nil {
		return "success", ""
	}
	retry := job.kind != "archive" && job.attempt < tenantBackupMaxAttempts
	switch {
	case job.kind == tenantDataExportType && retry:
		return "queued", "backup.data_export_retrying"
	case job.kind == tenantDataExportType:
		return "failed", "backup.data_export_failed"
	case retry:
		return "queued", "backup.record_retrying"
	default:
		return "failed", "backup.record_failed"
	}
}

func withTenantBackupLease(ctx context.Context, interval time.Duration, renew func(context.Context) error, work func(context.Context) (tenantBackupAttemptResult, error)) (tenantBackupAttemptResult, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				done <- nil
				return
			case <-ticker.C:
				bounded, stop := context.WithTimeout(ctx, interval/2)
				err := renew(bounded)
				stop()
				if err != nil {
					if ctx.Err() != nil {
						done <- nil
						return
					}
					cancel()
					done <- err
					return
				}
			}
		}
	}()
	result, err := runTenantBackupWork(ctx, work)
	cancel()
	return result, joinTenantBackupErrors(err, <-done)
}

func runTenantBackupWork(ctx context.Context, work func(context.Context) (tenantBackupAttemptResult, error)) (result tenantBackupAttemptResult, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("备份执行发生内部异常")
		}
	}()
	if err = ctx.Err(); err != nil {
		return result, err
	}
	result, err = work(ctx)
	if err == nil {
		err = ctx.Err()
	}
	return result, err
}

func tenantBackupAttemptPath(base, id string, attempt int, token string) (string, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 || attempt <= 0 || len(token) != 32 {
		return "", errors.New("备份尝试标识无效")
	}
	if _, err = hex.DecodeString(token); err != nil {
		return "", errors.New("备份租约标识无效")
	}
	// 备份是 JSON 快照，数据导出是 zip：尝试文件沿用初始路径的扩展名。
	ext := ".json"
	if filepath.Ext(base) == ".zip" {
		ext = ".zip"
	}
	return filepath.Join(filepath.Dir(base), fmt.Sprintf("%s-attempt-%d-%s%s", id, attempt, token, ext)), nil
}

// Each lease owns a distinct artifact and publishes only through a fenced DB
// update. O_EXCL prevents an accidental retry from truncating any existing file.
func writeTenantBackupFile(ctx context.Context, path string, raw []byte) (size int64, err error) {
	if err = ctx.Err(); err != nil {
		return 0, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return 0, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, err
	}
	defer func() {
		closeErr := file.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(path)
		}
	}()
	n, err := file.Write(raw)
	if err != nil {
		return int64(n), err
	}
	if err = file.Sync(); err != nil {
		return int64(n), err
	}
	return int64(n), ctx.Err()
}
