package member

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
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
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

var memberOperationCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

// memberAmountKeys 是会员余额、积分变动时三种报错的编码。
type memberAmountKeys struct {
	stateInvalid, outOfRange, insufficient string
}

var (
	memberBalanceKeys = memberAmountKeys{
		stateInvalid: "member.balance_state_invalid", outOfRange: "member.balance_out_of_range", insufficient: "member.balance_insufficient",
	}
	memberPointsKeys = memberAmountKeys{
		stateInvalid: "member.points_state_invalid", outOfRange: "member.points_out_of_range", insufficient: "member.points_insufficient",
	}
)

func addNonnegativeMemberAmount(current, change int64, keys memberAmountKeys) (int64, error) {
	if current < 0 {
		return 0, membermenu.MemberOperationInputError(keys.stateInvalid)
	}
	if change > 0 && current > math.MaxInt64-change {
		return 0, membermenu.MemberOperationInputError(keys.outOfRange)
	}
	if change < 0 && change < -current {
		return 0, membermenu.MemberOperationInputError(keys.insufficient)
	}
	return current + change, nil
}

func (s *MemberService) GroupList(ctx context.Context, input *model.MemberGroupListInput) (*model.MemberGroupListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MemberGroupListOutput{Items: []model.MemberGroupItem{}}
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		query := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Where(do.TenantMemberGroup{TenantId: tenantId})
		if input.Keyword != "" {
			keyword := pgmodel.LikeContains(strings.TrimSpace(input.Keyword))
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ? OR code ILIKE ?"), keyword, keyword)
		}
		if input.Status >= 0 {
			query = query.Where(do.TenantMemberGroup{Status: input.Status})
		}
		query = createdRange.Apply(query, "created_at")
		filters, err := listfilter.Prepare(ctx, tx, tenantId, "memberGroup", input.Filters, nil)
		if err != nil {
			return err
		}
		query = filters.Apply(query)
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var rows []entity.TenantMemberGroup
		if err = query.Order(listfilter.Order(ctx, "memberGroup", "", "sort ASC, id ASC")).Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			values, err := dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Fields("menu_id").
				Where(do.TenantMemberGroupMenu{TenantId: tenantId, GroupId: row.Id}).Array()
			if err != nil {
				return err
			}
			menuIds := make([]int64, 0, len(values))
			for _, value := range values {
				menuIds = append(menuIds, value.Int64())
			}
			output.Items = append(output.Items, model.MemberGroupItem{
				AuditInfo: model.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
					CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt},
				Id: row.Id, Name: row.Name, Code: row.Code, Status: row.Status, Sort: row.Sort,
				Remark: row.Remark, MenuIds: menuIds,
			})
		}
		if err := audituser.FillTx(ctx, tx, tenantId, output.Items, func(item *model.MemberGroupItem) *model.AuditInfo {
			return &item.AuditInfo
		}); err != nil {
			return err
		}
		return nil
	})
	return output, err
}

func validateMemberGroupInput(input *model.MemberGroupCreateInput) error {
	input.Name = strings.TrimSpace(input.Name)
	input.Code = strings.ToLower(strings.TrimSpace(input.Code))
	if input.Name == "" || !memberOperationCodePattern.MatchString(input.Code) {
		return membermenu.MemberOperationInputError("member.group_name_or_code_invalid")
	}
	if input.Status != 1 && input.Status != 2 {
		return membermenu.MemberOperationInputError("member.group_status_invalid")
	}
	return nil
}
func lockMemberGroupMenus(ctx context.Context, tx gdb.TX, tenantId string, menuIds []int64) error {
	if len(menuIds) > 0 {
		var menus []struct {
			Id int64 `json:"id"`
		}
		if err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Fields("id").Where(do.TenantMemberMenu{TenantId: tenantId}).
			WhereIn("id", menuIds).Order("id").LockUpdate().Scan(&menus); err != nil {
			return err
		}
		if len(menus) != len(menuIds) {
			return membermenu.MemberOperationInputError("member.menu_not_found")
		}
	}
	return nil
}
func insertMemberGroupMenus(ctx context.Context, tx gdb.TX, tenantId string, groupId int64, menuIds []int64) error {
	for _, menuId := range menuIds {
		if _, err := dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Data(do.TenantMemberGroupMenu{Id: snowflake.GenID(), TenantId: tenantId,
			GroupId: groupId, MenuId: menuId}).Insert(); err != nil {
			return err
		}
	}
	return nil
}

