package backup

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/logforward"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	membersessions "vogo/internal/service/member/sessioncache"
)

const (
	// memberRestoreMaxAttempts 是一个任务最多领取几次：中断或出错后重试，从上次做完的那批接着做。
	memberRestoreMaxAttempts = 3
	// memberRestoreLease 是一次领取的租约，每一批写回前续约；进程中断后租约到期，别的实例接着做。
	memberRestoreLease = 2 * time.Minute
	// memberRestoreRetryDelay 是出错后到下一次领取的等待时间。
	memberRestoreRetryDelay = 10 * time.Second
	// memberRestorePollInterval 是没有任务时后台任务检查的间隔。
	memberRestorePollInterval = 2 * time.Second
)

// memberRestoreBatchSize 是一批会员的个数：每批一个短事务，改回会员、写操作日志、推进进度一起提交。测试里改小，验证分批和重试。
var memberRestoreBatchSize = 500

// memberRestoreBatchHook 在每批提交之前调用，返回报错时这批回滚（测试里模拟一批做到一半中断）。正式运行时为空。
var memberRestoreBatchHook func(batch int) error

// memberRestoreRun 是领到的一个任务。
type memberRestoreRun struct {
	id, tenantId, backupId, scope, lease string
	memberIds                            []int64
	cursor                               int64
	attempt, storedSkips                 int
	operator                             memberRestoreOperator
}

// memberRestoreWorker 领取并执行会员资料恢复任务，随备份的后台任务一起启动。
func (s *sTenantBackup) memberRestoreWorker(ctx context.Context) {
	ticker := time.NewTicker(memberRestorePollInterval)
	defer ticker.Stop()
	for {
		processed, err := s.ProcessMemberRestore(ctx)
		if err != nil && ctx.Err() == nil {
			g.Log().Errorf(ctx, "会员资料恢复任务执行失败 error=%s", safelog.DiagnosticError(err))
		}
		if processed && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ProcessMemberRestore 领取一个到期的会员资料恢复任务并执行这一次尝试；没有任务时返回 false。
func (s *sTenantBackup) ProcessMemberRestore(ctx context.Context) (bool, error) {
	run, err := claimMemberRestore(ctx)
	if err != nil || run.id == "" {
		return false, err
	}
	return true, s.executeMemberRestore(ctx, run)
}

// claimMemberRestore 领取排队到期或租约过期的任务：次数用完的标成失败（解除维护），其余换新租约、次数加一，并让租户进入维护
// （开始执行前进入，失败后等待重试和中断接手期间保持，结束时解除）。租户的维护被别的任务占着时不领（发起时已互斥，正常不会发生）。
func claimMemberRestore(ctx context.Context) (run memberRestoreRun, err error) {
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		var row struct {
			Id            string `json:"id"`
			TenantId      string `json:"tenant_id"`
			BackupId      string `json:"backup_id"`
			Scope         string `json:"scope"`
			MemberIds     string `json:"member_ids"`
			Attempts      int    `json:"attempts"`
			Cursor        int64  `json:"cursor_member_id"`
			StoredSkips   int    `json:"stored_skips"`
			CreatedBy     int64  `json:"created_by"`
			CreatedByName string `json:"created_by_name"`
		}
		// 原生 SQL 自带 LIMIT 和 FOR UPDATE SKIP LOCKED，用 GetAll 原样执行（Raw().Scan 会再拼一个 LIMIT）。
		records, err := tx.Ctx(ctx).GetAll(`
			SELECT id, tenant_id, backup_id, scope, member_ids::text AS member_ids, attempts, cursor_member_id,
			       jsonb_array_length(skips) AS stored_skips, created_by, created_by_name
			  FROM public.tenant_member_restore r
			 WHERE ((status = 'queued' AND next_attempt_at <= NOW()) OR (status = 'running' AND lease_until < NOW()))
			   AND NOT EXISTS (SELECT 1 FROM public.tenant_maintenance m WHERE m.tenant_id = r.tenant_id AND m.task_id <> r.id)
			 ORDER BY created_at, id
			 LIMIT 1 FOR UPDATE SKIP LOCKED
		`)
		if err != nil || records.IsEmpty() {
			return err
		}
		if err := records[0].Struct(&row); err != nil {
			return err
		}
		if row.Attempts >= memberRestoreMaxAttempts {
			if _, err := tx.ExecContext(ctx, `UPDATE public.tenant_member_restore
				SET status = 'failed', error = $2, lease_token = '', lease_until = NULL,
				    finished_at = NOW(), updated_at = NOW() WHERE id = $1`, row.Id, "backup.member_restore_interrupted_limit"); err != nil {
				return err
			}
			return releaseMaintenanceTx(ctx, tx, row.TenantId, row.Id)
		}
		lease := guid.S()
		if err := pgmodel.RequireOne(tx.ExecContext(ctx, `UPDATE public.tenant_member_restore
			SET status = 'running', attempts = attempts + 1, lease_token = $2, lease_until = NOW() + $3::int * INTERVAL '1 second',
			    started_at = COALESCE(started_at, NOW()), updated_at = NOW() WHERE id = $1`,
			row.Id, lease, int(memberRestoreLease/time.Second))); err != nil {
			return err
		}
		if err := enterMaintenanceTx(ctx, tx, row.TenantId, maintenanceReasonMemberRestore, row.Id, row.CreatedBy, row.CreatedByName); err != nil {
			return err
		}
		var ids []string
		if err := decodeRestoreJSON([]byte(row.MemberIds), &ids); err != nil {
			return err
		}
		run = memberRestoreRun{id: row.Id, tenantId: row.TenantId, backupId: row.BackupId, scope: row.Scope, lease: lease,
			cursor: row.Cursor, attempt: row.Attempts + 1, storedSkips: row.StoredSkips,
			operator: memberRestoreOperator{taskId: row.Id, backupId: row.BackupId, userId: row.CreatedBy, username: row.CreatedByName}}
		for _, id := range ids {
			parsed, _ := strconv.ParseInt(id, 10, 64)
			run.memberIds = append(run.memberIds, parsed)
		}
		slices.Sort(run.memberIds)
		return nil
	})
	return run, err
}

