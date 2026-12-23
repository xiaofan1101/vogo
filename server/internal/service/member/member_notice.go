package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/audituser"
	membermenu "vogo/internal/service/member/menuaccess"
	notificationinbox "vogo/internal/service/notification/inbox"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

// 商家公告和个人系统提醒共表，公告管理只能访问商家公告。
const memberNoticeSourceAnnouncement = "announcement"

func (s *MemberService) NoticeList(ctx context.Context, input *model.MemberNoticeListInput) (*model.MemberNoticeListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MemberNoticeListOutput{Items: []model.MemberNoticeItem{}}
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		query := dao.TenantMemberNotice.Ctx(ctx).TX(tx).As("n").Where("n.tenant_id", tenantId).Where("n.source_kind", memberNoticeSourceAnnouncement)
		query = applyMemberNoticeKeyword(ctx, query, input.Keyword)
		if input.Status >= 0 {
			query = query.Where("n.status", input.Status)
		}
		if input.TargetType != "" {
			query = query.Where("n.target_type", strings.TrimSpace(input.TargetType))
		}
		query = createdRange.Apply(query, "n.created_at")
		filters, err := listfilter.Prepare(ctx, tx, tenantId, "memberNotice", input.Filters, nil)
		if err != nil {
			return err
		}
		query = filters.Apply(query)
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var rows []entity.TenantMemberNotice
		order := listfilter.Order(ctx, "memberNotice", "n.", "n.id DESC")
		if err = pgmodel.OrderedPage(query, "n.id", order, input.Page, input.PageSize).Fields("n.*").Scan(&rows); err != nil {
			return err
		}
		noticeIDs := make([]int64, 0, len(rows))
		for _, row := range rows {
			noticeIDs = append(noticeIDs, row.Id)
		}
		counts, err := memberNoticeRecipientCountsTx(ctx, tx, tenantId, noticeIDs)
		if err != nil {
			return err
		}
		for _, row := range rows {
			count := counts[row.Id]
			output.Items = append(output.Items, model.MemberNoticeItem{
				AuditInfo: model.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
					CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt},
				Id: row.Id, Title: row.Title, Content: row.Content, TargetType: row.TargetType,
				TargetIds: notificationinbox.Int64sFromJSON(row.TargetIds), Status: row.Status,
				PublishedAt: viewtime.Format(row.PublishedAt), Remark: row.Remark,
				RecipientCount: count.RecipientCount, ReadCount: count.ReadCount,
			})
		}
		if err := audituser.FillTx(ctx, tx, tenantId, output.Items, func(item *model.MemberNoticeItem) *model.AuditInfo {
			return &item.AuditInfo
		}); err != nil {
			return err
		}
		return nil
	})
	return output, err
}

// memberNoticeRecipientCount 是一条会员通知当前的收件数和已读数（不算已删除的收件记录）。
type memberNoticeRecipientCount struct {
	NoticeId       int64 `json:"notice_id"`
	RecipientCount int   `json:"recipient_count"`
	ReadCount      int   `json:"read_count"`
}

// memberNoticeRecipientCountsTx 一次数出这一页通知的收件数和已读数。不写成列表查询里的子查询：那样翻到后面的页时，
// 前面跳过的每条通知也要各数一遍。
func memberNoticeRecipientCountsTx(ctx context.Context, tx gdb.TX, tenantID string, noticeIDs []int64) (map[int64]memberNoticeRecipientCount, error) {
	counts := make(map[int64]memberNoticeRecipientCount, len(noticeIDs))
	if len(noticeIDs) == 0 {
		return counts, nil
	}
	var rows []memberNoticeRecipientCount
	if err := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).
		Fields("notice_id, COUNT(*) AS recipient_count, COUNT(*) FILTER (WHERE is_read) AS read_count").
		Where(do.TenantMemberNoticeRecipient{TenantId: tenantID}).WhereIn("notice_id", noticeIDs).
		Group("notice_id").Scan(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		counts[row.NoticeId] = row
	}
	return counts, nil
}

// memberNoticeUnpublished 是会员通知的未发布状态，新建时只能存成这个状态。
const memberNoticeUnpublished = 2

// memberNoticePublished 是会员通知的已发布状态。
const memberNoticePublished = 1