func (s *MemberService) GroupCreate(ctx context.Context, input *model.MemberGroupCreateInput) (int64, error) {

	if err := validateMemberGroupInput(input); err != nil {
		return 0, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	groupId := snowflake.GenID()

	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		menuIds := batchids.UniqueInt64s(input.MenuIds)
		if err := lockMemberGroupMenus(ctx, tx, tenantId, menuIds); err != nil {
			return err
		}
		position, orderErr := pgmodel.ManualOrder(dao.TenantMemberGroup.Ctx(ctx).TX(tx).Where(do.TenantMemberGroup{TenantId: tenantId}), input.Sort, true, 0)
		if orderErr != nil {
			return orderErr
		}
		data := do.TenantMemberGroup{Name: input.Name, Code: input.Code, Status: input.Status, Sort: position,
			Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}

		data.Id, data.TenantId, data.CreatedBy = groupId, tenantId, bizctx.UserID(ctx)
		if _, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
			return err
		}

		return insertMemberGroupMenus(ctx, tx, tenantId, groupId, menuIds)
	})
	return groupId, err
}

func (s *MemberService) GroupUpdate(ctx context.Context, input *model.MemberGroupUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, membermenu.MemberOperationInputError("member.group_id_invalid")
	}

	if err := validateMemberGroupInput(&input.MemberGroupCreateInput); err != nil {
		return 0, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	groupId := input.Id

	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		menuIds := batchids.UniqueInt64s(input.MenuIds)
		if err := lockMemberGroupMenus(ctx, tx, tenantId, menuIds); err != nil {
			return err
		}
		position, orderErr := pgmodel.ManualOrder(dao.TenantMemberGroup.Ctx(ctx).TX(tx).Where(do.TenantMemberGroup{TenantId: tenantId}), input.Sort, false, 0)
		if orderErr != nil {
			return orderErr
		}
		data := do.TenantMemberGroup{Name: input.Name, Code: input.Code, Status: input.Status, Sort: position,
			Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}

		result, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Where(do.TenantMemberGroup{Id: input.Id, TenantId: tenantId}).Data(data).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return membermenu.MemberOperationInputError("member.group_not_found")
		}

		if _, err := dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberGroupMenu{TenantId: tenantId, GroupId: groupId}).Delete(); err != nil {
			return err
		}
		return insertMemberGroupMenus(ctx, tx, tenantId, groupId, menuIds)
	})
	return groupId, err
}

