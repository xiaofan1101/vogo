package configcenter

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	systemservice "vogo/internal/service/system"
	"vogo/internal/tenancy"
)

const (
	// ReleaseRetainedPerNamespace 是每个命名空间保留的已发布记录条数（状态 published、stopped，含全量、灰度和回滚）。
	// 发布记录列表接口把它返回给前端提示，页面不另写一份。
	// 每条记录带一份完整快照，命名空间配置内容上限 8 MiB，最坏 100 × 8 MiB ≈ 800 MiB；常见配置只有几 KB 到几百 KB，
	// 每天发布几次也能保留数周到数月的可回滚历史。与流程中心“保留最近 100 个发布版本”一致。
	ReleaseRetainedPerNamespace = 100
	// configRejectedReleaseRetainedPerNamespace 是每个命名空间保留的已驳回申请条数，与已发布记录分开计数，驳回不会挤掉可回滚的版本。
	// 驳回的申请从未生效、不能作为回滚目标，只用于查看近期被驳回的内容和审批意见（审批动作另记在操作日志）；
	// 20 条足够覆盖近期的审批往来，最坏占用 20 × 8 MiB。
	configRejectedReleaseRetainedPerNamespace = 20
	// configReleaseCleanupBatchSize 是一批（一个短事务）最多删除的发布记录数。每条记录带完整快照，最坏一批释放 100 × 8 MiB 的
	// TOAST 数据，比日志表每批 1000 行小一个数量级，单个事务的 WAL 量和行锁持有时间可控。
	configReleaseCleanupBatchSize = 100
	// configReleaseCleanupTimeBudget 是每次运行中单个租户分批清理发布记录可用的时间。清理随每小时的运维历史数据清理执行，
	// 整个任务的运行上限是 30 分钟，按租户分预算，一个租户的积压不会挤掉其他租户。每次发布都要求内容变化并持有命名空间锁，
	// 正常租户每小时新超出保留数的记录远少于一批；按每批 0.1～1 秒估算，10 秒每小时至少能删 1000 条。
	// 预算用尽仍有积压时记录告警日志，剩余记录留到下一轮。
	configReleaseCleanupTimeBudget = 10 * time.Second
	// configReleaseMessageRetention 是已被同一命名空间更新通知取代的发布通知的保留时间。长轮询只读取每个命名空间最新的通知 ID，
	// 旧通知只用于排查最近一周的变更推送；每个命名空间最新的一条不受保留期限制。
	configReleaseMessageRetention = 7 * 24 * time.Hour
)

// releaseRetentionPolicy 是发布记录清理的保留数和分批参数，生产使用 defaultReleaseRetentionPolicy。
type releaseRetentionPolicy struct {
	PublishedPerNamespace int
	RejectedPerNamespace  int
	BatchSize             int
	TimeBudget            time.Duration
}

func defaultReleaseRetentionPolicy() releaseRetentionPolicy {
	return releaseRetentionPolicy{
		PublishedPerNamespace: ReleaseRetainedPerNamespace,
		RejectedPerNamespace:  configRejectedReleaseRetainedPerNamespace,
		BatchSize:             configReleaseCleanupBatchSize,
		TimeBudget:            configReleaseCleanupTimeBudget,
	}
}

// CleanupReleaseHistoryCron 按保留策略清理各租户的配置发布记录和发布通知，由每小时的运维历史数据清理任务调用。
// 单个租户失败不影响其他租户，最后汇总报错。
func CleanupReleaseHistoryCron(ctx context.Context) error {
	scopes, err := tenancy.Service().ListTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	policy := defaultReleaseRetentionPolicy()
	messageCutoff := time.Now().Add(-configReleaseMessageRetention)
	var errs []error
	for _, scope := range scopes {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(errs, err)...)
		}
		deleted, drained, err := cleanupTenantReleases(ctx, scope, policy)
		if err != nil {
			errs = append(errs, fmt.Errorf("清理租户 %s 的配置发布记录失败: %w", scope.Id, err))
		} else if !drained {
			g.Log().Warningf(ctx, "配置发布记录清理用尽时间预算，剩余记录留到下一轮 tenant=%s deleted=%d", scope.Id, deleted)
		}
		if err := cleanupTenantReleaseMessages(ctx, scope, messageCutoff); err != nil {
			errs = append(errs, fmt.Errorf("清理租户 %s 的配置发布通知失败: %w", scope.Id, err))
		}
	}
	return errors.Join(errs...)
}