// ensureMemberNoticeStatusChangeAllowedTx：发布、撤回和改已发布的通知都要求“发布会员通知”权限，与状态接口一致——
// 已发布的通知再保存会按新的接收对象同步收件人并刷新发布时间。只有新增或编辑权限时，新建只能存未发布，
// 修改只能改未发布的通知且保持原状态。
func ensureMemberNoticeStatusChangeAllowedTx(ctx context.Context, tx gdb.TX, tenantId string, id int64, status int) error {
	current := memberNoticeUnpublished
	if id > 0 {
		value, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{SourceKind: memberNoticeSourceAnnouncement, Id: id, TenantId: tenantId}).LockUpdate().Value("status")
		if err != nil {
			return err
		}
		if value.IsEmpty() {
			return membermenu.MemberOperationInputError("member.notice_not_found")
		}
		current = value.Int()
	}
	if status == current && current != memberNoticePublished {
		return nil
	}
	return systemaccess.RequireAccessCode(ctx, "member:notice:publish", "member.notice_publish_forbidden")
}

func normalizeMemberNoticeTarget(targetType string, targetIds []int64) (string, []int64, error) {
	targetType = strings.ToLower(strings.TrimSpace(targetType))
	targetIds = batchids.UniqueInt64s(targetIds)
	switch targetType {
	case "all":
		return targetType, []int64{}, nil
	case "groups", "members":
		if len(targetIds) == 0 {
			return "", nil, membermenu.MemberOperationInputError("member.notice_targets_required")
		}
		return targetType, targetIds, nil
	default:
		return "", nil, membermenu.MemberOperationInputError("member.notice_target_type_invalid")
	}
}

func (s *MemberService) NoticeCreate(ctx context.Context, input *model.MemberNoticeCreateInput) (int64, error) {

	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" || strings.TrimSpace(input.Content) == "" {
		return 0, membermenu.MemberOperationInputError("member.notice_title_content_required")
	}
	targetType, targetIds, err := normalizeMemberNoticeTarget(input.TargetType, input.TargetIds)
	if err != nil {
		return 0, err
	}
	if input.Status != 1 && input.Status != 2 {
		return 0, membermenu.MemberOperationInputError("member.notice_status_invalid")
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	noticeId := snowflake.GenID()

	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := validateMemberNoticeTargetsTx(ctx, tx, tenantId, targetType, targetIds); err != nil {
			return err
		}
		if err := ensureMemberNoticeStatusChangeAllowedTx(ctx, tx, tenantId, int64(0), input.Status); err != nil {
			return err
		}
		data := do.TenantMemberNotice{SourceKind: memberNoticeSourceAnnouncement, Title: input.Title, Content: input.Content, TargetType: targetType, TargetIds: gjson.New(targetIds),
			Status: input.Status, Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}

		data.Id, data.TenantId, data.CreatedBy = noticeId, tenantId, bizctx.UserID(ctx)
		if _, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
			return err
		}

		if input.Status == 1 {
			if err := syncMemberNoticeRecipientsTx(ctx, tx, tenantId, noticeId, targetType, targetIds); err != nil {
				return err
			}
			_, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{SourceKind: memberNoticeSourceAnnouncement, Id: noticeId, TenantId: tenantId}).
				Data(do.TenantMemberNotice{PublishedAt: gtime.Now()}).Update()
			return err
		}
		return nil
	})
	return noticeId, err
}

