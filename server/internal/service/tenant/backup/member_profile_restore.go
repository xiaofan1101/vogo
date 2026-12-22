package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

const (
	// memberRestoreScopeMembers 是指定会员（按会员编号），memberRestoreScopeChanged 是备份里有、资料和现在不同的全部会员。
	memberRestoreScopeMembers = "members"
	memberRestoreScopeChanged = "changed"
	// memberRestoreMaxMembers 是一次最多指定的会员数。现有的同步批量接口一次最多 100 项（common.batch_limit）；这里是后台任务，
	// 分批短事务执行，按 1000 个定，更多的会员用「资料和现在不同的全部会员」。
	memberRestoreMaxMembers = 1000
	// memberRestoreMaxSkips 是保留的跳过明细条数，按处理顺序保留前 1000 条，计数不受影响。
	memberRestoreMaxSkips = 1000
	// memberRestoreUnfinishedIndex 保证同一租户同时只有一个排队或进行中的会员资料恢复（和恢复回原租户的互斥见 lockTenantTaskStartTx）。
	memberRestoreUnfinishedIndex = "uk_tenant_member_restore_unfinished"
	// memberRestoreCreateRoute 是发起恢复的接口，写进会员改动的操作日志。
	memberRestoreCreateRoute = "/admin/platform/backup/member-restore/create"
	// memberRestoreLogTarget 是会员改动的操作日志里的对象类型。
	memberRestoreLogTarget = "tenant_member"
)

// CreateMemberRestore 发起从备份恢复会员资料：核对备份和租户后排一个后台任务，由后台任务分批改回（见 executeMemberRestore）。
// 备份要成功完成；租户在用或已删除、数据还没清除，数据已清除或正在清除时拒绝；租户号重新开通过时以前的备份不能用。
func (s *TenantBackupService) CreateMemberRestore(ctx context.Context, in *model.TenantMemberRestoreCreateInput) (*model.TenantMemberRestoreCreateOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	if err := ensureBackupFieldAccess(ctx, true); err != nil {
		return nil, err
	}
	memberIds, err := normalizeMemberRestoreScope(in.Scope, in.MemberIds)
	if err != nil {
		return nil, err
	}
	record, err := loadTenantBackupRecordInShortTransaction(ctx, in.BackupId)
	if err != nil {
		return nil, err
	}
	if record.Path == "" || record.Status != "success" {
		return nil, inputerror.New(consts.CodeParamInvalid, "backup.not_found_or_unfinished")
	}
	if err := tenantvalidation.RejectPlatformTenant(record.TenantId, "tenant.platform_tenant_cannot_restore_backup"); err != nil {
		return nil, err
	}
	if _, err := loadTenantRestoreTarget(ctx, record.TenantId); err != nil {
		return nil, err
	}
	if err := ensureBackupAfterTenantOpened(ctx, in.BackupId, record.TenantId); err != nil {
		return nil, err
	}
	if _, err := os.Stat(record.Path); errors.Is(err, fs.ErrNotExist) {
		return nil, inputerror.Invalid("backup.file_not_found")
	}
	id := strconv.FormatInt(snowflake.GenID(), 10)
	// 租户要在维护中，同一租户同时只能有一个备份、归档或恢复：发起时拿租户的任务锁再核对（lockTenantTaskStartTx），部分唯一索引兜底。
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if err := lockTenantTaskStartTx(ctx, tx, record.TenantId); err != nil {
			return err
		}
		_, err := pgmodel.PublicTX(ctx, tx, dao.TenantMemberRestore).Data(do.TenantMemberRestore{
			Id: id, TenantId: record.TenantId, BackupId: in.BackupId, Scope: in.Scope, MemberIds: gjson.New(memberIds),
			TotalCount: len(memberIds), CreatedBy: bizctx.UserID(ctx), CreatedByName: bizctx.Username(ctx),
		}).Insert()
		return err
	})
	if isUniqueConflict(err, memberRestoreUnfinishedIndex) {
		return nil, inputerror.Invalid(tenantTaskInProgressKey)
	}
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "tenant_backup", "create", in.BackupId, nil, map[string]any{"memberRestoreId": id, "scope": in.Scope, "memberCount": len(memberIds)})
	return &model.TenantMemberRestoreCreateOutput{Id: id}, nil
}