func (s *MemberService) GroupDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			var group struct {
				Id int64 `json:"id"`
			}
			if err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Fields("id").
				Where(do.TenantMemberGroup{Id: id, TenantId: tenantId}).LockUpdate().Scan(&group); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if group.Id == 0 {
				continue
			}
			// 只看有没有会员在用，不数有多少（与删除等级相同）。
			inUse, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenantId, GroupId: id}).Exist()
			if err != nil {
				return err
			}
			if inUse {
				return membermenu.MemberOperationInputError("member.group_in_use")
			}
			grants, err := dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberGroupMenu{TenantId: tenantId, GroupId: id}).Count()
			if err != nil {
				return err
			}
			// An unassigned portal menu is public. Removing the last group here
			// would silently expand visibility; grants must be edited explicitly.
			if grants > 0 {
				return membermenu.MemberOperationInputError("member.group_has_menus")
			}
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "tenant_member_group", id, true); err != nil {
				return err
			}
			if _, err = dao.TenantMemberGroup.Ctx(ctx).TX(tx).Where(do.TenantMemberGroup{Id: id, TenantId: tenantId}).
				Data(do.TenantMemberGroup{DeletedBy: bizctx.UserID(ctx)}).Update(); err != nil {
				return err
			}
			if _, err = dao.TenantMemberGroup.Ctx(ctx).TX(tx).Where(do.TenantMemberGroup{Id: id, TenantId: tenantId}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *MemberService) GroupStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return membermenu.MemberOperationInputError("member.member_group_status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	result, err := dao.TenantMemberGroup.Ctx(ctx).
		Where(do.TenantMemberGroup{TenantId: tenantId}).WhereIn("id", ids).
		Data(do.TenantMemberGroup{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
		return membermenu.MemberOperationInputError("member.groups_partially_missing")
	}
	return nil
}

func (s *MemberService) SetGroup(ctx context.Context, memberIds []int64, groupId int64) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if groupId > 0 {
			if err := validateMemberGroup(ctx, tx, tenantId, groupId); err != nil {
				return err
			}
		}
		for _, memberId := range batchids.UniqueInt64s(memberIds) {
			if err := checkMemberDataScopeTx(ctx, tx, memberId); err != nil {
				return err
			}
			value := any(groupId)
			if groupId <= 0 {
				value = gdb.Raw("NULL")
			}
			if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: memberId, TenantId: tenantId}).
				Data(do.TenantMember{GroupId: value, UpdatedBy: bizctx.UserID(ctx)}).Update(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *MemberService) AdjustBalance(ctx context.Context, input *model.MemberBalanceAdjustInput) error {
	if input.Amount == 0 || strings.TrimSpace(input.BizNo) == "" || strings.TrimSpace(input.Reason) == "" {
		return membermenu.MemberOperationInputError("member.balance_adjust_fields_required")
	}
	if len(input.BizNo) > 128 {
		return membermenu.MemberOperationInputError("member.biz_no_too_long")
	}
	permissions, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil {
		return err
	}
	if err := systemaccess.EnsureFieldWritable(permissions, "member:tenant-member", "balance", true); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := checkMemberDataScopeTx(ctx, tx, input.MemberId); err != nil {
			return err
		}
		var member struct {
			Id      int64 `json:"id"`
			Balance int64 `json:"balance"`
		}
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Fields("id,balance").Where(do.TenantMember{Id: input.MemberId, TenantId: tenantId}).LockUpdate().Scan(&member); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if member.Id == 0 {
			return membermenu.MemberOperationInputError("member.not_found")
		}
		after, err := addNonnegativeMemberAmount(member.Balance, input.Amount, memberBalanceKeys)
		if err != nil {
			return err
		}
		if _, err := dao.TenantMemberBalanceLog.Ctx(ctx).TX(tx).Data(do.TenantMemberBalanceLog{Id: snowflake.GenID(), TenantId: tenantId,
			MemberId: member.Id, ChangeType: map[bool]string{true: "credit", false: "debit"}[input.Amount > 0], Amount: input.Amount,
			BeforeBalance: member.Balance, AfterBalance: after, BizNo: strings.TrimSpace(input.BizNo), Reason: strings.TrimSpace(input.Reason),
			CreatedBy: bizctx.UserID(ctx)}).Insert(); err != nil {
			if isUniqueConstraint(err, "uk_tenant_member_balance_biz_no") {
				return membermenu.MemberOperationInputError("member.biz_no_processed")
			}
			return err
		}
		_, err = dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: member.Id, TenantId: tenantId}).
			Data(do.TenantMember{Balance: after, UpdatedBy: bizctx.UserID(ctx)}).Update()
		return err
	})
}