func (s *MemberService) NoticeUpdate(ctx context.Context, input *model.MemberNoticeUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, membermenu.MemberOperationInputError("member.notice_id_invalid")
	}

	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" || strings.TrimSpace(input.Content) == "" {
		return 0, membermenu.MemberOperationInputError("member.notice_title_content_required")
	}
	targetType, targetIds, err := normalizeMemberNoticeTarget(input.TargetType, input.TargetIds)
	if err != nil {
		return 0, err
	}
	if input.Status != 1 && input.Status != 2 {
		return 0, membermenu.MemberOperationInputError("member.notice_status_invalid")
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	noticeId := input.Id

	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := validateMemberNoticeTargetsTx(ctx, tx, tenantId, targetType, targetIds); err != nil {
			return err
		}
		if err := ensureMemberNoticeStatusChangeAllowedTx(ctx, tx, tenantId, input.Id, input.Status); err != nil {
			return err
		}
		data := do.TenantMemberNotice{Title: input.Title, Content: input.Content, TargetType: targetType, TargetIds: gjson.New(targetIds),
			Status: input.Status, Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}

		result, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{SourceKind: memberNoticeSourceAnnouncement, Id: input.Id, TenantId: tenantId}).Data(data).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return membermenu.MemberOperationInputError("member.notice_not_found")
		}

		if input.Status == 1 {
			if err := syncMemberNoticeRecipientsTx(ctx, tx, tenantId, noticeId, targetType, targetIds); err != nil {
				return err
			}
			_, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{SourceKind: memberNoticeSourceAnnouncement, Id: noticeId, TenantId: tenantId}).
				Data(do.TenantMemberNotice{PublishedAt: gtime.Now()}).Update()
			return err
		}
		return nil
	})
	return noticeId, err
}

// validateMemberNoticeTargetsTx 检查公告目标存在、启用，并且在操作人的会员数据范围内：“全部会员”“按分组”会发给范围外的会员，
// 只允许全部数据范围的账号；“指定会员”要求每个会员都在范围内。保存和发布都调用。
func validateMemberNoticeTargetsTx(ctx context.Context, tx gdb.TX, tenantId, targetType string, targetIds []int64) error {
	dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	if targetType != "members" && dataScope.Scope != systemaccess.DataScopeAll {
		return membermenu.MemberOperationInputError("member.notice_all_scope_required")
	}
	if targetType == "all" {
		return nil
	}
	var count int
	if targetType == "groups" {
		count, err = dao.TenantMemberGroup.Ctx(ctx).TX(tx).Where(do.TenantMemberGroup{TenantId: tenantId, Status: 1}).WhereIn("id", targetIds).Count()
	} else {
		members := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenantId, Status: 1}).WhereIn("id", targetIds)
		count, err = applyMemberRowScope(ctx, members, tenantId, "id", dataScope).Count()
	}
	if err != nil {
		return err
	}
	if count != len(targetIds) {
		return membermenu.MemberOperationInputError("member.notice_targets_unavailable")
	}
	return nil
}

func syncMemberNoticeRecipientsTx(ctx context.Context, tx gdb.TX, tenantId string, noticeId int64, targetType string, targetIds []int64) error {
	query := dao.TenantMember.Ctx(ctx).TX(tx).Fields("id").Where(do.TenantMember{TenantId: tenantId, Status: 1})
	switch targetType {
	case "groups":
		query = query.WhereIn("group_id", targetIds)
	case "members":
		query = query.WhereIn("id", targetIds)
	}
	values, err := query.Array()
	if err != nil {
		return err
	}
	memberIds := make([]int64, 0, len(values))
	for _, value := range values {
		memberIds = append(memberIds, value.Int64())
	}
	existingValues, err := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).
		Fields("member_id").
		Where(do.TenantMemberNoticeRecipient{TenantId: tenantId, NoticeId: noticeId}).
		Array()
	if err != nil {
		return err
	}
	existing := make(map[int64]struct{}, len(existingValues))
	for _, value := range existingValues {
		existing[value.Int64()] = struct{}{}
	}

	stale := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).
		Where(do.TenantMemberNoticeRecipient{TenantId: tenantId, NoticeId: noticeId})
	if len(memberIds) > 0 {
		stale = stale.WhereNotIn("member_id", memberIds)
	}
	if _, err = stale.Data(do.TenantMemberNoticeRecipient{DeletedBy: bizctx.UserID(ctx)}).Update(); err != nil {
		return err
	}
	if _, err = stale.Delete(); err != nil {
		return err
	}

	for _, memberId := range memberIds {
		if _, ok := existing[memberId]; ok {
			continue
		}
		if _, err = dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Data(do.TenantMemberNoticeRecipient{Id: snowflake.GenID(), TenantId: tenantId,
			NoticeId: noticeId, MemberId: memberId, IsRead: false}).InsertIgnore(); err != nil {
			return err
		}
	}
	return nil
}