// normalizeMemberRestoreScope 核对范围和指定的会员编号，返回去重后的编号（字符串，前端不丢雪花编号的精度）。
func normalizeMemberRestoreScope(scope string, ids []string) ([]string, error) {
	if scope == memberRestoreScopeChanged {
		return []string{}, nil
	}
	if scope != memberRestoreScopeMembers {
		return nil, inputerror.Invalid("backup.member_restore_scope_invalid")
	}
	result := make([]string, 0, len(ids))
	for _, raw := range ids {
		id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || id <= 0 {
			return nil, inputerror.Invalid("backup.member_restore_member_id_invalid")
		}
		if text := strconv.FormatInt(id, 10); !slices.Contains(result, text) {
			result = append(result, text)
		}
	}
	if len(result) == 0 {
		return nil, inputerror.Invalid("backup.member_restore_member_ids_required")
	}
	if len(result) > memberRestoreMaxMembers {
		return nil, inputerror.Invalid("backup.member_restore_member_ids_too_many")
	}
	return result, nil
}

// memberRestoreListFields 是列表和详情读出的列。
const memberRestoreListFields = `id, tenant_id, backup_id, scope, status, jsonb_array_length(member_ids) AS member_count, total_count, processed_count,
	restored_count, skipped_count, attempts, error, created_by, created_by_name, created_at, started_at, finished_at`

// ListMemberRestores 列出一份备份的会员资料恢复任务，新的在前。
func (s *TenantBackupService) ListMemberRestores(ctx context.Context, in *model.TenantMemberRestoreListInput) (*model.TenantMemberRestoreListOutput, error) {
	base := func() *gdb.Model {
		return pgmodel.Public(ctx, dao.TenantMemberRestore).Where(do.TenantMemberRestore{BackupId: in.BackupId})
	}
	total, err := base().Count()
	if err != nil {
		return nil, err
	}
	items := []model.TenantMemberRestoreItem{}
	if total > 0 {
		if err = base().Fields(memberRestoreListFields).Order("created_at DESC, id DESC").
			Limit((in.Page-1)*in.PageSize, in.PageSize).Scan(&items); err != nil {
			return nil, err
		}
	}
	for i := range items {
		items[i].Error = i18n.T(ctx, items[i].Error, nil)
	}
	return &model.TenantMemberRestoreListOutput{Items: items, Total: total}, nil
}

// MemberRestoreDetail 返回一个会员资料恢复任务的进度、指定的会员和跳过明细（原因按查看人的语言显示）。
func (s *TenantBackupService) MemberRestoreDetail(ctx context.Context, id string) (*model.TenantMemberRestoreDetailOutput, error) {
	var row struct {
		model.TenantMemberRestoreItem
		MemberIds string `json:"member_ids"`
		Skips     string `json:"skips"`
	}
	if err := pgmodel.Public(ctx, dao.TenantMemberRestore).Where(do.TenantMemberRestore{Id: id}).
		Fields(memberRestoreListFields + ", member_ids::text AS member_ids, skips::text AS skips").Scan(&row); err != nil {
		if pgmodel.IsNoRows(err) {
			return nil, inputerror.New(consts.CodeParamInvalid, "backup.member_restore_not_found")
		}
		return nil, err
	}
	output := &model.TenantMemberRestoreDetailOutput{TenantMemberRestoreItem: row.TenantMemberRestoreItem, MemberIds: []string{}, Skips: []model.TenantMemberRestoreSkip{}}
	output.Error = i18n.T(ctx, output.Error, nil)
	var skips []memberRestoreSkip
	if err := decodeRestoreJSON([]byte(row.MemberIds), &output.MemberIds); err != nil {
		return nil, err
	}
	if err := decodeRestoreJSON([]byte(row.Skips), &skips); err != nil {
		return nil, err
	}
	for _, skip := range skips {
		output.Skips = append(output.Skips, model.TenantMemberRestoreSkip{MemberId: skip.MemberId, Column: skip.Column, Reason: i18n.T(ctx, skip.Reason, nil)})
	}
	return output, nil
}

// memberRestoreErrorKey 是任务失败时写进 error 列的编码：给人看的报错用它的编码，其余用通用说明（底层原因写服务日志）。
func memberRestoreErrorKey(err error) string {
	if message, ok := inputerror.Message(err); ok {
		return message.Key
	}
	return "backup.member_restore_failed"
}

// memberRestoreLogContext 是写服务日志用的说明。
func memberRestoreLogContext(run memberRestoreRun) string {
	return fmt.Sprintf("taskId=%s tenant=%s backupId=%s attempt=%d", run.id, run.tenantId, run.backupId, run.attempt)
}