// executeMemberRestore 执行一次尝试：读备份里的会员，按会员编号从小到大分批改回，全部做完标成成功。备份或租户已经不能用
// （备份文件不在了、数据已清除等）时直接失败；其他报错释放任务，等一会儿重试，从上次提交的那批之后接着做。
func (s *sTenantBackup) executeMemberRestore(ctx context.Context, run memberRestoreRun) error {
	backupRows, candidates, err := loadMemberRestoreSource(ctx, run)
	if err != nil {
		return finishMemberRestoreAttempt(ctx, run, err, inputerror.IsClientError(err))
	}
	for batch := 0; ; batch++ {
		ids := nextMemberRestoreBatch(candidates, run.cursor)
		if len(ids) == 0 {
			return finishMemberRestoreAttempt(ctx, run, nil, false)
		}
		result, err := s.applyMemberRestoreBatch(ctx, run, batch, ids, backupRows, len(candidates))
		if err != nil {
			return finishMemberRestoreAttempt(ctx, run, err, false)
		}
		run.cursor = ids[len(ids)-1]
		run.storedSkips = min(memberRestoreMaxSkips, run.storedSkips+len(result.skips))
		for _, memberId := range result.sessionsChanged {
			membersessions.Cleanup(ctx, run.tenantId, memberId)
		}
		if result.restored > 0 {
			logforward.MarkNew(ctx, run.tenantId, logforward.Operation)
		}
	}
}

// loadMemberRestoreSource 读出备份里的会员和要处理的会员编号（从小到大）：指定会员时就是指定的编号，否则是备份里的全部会员。
func loadMemberRestoreSource(ctx context.Context, run memberRestoreRun) (map[int64]map[string]any, []int64, error) {
	record, err := loadTenantBackupRecordInShortTransaction(ctx, run.backupId)
	if err != nil {
		return nil, nil, err
	}
	if record.Path == "" || record.Status != "success" {
		return nil, nil, inputerror.Invalid("backup.not_found_or_unfinished")
	}
	if _, err := loadTenantRestoreTarget(ctx, run.tenantId); err != nil {
		return nil, nil, err
	}
	raw, err := os.ReadFile(record.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, inputerror.Invalid("backup.file_not_found")
	}
	if err != nil {
		return nil, nil, err
	}
	var snapshot tenantBackupSnapshot
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		return nil, nil, err
	}
	if snapshot.TenantId != run.tenantId {
		return nil, nil, inputerror.Invalid("backup.tenant_mismatch")
	}
	members, err := decodeRestoreRows(snapshot.TenantTables["tenant_member"])
	if err != nil {
		return nil, nil, err
	}
	backupRows := make(map[int64]map[string]any, len(members))
	candidates := run.memberIds
	for _, member := range members {
		id := restoreInt64(member["id"])
		backupRows[id] = member
		if run.scope == memberRestoreScopeChanged {
			candidates = append(candidates, id)
		}
	}
	slices.Sort(candidates)
	return backupRows, candidates, nil
}