func (s *MemberService) BalanceLogList(ctx context.Context, input *model.MemberBalanceLogListInput) (*model.MemberBalanceLogListOutput, error) {
	// 页面列表：总数只数到上限，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, input.Page, input.PageSize); err != nil {
		return nil, err
	}
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MemberBalanceLogListOutput{Items: []model.MemberBalanceLogItem{}}
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		query := memberChildListModel(dao.TenantMemberBalanceLog.Ctx(ctx).TX(tx), "b", tenantId)
		query = applyMemberRowScope(ctx, query, tenantId, "b.member_id", dataScope)
		if input.MemberId > 0 {
			query = query.Where("b.member_id", input.MemberId)
		}
		if input.ChangeType != "" {
			query = query.Where("b.change_type", strings.TrimSpace(input.ChangeType))
		}
		query = createdRange.Apply(query, "b.created_at")
		if input.Username != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "m.username ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(input.Username)))
		}
		if input.BizNo != "" {
			query = query.Where("b.biz_no", strings.TrimSpace(input.BizNo))
		}
		filters, err := listfilter.Prepare(ctx, tx, tenantId, "memberBalanceLog", input.Filters, nil)
		if err != nil {
			return err
		}
		query = filters.Apply(query)
		total, totalCapped, err := pgmodel.ListTotal(ctx, query)
		if err != nil {
			return err
		}
		output.Total, output.TotalCapped = total, totalCapped
		order := listfilter.Order(ctx, "memberBalanceLog", "b.", "b.created_at DESC, b.id DESC")
		ids, err := memberChildPageIDs(query, "b", order, input.Page, input.PageSize)
		if err != nil || len(ids) == 0 {
			return err
		}
		return memberChildPageModel(dao.TenantMemberBalanceLog.Ctx(ctx).TX(tx), "b", tenantId, ids).
			Fields("b.id,b.member_id,COALESCE(m.username,'') AS username,b.change_type,b.amount,b.before_balance,b.after_balance,b.biz_no,b.reason,b.created_by,b.created_at").
			Order(order).Scan(&output.Items)
	})
	return output, err
}

func (s *MemberService) CheckinList(ctx context.Context, input *model.MemberCheckinListInput) (*model.MemberCheckinListOutput, error) {
	// 页面列表：总数只数到上限，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, input.Page, input.PageSize); err != nil {
		return nil, err
	}
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MemberCheckinListOutput{Items: []model.MemberCheckinItem{}}
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		query := memberChildListModel(dao.TenantMemberCheckin.Ctx(ctx).TX(tx), "c", tenantId)
		query = applyMemberRowScope(ctx, query, tenantId, "c.member_id", dataScope)
		if input.MemberId > 0 {
			query = query.Where("c.member_id", input.MemberId)
		}
		if input.BeginDate != "" {
			query = query.Where("c.checkin_date >= ?", input.BeginDate)
		}
		if input.EndDate != "" {
			query = query.Where("c.checkin_date <= ?", input.EndDate)
		}
		query = createdRange.Apply(query, "c.created_at")
		filters, err := listfilter.Prepare(ctx, tx, tenantId, "memberCheckin", input.Filters, nil)
		if err != nil {
			return err
		}
		query = filters.Apply(query)
		total, totalCapped, err := pgmodel.ListTotal(ctx, query)
		if err != nil {
			return err
		}
		output.Total, output.TotalCapped = total, totalCapped
		order := listfilter.Order(ctx, "memberCheckin", "c.", "c.checkin_date DESC, c.id DESC")
		ids, err := memberChildPageIDs(query, "c", order, input.Page, input.PageSize)
		if err != nil || len(ids) == 0 {
			return err
		}
		return memberChildPageModel(dao.TenantMemberCheckin.Ctx(ctx).TX(tx), "c", tenantId, ids).
			Fields("c.id,c.member_id,COALESCE(m.username,'') AS username,TO_CHAR(c.checkin_date,'YYYY-MM-DD') AS checkin_date,c.reward_points,c.created_at").
			Order(order).Scan(&output.Items)
	})
	return output, err
}

// memberUniqueConflictError 把账号名、联系电话的唯一冲突换成提示。删除不满 30 天的会员也占用账号名和联系电话；
// 后台提示里说明这一点，方便到回收站查找，会员端只提示被占用。
func memberUniqueConflictError(err error, admin bool) error {
	switch {
	case isUniqueConstraint(err, "uk_tenant_member_username"):
		if admin {
			return inputerror.Invalid("member.username_taken_admin", i18n.Params{"days": memberDeletedReleaseDays})
		}
		return inputerror.Invalid("member.username_taken")
	case isUniqueConstraint(err, "uk_tenant_member_phone"):
		if admin {
			return inputerror.Invalid("member.phone_taken_admin", i18n.Params{"days": memberDeletedReleaseDays})
		}
		return inputerror.Invalid("member.phone_taken")
	}
	return err
}

func isUniqueConstraint(err error, constraint string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == "23505" && (constraint == "" || pqErr.Constraint == constraint)
}
