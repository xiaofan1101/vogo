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
	"vogo/internal/library/resourceguard"
	"vogo/internal/library/safelog"
	"vogo/internal/model/entity"
)

const (
	tenantBackupWorkers       = 2
	tenantBackupMaxAttempts   = 3
	tenantBackupLeaseDuration = 30 * time.Second
	tenantBackupHeartbeat     = 10 * time.Second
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
func (s *TenantBackupService) Start(ctx context.Context) {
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

// exportWorker 每 2 秒处理一轮人工备份和删除前归档（ProcessExports）。
func (s *TenantBackupService) exportWorker(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		if err := s.ProcessExports(ctx); err != nil && ctx.Err() == nil {
			g.Log().Errorf(ctx, "租户备份任务执行失败 error=%s", safelog.DiagnosticError(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ProcessExports 把现在能领到的人工备份和删除前归档逐个执行完再返回：后台任务每轮调用它；不起后台任务的测试和接口巡检在发起备份、
// 删除租户后调用它。一次尝试失败时记录已按重试规则改好（等退避时间到了再领），接着做下一个，最后一起返回这一轮的失败。
func (s *TenantBackupService) ProcessExports(ctx context.Context) error {
	var failures []error
	for ctx.Err() == nil {
		if !heavyTaskAllowed(ctx) {
			break
		}
		job, err := s.claimExportJob(ctx)
		if err != nil {
			return joinTaskFailures(append(failures, err))
		}
		if job.id == "" {
			break
		}
		if _, err := s.executeExportJob(ctx, job); err != nil {
			failures = append(failures, err)
		}
	}
	return joinTaskFailures(failures)
}

func (s *TenantBackupService) runExportWorker(ctx context.Context, claim func(context.Context) (tenantBackupExportJob, error)) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		var job tenantBackupExportJob
		var err error
		if heavyTaskAllowed(ctx) {
			job, err = claim(ctx)
		}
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

// claimExportJob 领取一条排队到期或租约过期的人工备份或删除前归档；没有时返回空任务。
func (s *TenantBackupService) claimExportJob(ctx context.Context) (job tenantBackupExportJob, err error) {
	if err = ensureBackupOutsideTransaction(ctx); err != nil {
		return job, err
	}
	var rejected error
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if err := failExpiredBackupAttemptsTx(ctx, tx); err != nil {
			return err
		}
		var row entity.TenantBackupRecord
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).
			Fields("id,tenant_id,type,status,path,driver,attempts,storage_config_id,progress").
			WhereLT("attempts", tenantBackupMaxAttempts).WhereIn("type", []string{"manual", "archive"}).
			Where("(status = 'queued' AND next_attempt_at <= NOW()) OR (status = 'running' AND lease_until <= NOW())").
			Order("next_attempt_at,created_at,id").Limit(1).LockUpdateSkipLocked().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == "" {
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
	job = tenantBackupExportJob{id: row.Id, tenantId: row.TenantId, path: path, driver: row.Driver, storageConfigId: row.StorageConfigId, kind: row.Type, attempt: row.Attempts + 1, lease: token, language: i18n.Lang(row.Language), progress: row.Progress.String()}
	return job, nil, nil
}

func failExpiredBackupAttemptsTx(ctx context.Context, tx gdb.TX) error {
	var rows []entity.TenantBackupRecord
	err := pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord).Fields("id,tenant_id,type,status").
		Where("status='running' AND lease_until<=NOW() AND attempts>=?", tenantBackupMaxAttempts).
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

func (s *TenantBackupService) renewExportLease(ctx context.Context, job tenantBackupExportJob) error {
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		return tenantBackupChangedOne(tx.Exec(`UPDATE public.tenant_backup_record
			SET lease_until=NOW() + ? * INTERVAL '1 second', updated_at=NOW()
			WHERE id=? AND tenant_id=? AND status='running' AND lease_token=? AND attempts=? AND lease_until>NOW()`,
			int(tenantBackupLeaseDuration/time.Second), job.id, job.tenantId, job.lease, job.attempt))
	})
}

func (s *TenantBackupService) executeExportJob(ctx context.Context, job tenantBackupExportJob) (int64, error) {
	if err := ensureBackupOutsideTransaction(ctx); err != nil {
		return 0, err
	}
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: job.tenantId})
	// 不设总时长上限，卡死按进展判断（backup_heartbeat.go）。
	workCtx := withBackupHeartbeat(ctx, newBackupHeartbeat())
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
	if finishErr == nil && job.kind != tenantDataExportType && (workErr == nil || job.attempt >= tenantBackupMaxAttempts) {
		// 成功或最终失败后片段用不上了；还会重试时留着，下一次从断点接着做。
		if err := os.RemoveAll(backupPartsDir(job)); err != nil {
			g.Log().Warningf(finishCtx, "删除备份片段失败 backupId=%s error=%s", job.id, safelog.DiagnosticError(err))
		}
	}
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

// writeExportArtifact 按记录类型生成本次尝试的文件：人工备份和删除前归档是可恢复的 zip（manifest 加每张表一个文件，按批断点续做），
// 数据导出是剔除密钥后的 zip（同一个快照里一次做完）。
// 每次尝试写自己的文件（O_EXCL），只经带租约条件的更新发布。
func (s *TenantBackupService) writeExportArtifact(ctx context.Context, job tenantBackupExportJob, now time.Time) (int64, error) {
	if job.kind == tenantDataExportType {
		return writeTenantDataExport(ctx, job.tenantId, job.path, now, job.language)
	}
	return s.writeTenantBackupResumable(ctx, job, now)
}

func (s *TenantBackupService) finishExportJob(ctx context.Context, job tenantBackupExportJob, output tenantBackupAttemptResult, workErr error) error {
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

// heavyTaskAllowed 判断现在能不能开始一个备份、归档、恢复或导出：内存用得太多时这一轮不开工，记一条日志，下一轮再看。
func heavyTaskAllowed(ctx context.Context) bool {
	if resourceguard.HeavyTaskAllowed() {
		return true
	}
	g.Log().Warning(ctx, "进程内存用得太多，这一轮不开始新的备份、归档、恢复或导出")
	return false
}

// exportJobOutcome 决定一次尝试结束后的状态：人工备份、删除前归档和数据导出失败后自动重试，最多 3 次。
// text 是写进记录的说明的编码（具体报错只记日志），列表按查看人的语言渲染；磁盘空间不足时写明原因。
func exportJobOutcome(job tenantBackupExportJob, workErr error) (status, text string) {
	if workErr == nil {
		return "success", ""
	}
	retry := job.attempt < tenantBackupMaxAttempts
	switch {
	case errors.Is(workErr, resourceguard.ErrDiskSpaceLow) && retry:
		return "queued", "backup.disk_space_low"
	case errors.Is(workErr, resourceguard.ErrDiskSpaceLow):
		return "failed", "backup.disk_space_low"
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

// withTenantBackupLease 执行 work，每 interval 续一次租约并检查有没有卡死（ctx 带的进展超过 tenantBackupStallTimeout 没有更新）：
// 续约失败或卡死时取消 work，返回对应的报错。
func withTenantBackupLease(ctx context.Context, interval time.Duration, renew func(context.Context) error, work func(context.Context) (tenantBackupAttemptResult, error)) (tenantBackupAttemptResult, error) {
	heartbeat := backupHeartbeatFrom(ctx)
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
				if heartbeat.stalled() {
					cancel()
					done <- errTenantBackupStalled
					return
				}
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
	// 备份和数据导出都是 zip。
	return filepath.Join(filepath.Dir(base), fmt.Sprintf("%s-attempt-%d-%s.zip", id, attempt, token)), nil
}