// cleanupTenantReleases 按 policy 分批删除一个租户超出保留数的发布记录，每批一个独立的短事务，按时间预算循环。
// 返回删除的条数，以及是否已删完。
func cleanupTenantReleases(ctx context.Context, scope tenancy.ScopeInfo, policy releaseRetentionPolicy) (int64, bool, error) {
	return systemservice.DeleteInBatchesWithinBudget(ctx, policy.BatchSize, policy.TimeBudget, func() (int64, error) {
		var affected int64
		err := withReleaseCleanupTenant(ctx, scope, func(ctx context.Context, tx gdb.TX) error {
			result, err := tx.ExecContext(ctx, buildDeleteExcessReleasesSQL(),
				scope.Id, policy.PublishedPerNamespace, policy.RejectedPerNamespace, policy.BatchSize)
			if err != nil {
				return err
			}
			affected, err = result.RowsAffected()
			return err
		})
		return affected, err
	})
}

// cleanupTenantReleaseMessages 在一个短事务里删除早于 cutoff、且已被同一命名空间更新通知取代的发布通知，
// 沿用运维数据保留清理的有界分批写法（每批 1000 行，最多 10 批）。
func cleanupTenantReleaseMessages(ctx context.Context, scope tenancy.ScopeInfo, cutoff time.Time) error {
	return withReleaseCleanupTenant(ctx, scope, func(ctx context.Context, tx gdb.TX) error {
		return systemservice.DeleteTenantRetentionBatchesTx(ctx, tx, "config_release_message", "created_at", scope.Id, cutoff)
	})
}

func withReleaseCleanupTenant(ctx context.Context, scope tenancy.ScopeInfo, run func(ctx context.Context, tx gdb.TX) error) error {
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: scope.Id})
	return tenancy.Service().WithResolvedTenantContext(ctx, scope, gdb.PropagationRequiresNew, run)
}

// buildDeleteExcessReleasesSQL 删除一批超出保留数的发布记录。参数：$1 租户，$2 每个命名空间保留的已发布记录数，
// $3 每个命名空间保留的已驳回申请数，$4 本批上限。
//
// 发布记录的状态只有 pending、published、rejected、stopped；只有后三种终态参与计数和删除，pending（以及未知状态）一律保留。
// 每个命名空间按版本从新到旧计数：published、stopped 保留最近 $2 条，rejected 单独保留最近 $3 条。以下记录无论排在哪里都不删：
//   - 待审批的申请；
//   - 命名空间的当前全量版本和当前灰度版本（含回收站里的命名空间，恢复后客户端仍要读取）；
//   - 上面这些记录和保留窗口内记录的对比基线（base_release_id），发布详情要用它计算差异。
//
// 删除的同时：
//   - 仍保留的记录如果以被删记录为对比基线（只会是因为作为基线而保留、本身已在窗口外的记录），把基线清成 0，
//     详情按全部新增显示，不留下悬空引用；
//   - 删除指向被删记录的发布通知。每个命名空间最新的通知总是指向当前全量或当前灰度版本，这两者不删，长轮询读到的最新通知 ID 不变。
//
// 并发写入不会重新引用被删记录：新记录的对比基线只会是当前全量版本，新通知只指向当前或刚生效的版本，它们都在保留集合里；
// 回滚只复制目标的快照、不引用目标，目标在回滚读到之后被删，回滚仍按读到的快照生成新记录。
func buildDeleteExcessReleasesSQL() string {
	return deleteExcessReleasesSQL(false)
}

