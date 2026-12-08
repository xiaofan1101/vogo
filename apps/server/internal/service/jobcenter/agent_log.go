package jobcenter

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/logforward"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/utility/snowflake"
)

const (
	// maxAttemptLogBytes 是单个执行尝试的日志累计上限（计费字节）。一个尝试的日志对应一次脚本或 HTTP 调用的输出，
	// 10 MiB 足够排查问题；超出后服务端不再写入，只记一条截断提示。Agent 仍收到成功响应，不会把丢弃的日志转入死信重试。
	// Agent 端 protocol.MaxAttemptLogBytes 使用同一上限和计费方式，超出后不再上传。
	maxAttemptLogBytes int64 = 10 << 20
	// attemptLogChunkOverheadBytes 是每个日志块额外计入的字节数，近似一行日志的元组头、ID、时间戳和两条索引项的开销，
	// 让大量很小的日志块同样受上限约束：每个尝试最多约 4 万块。Agent 先合并写入，攒满一块或等过合并窗口才生成日志块，
	// 逐行输出的任务每块接近整块大小，开销占比很小；这个开销对应真实的存储成本，只约束真正产生大量小块的上报，因此不下调。
	attemptLogChunkOverheadBytes int64 = 256
	// attemptLogTruncatedSeq 是截断提示的序号。Agent 上报的序号从 1 开始，0 留给服务端；
	// (tenant_id, attempt_id, seq) 唯一索引保证一个尝试只有一条截断提示。
	attemptLogTruncatedSeq int64 = 0
	// attemptLogSystemStream 是服务端写的日志行的流名；Agent 只能上报 stdout、stderr。
	attemptLogSystemStream = "system"
	// attemptLogTruncatedNotice 是尝试日志超出上限后写入的提示，存编码；读出时按查看人的语言渲染，上限数值由常量算出
	// （见 executionLogContent）。
	attemptLogTruncatedNotice = "job.log_truncated_notice"
)

// executionLogContent 返回日志行给页面显示的内容：服务端写的截断提示（stream=system、seq=0）存的是编码，
// 按查看人的语言渲染；其余是 Agent 上报的输出，原样返回。
func executionLogContent(ctx context.Context, stream string, seq int64, content string) string {
	if stream != attemptLogSystemStream || seq != attemptLogTruncatedSeq {
		return content
	}
	return i18n.T(ctx, attemptLogTruncatedNotice, i18n.Params{"max": maxAttemptLogBytes >> 20})
}

// attemptLogChargeBytes 是一个日志块计入尝试累计上限的字节数。
func attemptLogChargeBytes(content string) int64 {
	return int64(len(content)) + attemptLogChunkOverheadBytes
}

// agentLogChunksByAttempt 把日志块按尝试分组，组按尝试 ID、组内按序号排序。每组在独立的短事务里写入，
// 事务只更新这一个尝试行，不会与心跳、续租、取消等一次更新多个尝试行的事务交叉等锁。
func agentLogChunksByAttempt(chunks []jobmodel.AgentLogChunk) [][]jobmodel.AgentLogChunk {
	sorted := slices.Clone(chunks)
	slices.SortStableFunc(sorted, func(left, right jobmodel.AgentLogChunk) int {
		return cmp.Or(cmp.Compare(left.AttemptId, right.AttemptId), cmp.Compare(left.Seq, right.Seq))
	})
	groups := make([][]jobmodel.AgentLogChunk, 0, 1)
	for start := 0; start < len(sorted); {
		end := start + 1
		for end < len(sorted) && sorted[end].AttemptId == sorted[start].AttemptId {
			end++
		}
		groups = append(groups, sorted[start:end])
		start = end
	}
	return groups
}

// sortedByAttemptId 返回按尝试 ID 升序的副本。续租和心跳都在一个事务里更新多个尝试行，按同一顺序更新，两者不会交叉等锁；
// Agent 按尝试 ID 读取结果，不依赖返回顺序。
func sortedByAttemptId[T any](items []T, attemptId func(T) int64) []T {
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(left, right T) int {
		return cmp.Compare(attemptId(left), attemptId(right))
	})
	return sorted
}

// appendAgentLogChunkTx 校验日志块属于当前 Agent 持有租约的尝试后写入，返回是否写入了新的日志行。
// 计费是一条带上限条件的原子更新，不先锁定尝试行：更新成功才写入日志块；预算不够时为该尝试写一次截断提示。
// 已写入过的块（同一尝试同一序号）是 Agent 重传，视为成功，不计费也不写提示。
func appendAgentLogChunkTx(
	ctx context.Context,
	tx gdb.TX,
	identity jobmodel.AgentIdentity,
	chunk jobmodel.AgentLogChunk,
	terminalGrace time.Duration,
) (bool, error) {
	loggedAt, err := protocolTime(chunk.CreatedAt)
	if err != nil {
		return false, inputError("job.log_time_invalid")
	}
	count, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).
		Where(do.JobExecution{Id: chunk.ExecutionId, TenantId: identity.TenantId, JobId: chunk.JobId}).Count()
	if err != nil {
		return false, err
	}
	if count == 0 {
		return false, businessError("job.log_execution_not_found")
	}
	charge := attemptLogChargeBytes(chunk.Content)
	attempt, err := chargeAttemptLogBytesTx(ctx, tx, identity, chunk, charge)
	if err != nil {
		return false, err
	}
	if attempt.Id == 0 {
		return appendUnchargedAttemptLogTx(ctx, tx, identity, chunk, loggedAt, terminalGrace)
	}
	if err = checkAttemptLogAppendable(attempt, chunk.AttemptId, terminalGrace); err != nil {
		return false, err
	}
	inserted, err := insertAttemptLogChunkTx(ctx, tx, identity.TenantId, chunk, int64(chunk.Seq), chunk.Stream, "info", chunk.Content, loggedAt)
	if err != nil || inserted {
		return inserted, err
	}
	// 这一块已经写入过（Agent 重传，或并发的同一块先提交）：退回本次计费，视为成功。
	_, err = tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{Id: chunk.AttemptId, TenantId: identity.TenantId}).
		Decrement(dao.JobExecutionAttempt.Columns().LogBytes, charge)
	return false, err
}