func (s *MemberService) NoticeDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			root, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{SourceKind: memberNoticeSourceAnnouncement, TenantId: tenantId, Id: id}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if root.IsEmpty() {
				return inputerror.Invalid("member.portal_notice_not_found")
			}
			// 收件记录随通知一起删除、一起恢复，不算引用。
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "tenant_member_notice", id, true); err != nil {
				return err
			}
			batch := snowflake.GenID()
			if err := relations.SoftDeletePermissionRelationsTx(ctx, tx, tenantId, "tenant_member_notice", id, bizctx.UserID(ctx), batch); err != nil {
				return err
			}
			if _, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{SourceKind: memberNoticeSourceAnnouncement, Id: id, TenantId: tenantId}).
				Data(do.TenantMemberNotice{DeletedBy: bizctx.UserID(ctx), DeleteBatchId: batch}).Update(); err != nil {
				return err
			}
			if _, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{SourceKind: memberNoticeSourceAnnouncement, Id: id, TenantId: tenantId}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *MemberService) NoticeStatus(ctx context.Context, ids []int64, status int) error {
	if status != 1 && status != 2 {
		return membermenu.MemberOperationInputError("member.notice_status_invalid")
	}
	// 发布会同步收件人，每次只接受一条；撤回已发布的通知可以批量提交。
	if status == 1 && len(ids) != 1 {
		return membermenu.MemberOperationInputError("member.notice_publish_single_only")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var notices []entity.TenantMemberNotice
		query := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{SourceKind: memberNoticeSourceAnnouncement, TenantId: tenantId}).WhereIn("id", ids)
		if err := query.Clone().Fields("id,status,target_type,target_ids").OrderAsc("id").LockUpdate().Scan(&notices); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if len(notices) != len(ids) {
			return membermenu.MemberOperationInputError("member.notice_not_found")
		}
		for _, notice := range notices {
			if status == 2 && notice.Status != 1 {
				return inputerror.Invalid("data.changed")
			}
		}
		data := do.TenantMemberNotice{Status: status, UpdatedBy: bizctx.UserID(ctx)}
		if status == 1 {
			notice := notices[0]
			targetIds := notificationinbox.Int64sFromJSON(notice.TargetIds)
			if err := validateMemberNoticeTargetsTx(ctx, tx, tenantId, notice.TargetType, targetIds); err != nil {
				return err
			}
			if err := syncMemberNoticeRecipientsTx(ctx, tx, tenantId, notice.Id, notice.TargetType, targetIds); err != nil {
				return err
			}
			data.PublishedAt = gtime.Now()
		}
		result, err := query.Data(data).Update()
		return pgmodel.RequireAffected(result, err, len(ids), "data.changed")
	})
}

func (s *MemberService) NoticeRecipientList(ctx context.Context, input *model.MemberNoticeRecipientInput) (*model.MemberNoticeRecipientOutput, error) {
	ctx = pgmodel.WithCappedListTotal(ctx)
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MemberNoticeRecipientOutput{Items: []model.MemberNoticeRecipientItem{}}
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		query := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).As("r").
			InnerJoin("tenant_member_notice n", "n.tenant_id=r.tenant_id AND n.id=r.notice_id AND n.deleted_at IS NULL").
			Where("n.source_kind", memberNoticeSourceAnnouncement).
			LeftJoin("tenant_member m", "m.id=r.member_id AND m.tenant_id=r.tenant_id").
			Where("r.tenant_id", tenantId).Where("r.notice_id", input.NoticeId)
		query = applyMemberRowScope(ctx, query, tenantId, "r.member_id", dataScope)
		if input.IsRead != "" {
			query = query.Where("r.is_read", input.IsRead == "true" || input.IsRead == "1")
		}
		total, capped, err := pgmodel.ListTotal(ctx, query.Clone())
		if err != nil {
			return err
		}
		output.Total, output.TotalCapped = total, capped
		page, err := pgmodel.LargePage(query, "r.id", "r.created_at DESC, r.id DESC", pgmodel.ListPage{Page: input.Page, Size: input.PageSize, Total: total, TotalCapped: capped})
		if err != nil {
			return err
		}
		return page.Fields("r.id,r.member_id,COALESCE(m.username,'') AS username,r.is_read,r.read_at,r.created_at").Scan(&output.Items)
	})
	return output, err
}