// trimNamespaceReleasesTx 在写入发布记录的同一事务里（调用方已锁定命名空间），按与定时清理相同的保留规则清掉该命名空间
// 超出保留数的记录。只靠每小时的清理时，在两个版本之间交替回滚、反复调整灰度范围，能比清理更快地复制完整快照。
func trimNamespaceReleasesTx(ctx context.Context, tx gdb.TX, tenantID string, namespaceID int64) error {
	policy := defaultReleaseRetentionPolicy()
	_, err := tx.ExecContext(ctx, deleteExcessReleasesSQL(true), tenantID, policy.PublishedPerNamespace, policy.RejectedPerNamespace, policy.BatchSize, namespaceID)
	return err
}

// deleteExcessReleasesSQL 生成按保留规则删除发布记录的语句；namespaceScoped 时只处理 $5 指定的命名空间。
func deleteExcessReleasesSQL(namespaceScoped bool) string {
	// 对比基线总是同一命名空间的上一条发布，按命名空间清理时解除基线引用也只需看这个命名空间。
	releaseFilter, namespaceFilter, candidateFilter, targetFilter := "", "", "", ""
	if namespaceScoped {
		releaseFilter, namespaceFilter, candidateFilter, targetFilter = " AND namespace_id=$5", " AND ns.id=$5", " AND candidate.namespace_id=$5", " AND target.namespace_id=$5"
	}
	return `
		WITH ranked AS MATERIALIZED (
			SELECT id, status, base_release_id,
			       ROW_NUMBER() OVER (PARTITION BY namespace_id, status='rejected' ORDER BY version DESC) AS position
			  FROM config_release
			 WHERE tenant_id=$1 AND status IN ('published','stopped','rejected')` + releaseFilter + `
		), kept AS MATERIALIZED (
			SELECT id, base_release_id FROM ranked
			 WHERE position <= CASE WHEN status='rejected' THEN $3::bigint ELSE $2::bigint END
			UNION ALL
			SELECT id, base_release_id FROM config_release
			 WHERE tenant_id=$1 AND status NOT IN ('published','stopped','rejected')` + releaseFilter + `
			UNION ALL
			SELECT rel.id, rel.base_release_id
			  FROM config_namespace ns
			  JOIN config_release rel
			    ON rel.tenant_id=ns.tenant_id AND rel.id IN (ns.current_release_id, ns.current_gray_release_id)
			 WHERE ns.tenant_id=$1` + namespaceFilter + `
		), protected AS MATERIALIZED (
			SELECT id FROM kept
			UNION
			SELECT base_release_id FROM kept WHERE base_release_id<>0
		), victims AS MATERIALIZED (
			SELECT candidate.id FROM config_release candidate
			 WHERE candidate.tenant_id=$1 AND candidate.status IN ('published','stopped','rejected')` + candidateFilter + `
			   AND NOT EXISTS (SELECT 1 FROM protected WHERE protected.id=candidate.id)
			 ORDER BY candidate.id
			 FOR UPDATE SKIP LOCKED
			 LIMIT $4
		), detached AS (
			UPDATE config_release target SET base_release_id=0,updated_at=NOW()
			  FROM victims
			 WHERE target.tenant_id=$1 AND target.base_release_id=victims.id` + targetFilter + `
			   AND NOT EXISTS (SELECT 1 FROM victims doomed WHERE doomed.id=target.id)
		), deleted_messages AS (
			DELETE FROM config_release_message msg USING victims
			 WHERE msg.tenant_id=$1 AND msg.release_id=victims.id
		)
		DELETE FROM config_release target USING victims
		 WHERE target.tenant_id=$1 AND target.id=victims.id
	`
}
