package backup

import (
	"context"
	"encoding/json"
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
func (s *TenantBackupService) memberRestoreWorker(ctx context.Context) {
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
func (s *TenantBackupService) ProcessMemberRestore(ctx context.Context) (bool, error) {
	if !heavyTaskAllowed(ctx) {
		return false, nil
	}
	run, err := claimMemberRestore(ctx)
	if err != nil || run.id == "" {
		return false, err
	}
	return true, s.executeMemberRestore(ctx, run)
}

// claimMemberRestore 领取排队到期或租约过期的任务：次数用完的标成失败，其余换新租约、次数加一。租户在发起时已经在维护中，
// 有任务时不能解除维护，这里不再核对。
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
			return nil
		}
		lease := guid.S()
		if err := pgmodel.RequireOne(tx.ExecContext(ctx, `UPDATE public.tenant_member_restore
			SET status = 'running', attempts = attempts + 1, lease_token = $2, lease_until = NOW() + $3::int * INTERVAL '1 second',
			    started_at = COALESCE(started_at, NOW()), updated_at = NOW() WHERE id = $1`,
			row.Id, lease, int(memberRestoreLease/time.Second))); err != nil {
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

// executeMemberRestore 执行一次尝试：只读备份里的会员表那一个文件，按会员编号从小到大分批改回，全部做完标成成功。备份或租户已经不能用
// （备份文件不在了、文件坏了、数据已清除等）时直接失败；其他报错释放任务，等一会儿重试，从上次提交的那批之后接着做。
func (s *TenantBackupService) executeMemberRestore(ctx context.Context, run memberRestoreRun) error {
	source, err := openMemberRestoreSource(ctx, run)
	if err != nil {
		return finishMemberRestoreAttempt(ctx, run, err, inputerror.IsClientError(err))
	}
	defer source.archive.Close()
	err = source.each(ctx, run.cursor, func(batch int, ids []int64, rows map[int64]map[string]any) error {
		result, err := s.applyMemberRestoreBatch(ctx, run, batch, ids, rows, source.total)
		if err != nil {
			return err
		}
		run.cursor = ids[len(ids)-1]
		run.storedSkips = min(memberRestoreMaxSkips, run.storedSkips+len(result.skips))
		for _, memberId := range result.sessionsChanged {
			membersessions.Cleanup(ctx, run.tenantId, memberId)
		}
		if result.restored > 0 {
			logforward.MarkNew(ctx, run.tenantId, logforward.Operation)
		}
		return nil
	})
	return finishMemberRestoreAttempt(ctx, run, err, false)
}

// memberRestoreSource 是这次要处理的会员：备份文件里的会员表（按会员编号从小到大），wanted 是指定的会员编号（从小到大），
// changed 为 true 时处理备份里的全部会员。total 是要处理的会员数，写进进度。
type memberRestoreSource struct {
	archive *backupArchiveReader
	table   backupManifestTable
	wanted  []int64
	changed bool
	total   int
	lease   *memberRestoreLeaseKeeper
}

// openMemberRestoreSource 打开备份文件，先把会员表读一遍核对行数和校验值：会员按批提交，文件读到一半才发现坏了时，
// 前面的批已经改回了。
func openMemberRestoreSource(ctx context.Context, run memberRestoreRun) (*memberRestoreSource, error) {
	record, err := loadTenantBackupRecordInShortTransaction(ctx, run.backupId)
	if err != nil {
		return nil, err
	}
	if record.Path == "" || record.Status != "success" {
		return nil, inputerror.Invalid("backup.not_found_or_unfinished")
	}
	if _, err := loadTenantRestoreTarget(ctx, run.tenantId); err != nil {
		return nil, err
	}
	archive, err := openBackupArchive(record.Path, run.tenantId)
	if err != nil {
		return nil, err
	}
	source, err := newMemberRestoreSource(ctx, archive, run)
	if err != nil {
		_ = archive.Close()
		return nil, err
	}
	return source, nil
}

func newMemberRestoreSource(ctx context.Context, archive *backupArchiveReader, run memberRestoreRun) (*memberRestoreSource, error) {
	qualified, err := tenancy.TenantQualifiedTable("tenant_member")
	if err != nil {
		return nil, err
	}
	table, ok := archive.table(qualified)
	if !ok {
		return nil, backupArchiveInvalid()
	}
	lease := &memberRestoreLeaseKeeper{run: run, renewedAt: time.Now()}
	if err := archive.readTable(table, func(backupRowBatch) error { return lease.keep(ctx) }); err != nil {
		return nil, err
	}
	source := &memberRestoreSource{archive: archive, table: table, wanted: run.memberIds, changed: run.scope == memberRestoreScopeChanged, lease: lease}
	source.total = len(run.memberIds)
	if source.changed {
		source.total += int(table.Rows)
	}
	return source, nil
}

// each 按会员编号从小到大读备份里的会员，凑满 memberRestoreBatchSize 个编号交给 apply 一批（最后一批可能不满）；编号不大于 cursor 的
// 已经做完，跳过。指定的会员在备份里没有时也交出去（rows 里没有它），由 apply 记成跳过。
func (s *memberRestoreSource) each(ctx context.Context, cursor int64, apply func(batch int, ids []int64, rows map[int64]map[string]any) error) error {
	pending := memberRestorePending{apply: apply, rows: map[int64]map[string]any{}}
	wanted, _ := slices.BinarySearch(s.wanted, cursor+1)
	last := int64(0)
	err := s.archive.readTable(s.table, func(batch backupRowBatch) error {
		if err := s.lease.keep(ctx); err != nil {
			return err
		}
		for _, line := range batch {
			var row map[string]any
			if err := decodeRestoreJSON(line, &row); err != nil {
				return err
			}
			id := restoreInt64(row["id"])
			if id <= last {
				// 备份按主键写出，会员编号从小到大；顺序不对说明文件不是本系统写的。
				return backupArchiveInvalid()
			}
			last = id
			for ; wanted < len(s.wanted) && s.wanted[wanted] < id; wanted++ {
				if err := pending.add(s.wanted[wanted], nil); err != nil {
					return err
				}
			}
			isWanted := wanted < len(s.wanted) && s.wanted[wanted] == id
			if isWanted {
				wanted++
			}
			if id <= cursor || !(isWanted || s.changed) {
				continue
			}
			if err := pending.add(id, row); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for ; wanted < len(s.wanted); wanted++ {
		if err := pending.add(s.wanted[wanted], nil); err != nil {
			return err
		}
	}
	return pending.flush()
}

// memberRestorePending 是正在凑的一批会员。
type memberRestorePending struct {
	apply func(batch int, ids []int64, rows map[int64]map[string]any) error
	batch int
	ids   []int64
	rows  map[int64]map[string]any
}

func (p *memberRestorePending) add(id int64, row map[string]any) error {
	p.ids = append(p.ids, id)
	if row != nil {
		p.rows[id] = row
	}
	if len(p.ids) < memberRestoreBatchSize {
		return nil
	}
	return p.flush()
}

func (p *memberRestorePending) flush() error {
	if len(p.ids) == 0 {
		return nil
	}
	err := p.apply(p.batch, p.ids, p.rows)
	p.batch++
	p.ids, p.rows = nil, map[int64]map[string]any{}
	return err
}

// memberRestoreLeaseKeeper 在读备份文件（核对会员表、跳过已做完的会员）期间每隔四分之一个租约续一次：大的备份文件读几分钟，
// 不续的话租约会过期，被别的执行者领走。
type memberRestoreLeaseKeeper struct {
	run       memberRestoreRun
	renewedAt time.Time
}

func (k *memberRestoreLeaseKeeper) keep(ctx context.Context) error {
	if time.Since(k.renewedAt) < memberRestoreLease/4 {
		return nil
	}
	err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		return renewMemberRestoreLeaseTx(ctx, tx, k.run)
	})
	k.renewedAt = time.Now()
	return err
}

// renewMemberRestoreLeaseTx 续约。只认租约标识：读很大的备份文件期间租约过期、还没被别的执行者领走时照样续上；
// 被领走时标识已经换了，报错停下。
func renewMemberRestoreLeaseTx(ctx context.Context, tx gdb.TX, run memberRestoreRun) error {
	return pgmodel.RequireOne(tx.ExecContext(ctx, `UPDATE public.tenant_member_restore
		SET lease_until = NOW() + $3::int * INTERVAL '1 second', updated_at = NOW()
		WHERE id = $1 AND lease_token = $2 AND status = 'running'`,
		run.id, run.lease, int(memberRestoreLease/time.Second)))
}

// applyMemberRestoreBatch 在一个短事务里处理一批会员：先续约，在租户的数据范围里改回资料，再推进进度和跳过明细。改回和进度一起提交，
// 重试不会重复改。租约被别的执行者领走时这批不动会员（renewMemberRestoreLeaseTx）。rows 是这批会员在备份里的行，备份里没有的会员不在里面。
func (s *TenantBackupService) applyMemberRestoreBatch(ctx context.Context, run memberRestoreRun, batch int, ids []int64, rows map[int64]map[string]any, total int) (memberRestoreBatchResult, error) {
	var result memberRestoreBatchResult
	err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if err := renewMemberRestoreLeaseTx(ctx, tx, run); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, run.tenantId); err != nil {
			return err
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
// 其余释放任务等待重试。只改还持有租约的任务。维护由平台手动设、手动解除。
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
		_, err = result.RowsAffected()
		return err
	})
	if err != nil {
		return err
	}
	return cause
}