// chargeAttemptLogBytesTx 在预算足够时把 charge 计入尝试的日志字节数，返回计费后的尝试状态；预算不够或租约不匹配时返回空记录。
// 更新只持有这一个尝试行的锁，同一尝试的并发上报在这里排队，累计字节不会越过上限。
func chargeAttemptLogBytesTx(ctx context.Context, tx gdb.TX, identity jobmodel.AgentIdentity, chunk jobmodel.AgentLogChunk, charge int64) (entity.JobExecutionAttempt, error) {
	var attempt entity.JobExecutionAttempt
	err := tx.Ctx(ctx).GetScan(&attempt, `UPDATE job_execution_attempt SET log_bytes=log_bytes+$1,updated_at=NOW()
		WHERE tenant_id=$2 AND id=$3 AND execution_id=$4 AND shard_id=$5 AND agent_id=$6 AND lease_token=$7
			AND deleted_at IS NULL AND log_bytes+$1<=$8
		RETURNING id,status,lease_expires_at,finished_at`,
		charge, identity.TenantId, chunk.AttemptId, chunk.ExecutionId, chunk.ShardId, identity.AgentRecordId, chunk.LeaseToken, maxAttemptLogBytes)
	return attempt, optionalScanError(err)
}

// appendUnchargedAttemptLogTx 处理没有计费成功的日志块：租约或状态无效时报错；块已写入过时是重传，视为成功；
// 否则是预算不够，丢弃该块并为该尝试写一次截断提示。
func appendUnchargedAttemptLogTx(
	ctx context.Context,
	tx gdb.TX,
	identity jobmodel.AgentIdentity,
	chunk jobmodel.AgentLogChunk,
	loggedAt time.Time,
	terminalGrace time.Duration,
) (bool, error) {
	var attempt entity.JobExecutionAttempt
	if err := optionalScanError(tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{Id: chunk.AttemptId, TenantId: identity.TenantId, ExecutionId: chunk.ExecutionId,
			ShardId: chunk.ShardId, AgentId: identity.AgentRecordId, LeaseToken: chunk.LeaseToken}).Scan(&attempt)); err != nil {
		return false, err
	}
	if attempt.Id == 0 {
		return false, businessError("job.attempt_lease_invalid", i18n.Params{"attemptId": chunk.AttemptId})
	}
	if err := checkAttemptLogAppendable(attempt, chunk.AttemptId, terminalGrace); err != nil {
		return false, err
	}
	duplicates, err := tx.Model(dao.JobLogChunk.Table()).Ctx(ctx).
		Where(do.JobLogChunk{TenantId: identity.TenantId, AttemptId: chunk.AttemptId, Seq: int64(chunk.Seq)}).Count()
	if err != nil || duplicates > 0 {
		return false, err
	}
	return insertAttemptLogChunkTx(ctx, tx, identity.TenantId, chunk, attemptLogTruncatedSeq, attemptLogSystemStream, "warn", attemptLogTruncatedNotice, loggedAt)
}

func checkAttemptLogAppendable(attempt entity.JobExecutionAttempt, attemptId int64, terminalGrace time.Duration) error {
	if !canAppendAttemptLog(attempt, time.Now().UTC(), terminalGrace) {
		return businessError("job.attempt_log_append_rejected", i18n.Params{"attemptId": attemptId})
	}
	return nil
}

// insertAttemptLogChunkTx 幂等写入一个日志行；同一尝试同一序号已存在时不写入并返回 false。
func insertAttemptLogChunkTx(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	chunk jobmodel.AgentLogChunk,
	seq int64,
	stream, level, content string,
	loggedAt time.Time,
) (bool, error) {
	result, err := tx.ExecContext(ctx, `
		INSERT INTO job_log_chunk
			(id,tenant_id,execution_id,shard_id,attempt_id,seq,stream,level,content,logged_at,created_by,updated_by)
		VALUES ($1,$2,$3,NULLIF($4::bigint,0::bigint),$5,$6,$7,$8,$9,$10,0,0)
		ON CONFLICT (tenant_id,attempt_id,seq) WHERE deleted_at IS NULL DO NOTHING
	`, snowflake.GenID(), tenantId, chunk.ExecutionId, chunk.ShardId, chunk.AttemptId, seq, stream, level, content, loggedAt)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if affected > 0 {
		logforward.MarkNew(ctx, tenantId, logforward.Job)
	}
	return affected > 0, err
}