// nextMemberRestoreBatch 返回编号大于 cursor 的下一批会员。
func nextMemberRestoreBatch(candidates []int64, cursor int64) []int64 {
	start, _ := slices.BinarySearch(candidates, cursor+1)
	return candidates[start:min(len(candidates), start+memberRestoreBatchSize)]
}

// applyMemberRestoreBatch 在一个短事务里处理一批会员：先续约，在租户的数据范围里改回资料，再推进进度和跳过明细。改回和进度一起提交，
// 重试不会重复改。续约只认租约标识：读很大的备份文件期间租约过期、还没被别的执行者领走时照样续上；被领走时标识已经换了，这批不动会员。
func (s *sTenantBackup) applyMemberRestoreBatch(ctx context.Context, run memberRestoreRun, batch int, ids []int64, backupRows map[int64]map[string]any, total int) (memberRestoreBatchResult, error) {
	var result memberRestoreBatchResult
	err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if err := pgmodel.RequireOne(tx.ExecContext(ctx, `UPDATE public.tenant_member_restore
			SET lease_until = NOW() + $3::int * INTERVAL '1 second', updated_at = NOW()
			WHERE id = $1 AND lease_token = $2 AND status = 'running'`,
			run.id, run.lease, int(memberRestoreLease/time.Second))); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, run.tenantId); err != nil {
			return err
		}
		rows := make(map[int64]map[string]any, len(ids))
		for _, id := range ids {
			if row, ok := backupRows[id]; ok {
				rows[id] = row
			}
		}
		var err error
		if result, err = applyMemberProfileBatchTx(ctx, tx, run.tenantId, run.operator, ids, rows); err != nil {
			return err
		}
		if memberRestoreBatchHook != nil {
			if err := memberRestoreBatchHook(batch); err != nil {
				return err
			}
		}
		kept := result.skips[:min(len(result.skips), max(0, memberRestoreMaxSkips-run.storedSkips))]
		skips, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE public.tenant_member_restore
			SET cursor_member_id = $2, total_count = $3, processed_count = processed_count + $4, restored_count = restored_count + $5,
			    skipped_count = skipped_count + $6, skips = skips || $7::jsonb, updated_at = NOW()
			WHERE id = $1`, run.id, ids[len(ids)-1], total, len(ids), result.restored, len(result.skips), string(skips))
		return err
	})
	return result, err
}

// finishMemberRestoreAttempt 结束这次尝试：没有报错时标成成功；报错是备份或租户已经不能用（permanent）或次数用完时标成失败，
// 其余释放任务等待重试。成功和失败时一起解除维护，等待重试时维护保持。只改还持有租约的任务。
func finishMemberRestoreAttempt(ctx context.Context, run memberRestoreRun, cause error, permanent bool) error {
	status, errorKey, next := "success", "", 0
	if cause != nil {
		g.Log().Errorf(ctx, "会员资料恢复这次尝试失败 %s error=%s", memberRestoreLogContext(run), safelog.DiagnosticError(cause))
		status, errorKey, next = "queued", memberRestoreErrorKey(cause), int(memberRestoreRetryDelay/time.Second)
		if permanent || run.attempt >= memberRestoreMaxAttempts {
			status = "failed"
		}
	}
	err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		result, err := tx.ExecContext(ctx, `UPDATE public.tenant_member_restore
			SET status = $3, error = $4, lease_token = '', lease_until = NULL, next_attempt_at = NOW() + $5::int * INTERVAL '1 second',
			    finished_at = CASE WHEN $6::boolean THEN NOW() ELSE NULL END, updated_at = NOW()
			WHERE id = $1 AND lease_token = $2`, run.id, run.lease, status, errorKey, next, status != "queued")
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 || status == "queued" {
			return err
		}
		return releaseMaintenanceTx(ctx, tx, run.tenantId, run.id)
	})
	if err != nil {
		return err
	}
	return cause
}
