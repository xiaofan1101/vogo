package member

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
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
	membersessions "vogo/internal/service/member/sessioncache"
	notificationinbox "vogo/internal/service/notification/inbox"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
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

func (s *sMember) GroupList(ctx context.Context, input *model.MemberGroupListInput) (*model.MemberGroupListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MemberGroupListOutput{Items: []model.MemberGroupItem{}}
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

func (s *sMember) GroupSave(ctx context.Context, input *model.MemberGroupSaveInput) (int64, error) {
	// 新建只认 id=0：负数会走到新建分支直接插入，之后删除和启停都因 ID 无效被拒绝，记录无法清理。
	if input.Id < 0 {
		return 0, membermenu.MemberOperationInputError("member.group_id_invalid")
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Code = strings.ToLower(strings.TrimSpace(input.Code))
	if input.Name == "" || !memberOperationCodePattern.MatchString(input.Code) {
		return 0, membermenu.MemberOperationInputError("member.group_name_or_code_invalid")
	}
	if input.Status != 1 && input.Status != 2 {
		return 0, membermenu.MemberOperationInputError("member.group_status_invalid")
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	groupId := input.Id
	if groupId == 0 {
		groupId = snowflake.GenID()
	}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		menuIds := batchids.UniqueInt64s(input.MenuIds)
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
		position, orderErr := pgmodel.ManualOrder(dao.TenantMemberGroup.Ctx(ctx).TX(tx).Where(do.TenantMemberGroup{TenantId: tenantId}), input.Sort, input.Id == 0, 0)
		if orderErr != nil {
			return orderErr
		}
		data := do.TenantMemberGroup{Name: input.Name, Code: input.Code, Status: input.Status, Sort: position,
			Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}
		if input.Id > 0 {
			result, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Where(do.TenantMemberGroup{Id: input.Id, TenantId: tenantId}).Data(data).Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected == 0 {
				return membermenu.MemberOperationInputError("member.group_not_found")
			}
		} else {
			data.Id, data.TenantId, data.CreatedBy = groupId, tenantId, bizctx.UserID(ctx)
			if _, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberGroupMenu{TenantId: tenantId, GroupId: groupId}).Delete(); err != nil {
			return err
		}
		for _, menuId := range menuIds {
			if _, err := dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Data(do.TenantMemberGroupMenu{Id: snowflake.GenID(), TenantId: tenantId,
				GroupId: groupId, MenuId: menuId}).Insert(); err != nil {
				return err
			}
		}
		return nil
	})
	return groupId, err
}

func (s *sMember) GroupDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

func (s *sMember) GroupStatus(ctx context.Context, ids []int64, status int) error {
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

func (s *sMember) SetGroup(ctx context.Context, memberIds []int64, groupId int64) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

func (s *sMember) MenuList(ctx context.Context) ([]model.MemberMenuItem, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	items := []model.MemberMenuItem{}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var rows []entity.TenantMemberMenu
		if err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberMenu{TenantId: tenantId}).Order("sort ASC,id ASC").Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			items = append(items, model.MemberMenuItem{
				AuditInfo: model.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
					CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt},
				Id: row.Id, Pid: row.Pid, Name: row.Name, Path: row.Path, Icon: row.Icon,
				MenuType: row.MenuType, External: row.External, Status: row.Status, Sort: row.Sort, Remark: row.Remark,
			})
		}
		if err := audituser.FillTx(ctx, tx, tenantId, items, func(item *model.MemberMenuItem) *model.AuditInfo {
			return &item.AuditInfo
		}); err != nil {
			return err
		}
		return nil
	})
	return items, err
}

func (s *sMember) MenuSave(ctx context.Context, input *model.MemberMenuSaveInput) (int64, error) {
	// 新建只认 id=0：负数会走到新建分支直接插入，之后删除和启停都因 ID 无效被拒绝，记录无法清理。
	if input.Id < 0 || input.Pid < 0 {
		return 0, membermenu.MemberOperationInputError("member.menu_id_invalid")
	}
	if strings.TrimSpace(input.Name) == "" || (input.MenuType != "menu" && input.MenuType != "link") {
		return 0, membermenu.MemberOperationInputError("member.menu_name_or_type_invalid")
	}
	if err := membermenu.ValidateMemberMenuPath(input.Path, input.External); err != nil {
		return 0, err
	}
	if input.Status != 1 && input.Status != 2 {
		return 0, membermenu.MemberOperationInputError("member.menu_status_invalid")
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	menuId := input.Id
	if menuId == 0 {
		menuId = snowflake.GenID()
	}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if lockErr := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), "tenant_member_menu"); lockErr != nil {
			return lockErr
		}

		if input.Pid == input.Id && input.Id > 0 {
			return membermenu.MemberOperationInputError("member.menu_self_parent")
		}
		moved := input.Id == 0
		if input.Id > 0 {
			var current struct {
				Id, Pid int64
			}
			if err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Fields("id,pid").
				Where(do.TenantMemberMenu{Id: input.Id, TenantId: tenantId}).LockUpdate().Scan(&current); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			moved = current.Pid != input.Pid
			if current.Id == 0 {
				return membermenu.MemberOperationInputError("member.menu_not_found")
			}
		}
		if input.Pid > 0 {
			parentId := input.Pid
			for range 64 {
				var parent struct {
					Id  int64 `json:"id"`
					Pid int64 `json:"pid"`
				}
				if err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Fields("id,pid").Where(do.TenantMemberMenu{Id: parentId, TenantId: tenantId}).
					LockUpdate().Scan(&parent); err != nil && !pgmodel.IsNoRows(err) {
					return err
				}
				if parent.Id == 0 {
					return membermenu.MemberOperationInputError("member.menu_parent_not_found")
				}
				if parent.Id == input.Id && input.Id > 0 {
					return membermenu.MemberOperationInputError("member.menu_cycle")
				}
				if parent.Pid == 0 {
					break
				}
				parentId = parent.Pid
			}
		}
		position, positionErr := pgmodel.ManualOrder(dao.TenantMemberMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberMenu{TenantId: tenantId, Pid: input.Pid}), nil, moved, 0)
		if positionErr != nil {
			return positionErr
		}
		data := do.TenantMemberMenu{Pid: input.Pid, Name: strings.TrimSpace(input.Name), Path: strings.TrimSpace(input.Path),
			Icon: strings.TrimSpace(input.Icon), MenuType: input.MenuType, External: input.External, Status: input.Status,
			Sort: position, Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}
		if input.Id > 0 {
			result, err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberMenu{Id: input.Id, TenantId: tenantId}).Data(data).Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected == 0 {
				return membermenu.MemberOperationInputError("member.menu_not_found")
			}
			return nil
		}
		data.Id, data.TenantId, data.CreatedBy = menuId, tenantId, bizctx.UserID(ctx)
		_, err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
	return menuId, err
}

func (s *sMember) MenuDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if lockErr := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), "tenant_member_menu"); lockErr != nil {
			return lockErr
		}

		for _, id := range batchids.UniqueInt64s(ids) {
			var menu struct {
				Id int64 `json:"id"`
			}
			if err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Fields("id").
				Where(do.TenantMemberMenu{Id: id, TenantId: tenantId}).LockUpdate().Scan(&menu); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if menu.Id == 0 {
				continue
			}
			children, err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberMenu{TenantId: tenantId, Pid: id}).Count()
			if err != nil {
				return err
			}
			if children > 0 {
				return membermenu.MemberOperationInputError("member.menu_has_children")
			}
			// 分组的菜单授权随菜单一起删除、一起恢复，不算引用。
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "tenant_member_menu", id, true); err != nil {
				return err
			}
			batch := snowflake.GenID()
			if err = relations.SoftDeletePermissionRelationsTx(ctx, tx, tenantId, "tenant_member_menu", id, bizctx.UserID(ctx), batch); err != nil {
				return err
			}
			if _, err = dao.TenantMemberMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberMenu{Id: id, TenantId: tenantId}).
				Data(do.TenantMemberMenu{DeletedBy: bizctx.UserID(ctx), DeleteBatchId: batch}).Update(); err != nil {
				return err
			}
			if _, err = dao.TenantMemberMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberMenu{Id: id, TenantId: tenantId}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sMember) MenuStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return membermenu.MemberOperationInputError("member.member_menu_status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	result, err := dao.TenantMemberMenu.Ctx(ctx).
		Where(do.TenantMemberMenu{TenantId: tenantId}).WhereIn("id", ids).
		Data(do.TenantMemberMenu{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
		return membermenu.MemberOperationInputError("member.menus_partially_missing")
	}
	return nil
}

func (s *sMember) AdjustBalance(ctx context.Context, input *model.MemberBalanceAdjustInput) error {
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
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

func (s *sMember) BalanceLogList(ctx context.Context, input *model.MemberBalanceLogListInput) (*model.MemberBalanceLogListOutput, error) {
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
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

func (s *sMember) CheckinList(ctx context.Context, input *model.MemberCheckinListInput) (*model.MemberCheckinListOutput, error) {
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
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

func (s *sMember) NoticeList(ctx context.Context, input *model.MemberNoticeListInput) (*model.MemberNoticeListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MemberNoticeListOutput{Items: []model.MemberNoticeItem{}}
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		query := dao.TenantMemberNotice.Ctx(ctx).TX(tx).As("n").Where("n.tenant_id", tenantId)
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
				Id: row.Id, Title: memberNoticeText(ctx, row.SourceKind, row.Title, row.TextParams), Content: memberNoticeText(ctx, row.SourceKind, row.Content, row.TextParams), TargetType: row.TargetType,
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
		value, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{Id: id, TenantId: tenantId}).LockUpdate().Value("status")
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

func (s *sMember) NoticeSave(ctx context.Context, input *model.MemberNoticeSaveInput) (int64, error) {
	// 新建只认 id=0：负数会走到新建分支直接插入，之后删除和启停都因 ID 无效被拒绝，记录无法清理。
	if input.Id < 0 {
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
	if noticeId == 0 {
		noticeId = snowflake.GenID()
	}
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := validateMemberNoticeTargetsTx(ctx, tx, tenantId, targetType, targetIds); err != nil {
			return err
		}
		if err := ensureMemberNoticeStatusChangeAllowedTx(ctx, tx, tenantId, input.Id, input.Status); err != nil {
			return err
		}
		data := do.TenantMemberNotice{Title: input.Title, Content: input.Content, TargetType: targetType, TargetIds: gjson.New(targetIds),
			Status: input.Status, Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}
		if input.Id > 0 {
			result, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{Id: input.Id, TenantId: tenantId}).Data(data).Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected == 0 {
				return membermenu.MemberOperationInputError("member.notice_not_found")
			}
		} else {
			data.Id, data.TenantId, data.CreatedBy = noticeId, tenantId, bizctx.UserID(ctx)
			if _, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
				return err
			}
		}
		if input.Status == 1 {
			if err := syncMemberNoticeRecipientsTx(ctx, tx, tenantId, noticeId, targetType, targetIds); err != nil {
				return err
			}
			_, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{Id: noticeId, TenantId: tenantId}).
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

func (s *sMember) NoticeDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			root, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{TenantId: tenantId, Id: id}).Fields("id").LockUpdate().One()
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
			if _, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{Id: id, TenantId: tenantId}).
				Data(do.TenantMemberNotice{DeletedBy: bizctx.UserID(ctx), DeleteBatchId: batch}).Update(); err != nil {
				return err
			}
			if _, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{Id: id, TenantId: tenantId}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sMember) NoticeStatus(ctx context.Context, ids []int64, status int) error {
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
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var notices []entity.TenantMemberNotice
		query := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{TenantId: tenantId}).WhereIn("id", ids)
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

func (s *sMember) NoticeRecipientList(ctx context.Context, input *model.MemberNoticeRecipientInput) (*model.MemberNoticeRecipientOutput, error) {
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, input.Page, input.PageSize); err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.MemberNoticeRecipientOutput{Items: []model.MemberNoticeRecipientItem{}}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		query := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).As("r").LeftJoin("tenant_member m", "m.id=r.member_id AND m.tenant_id=r.tenant_id").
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
		return query.Fields("r.member_id,COALESCE(m.username,'') AS username,r.is_read,r.read_at,r.created_at").
			Order("r.created_at DESC, r.id DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&output.Items)
	})
	return output, err
}

func validatePortalMemberTx(ctx context.Context, tx gdb.TX, auth model.MemberPortalAuthenticatedInput, lock bool) (entity.TenantMember, error) {
	if auth.TenantId == "" || auth.MemberId <= 0 || auth.Username == "" || auth.SessionId == "" || auth.SessionVersion <= 0 {
		return entity.TenantMember{}, memberSessionExpiredError()
	}
	usable, err := memberTenantUsableIn(pgmodel.PublicTX(ctx, tx, dao.Tenant), auth.TenantId)
	if err != nil {
		return entity.TenantMember{}, err
	}
	if !usable {
		return entity.TenantMember{}, memberSessionExpiredError()
	}
	query := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: auth.MemberId, TenantId: auth.TenantId})
	if lock {
		query = query.LockUpdate()
	}
	var member entity.TenantMember
	if err := query.Scan(&member); err != nil && !pgmodel.IsNoRows(err) {
		return member, err
	}
	if !memberAvailable(member, time.Now()) || member.Username != auth.Username {
		return entity.TenantMember{}, memberSessionExpiredError()
	}
	version, err := systemsession.CurrentSessionVersionTx(ctx, tx, auth.TenantId, systemsession.SessionPrincipalMember, auth.MemberId)
	if err != nil && !pgmodel.IsNoRows(err) {
		return entity.TenantMember{}, err
	}
	if !systemsession.SessionVersionsMatch(version, auth.SessionVersion) {
		return entity.TenantMember{}, memberSessionExpiredError()
	}
	return member, nil
}

func memberSessionExpiredError() error {
	return inputerror.New(consts.CodeNotLoggedIn, "member.session_expired")
}

func (s *sMember) PortalUpdateProfile(ctx context.Context, input *model.MemberPortalUpdateProfileInput) error {
	if input == nil || !s.matchPortalMemberSession(ctx, input.TenantId, input.MemberId, input.SessionId, input.SessionVersion) {
		return memberSessionExpiredError()
	}
	birthday, err := parseMemberBirthday(input.Birthday)
	if err != nil {
		return err
	}
	return tenancy.Service().WithTenantContext(ctx, input.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, input.MemberPortalAuthenticatedInput, true)
		if err != nil {
			return err
		}
		// 门户没有头像上传入口，只能保留或清除现有头像。
		if err := validateMemberAvatarAttachment(ctx, tx, input.TenantId, input.AvatarAttachmentId, 0, member.AvatarAttachmentId); err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: input.MemberId, TenantId: input.TenantId}).
			Data(do.TenantMember{Nickname: input.Nickname,
				RealName: strings.TrimSpace(input.RealName), AvatarAttachmentId: nilMemberAvatarAttachmentId(input.AvatarAttachmentId), Gender: input.Gender}).Update(); err != nil {
			return err
		}
		_, err = dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: input.MemberId, TenantId: input.TenantId}).
			Data(struct {
				Birthday any `orm:"birthday"`
			}{Birthday: birthday}).Update()
		return err
	})
}

// 门户改密核对原密码的次数上限：同一会员 portalChangePasswordWindowSeconds 秒内最多 portalChangePasswordLimit 次，
// 与二次验证核对密码（reauth-password）相同。按会员计数，换新会话不会重置。
const (
	portalChangePasswordLimit         = 5
	portalChangePasswordWindowSeconds = 300
)

func (s *sMember) PortalChangePassword(ctx context.Context, input *model.MemberPortalChangePasswordInput) error {
	if input == nil || !s.matchPortalMemberSession(ctx, input.TenantId, input.MemberId, input.SessionId, input.SessionVersion) {
		return memberSessionExpiredError()
	}
	if err := systemcredential.ValidatePassword(ctx, input.NewPassword); err != nil {
		return err
	}
	// 计数在领取密码名额和 bcrypt 之前：被拒绝的尝试不再占用名额。
	if err := memberAuthRate(ctx, input.TenantId, "change-password", strconv.FormatInt(input.MemberId, 10), portalChangePasswordLimit, portalChangePasswordWindowSeconds); err != nil {
		return err
	}
	// 原密码核对通过后才哈希新密码；核对和哈希都在领取会员门户的密码名额之后进行，不占后台登录的名额。
	release, err := systemcredential.AcquireMemberPortalPasswordSlot(ctx)
	if err != nil {
		return err
	}
	defer release()
	err = tenancy.Service().WithTenantContext(ctx, input.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, input.MemberPortalAuthenticatedInput, true)
		if err != nil {
			return err
		}
		if bcrypt.CompareHashAndPassword([]byte(member.Password), []byte(input.OldPassword)) != nil {
			return inputerror.New(consts.CodePasswordWrong, "member.old_password_incorrect")
		}
		if input.NewPassword == input.OldPassword {
			return inputerror.Invalid("auth.new_password_same")
		}
		hash, err := systemcredential.HashPassword(input.NewPassword)
		if err != nil {
			return err
		}
		if err = setMemberPasswordTx(ctx, tx, input.TenantId, do.TenantMember{Id: member.Id, TenantId: input.TenantId}, input.NewPassword, hash, true, do.TenantMember{}); err != nil {
			return err
		}
		return systemsession.BumpMemberSessionVersionTx(ctx, tx, input.TenantId, member.Id)
	})
	if err == nil {
		membersessions.Cleanup(ctx, input.TenantId, input.MemberId)
	}
	return err
}

func memberTenantLocation(ctx context.Context, tenantId string) *time.Location {
	name := strings.TrimSpace(systemconfig.Config().RuntimeStringForTenant(ctx, tenantId, "system.timezone", ""))
	if name != "" {
		if location, err := time.LoadLocation(name); err == nil {
			return location
		}
	}
	return time.Local
}

func (s *sMember) PortalCheckin(ctx context.Context, auth model.MemberPortalAuthenticatedInput) (*model.MemberPortalCheckinOutput, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	location := memberTenantLocation(ctx, auth.TenantId)
	now := time.Now().In(location)
	date := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	reward := int64(systemconfig.Config().RuntimeIntForTenant(ctx, auth.TenantId, "member.checkinPoints", 1))
	if reward < 0 {
		reward = 0
	}
	output := &model.MemberPortalCheckinOutput{CheckedIn: true, CheckinDate: date.Format("2006-01-02"), RewardPoints: reward}
	err := tenancy.Service().WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, auth, true)
		if err != nil {
			return err
		}
		if _, err = dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Data(do.TenantMemberCheckin{Id: snowflake.GenID(), TenantId: auth.TenantId,
			MemberId: member.Id, CheckinDate: gtime.NewFromTime(date), RewardPoints: reward}).Insert(); err != nil {
			if isUniqueConstraint(err, "uk_tenant_member_checkin_day") {
				return membermenu.MemberOperationInputError("member.already_checked_in")
			}
			return err
		}
		after, err := addNonnegativeMemberAmount(member.Points, reward, memberPointsKeys)
		if err != nil {
			return err
		}
		if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: member.Id, TenantId: auth.TenantId}).
			Data(do.TenantMember{Points: after}).Update(); err != nil {
			return err
		}
		if reward > 0 {
			if _, err = dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Data(do.TenantMemberPointsLog{Id: snowflake.GenID(), TenantId: auth.TenantId,
				MemberId: member.Id, ChangeType: memberPointsChangeCheckin, Points: reward, Balance: after, Reason: memberPointsReasonCheckin}).Insert(); err != nil {
				return err
			}
		}
		output.Points = after
		return nil
	})
	return output, err
}

func (s *sMember) PortalCheckinStatus(ctx context.Context, auth model.MemberPortalAuthenticatedInput) (*model.MemberPortalCheckinStatusOutput, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	location := memberTenantLocation(ctx, auth.TenantId)
	now := time.Now().In(location)
	date := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	output := &model.MemberPortalCheckinStatusOutput{CheckinDate: date.Format("2006-01-02")}
	err := tenancy.Service().WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, auth, false)
		if err != nil {
			return err
		}
		output.Points = member.Points
		var row entity.TenantMemberCheckin
		if err := dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Where(do.TenantMemberCheckin{TenantId: auth.TenantId, MemberId: auth.MemberId,
			CheckinDate: gtime.NewFromTime(date)}).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		output.CheckedIn = row.Id > 0
		output.RewardPoints = row.RewardPoints
		return nil
	})
	return output, err
}

func (s *sMember) PortalPointsLogs(ctx context.Context, auth model.MemberPortalAuthenticatedInput, page, pageSize int) (*model.MemberPortalPointsLogOutput, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	output := &model.MemberPortalPointsLogOutput{Items: []model.MemberPointsLogItem{}}
	err := tenancy.Service().WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := validatePortalMemberTx(ctx, tx, auth, false); err != nil {
			return err
		}
		query := dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Where(do.TenantMemberPointsLog{TenantId: auth.TenantId, MemberId: auth.MemberId})
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var items []model.MemberPointsLogItem
		if err := query.Fields("id,member_id,change_type,points,balance,reason,created_at").Order("created_at DESC,id DESC").
			Limit((page-1)*pageSize, pageSize).Scan(&items); err != nil {
			return err
		}
		output.Items = localizeMemberPointsLogItems(ctx, items)
		return nil
	})
	return output, err
}

func (s *sMember) PortalBalanceLogs(ctx context.Context, auth model.MemberPortalAuthenticatedInput, page, pageSize int) (*model.MemberPortalBalanceLogOutput, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	output := &model.MemberPortalBalanceLogOutput{Items: []model.MemberBalanceLogItem{}}
	err := tenancy.Service().WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, auth, false)
		if err != nil {
			return err
		}
		output.Balance = member.Balance
		query := dao.TenantMemberBalanceLog.Ctx(ctx).TX(tx).Where(do.TenantMemberBalanceLog{TenantId: auth.TenantId, MemberId: auth.MemberId})
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		return query.Fields("id,member_id,change_type,amount,before_balance,after_balance,biz_no,reason,created_at").Order("created_at DESC,id DESC").
			Limit((page-1)*pageSize, pageSize).Scan(&output.Items)
	})
	return output, err
}

func (s *sMember) PortalNotices(ctx context.Context, auth model.MemberPortalAuthenticatedInput, page, pageSize int) (*model.MemberPortalNoticeOutput, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	output := &model.MemberPortalNoticeOutput{Items: []model.MemberPortalNoticeItem{}}
	err := tenancy.Service().WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := validatePortalMemberTx(ctx, tx, auth, false); err != nil {
			return err
		}
		query := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).As("r").InnerJoin("tenant_member_notice n", "n.id=r.notice_id AND n.tenant_id=r.tenant_id").
			Where("r.tenant_id", auth.TenantId).Where("r.member_id", auth.MemberId).Where("n.status", 1)
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var rows []struct {
			model.MemberPortalNoticeItem
			SourceKind string
			TextParams string
		}
		if err := query.Fields("n.id,n.title,n.content,n.source_kind,n.text_params,r.is_read,r.read_at,n.published_at").Order("n.published_at DESC,n.id DESC").
			Limit((page-1)*pageSize, pageSize).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			item := row.MemberPortalNoticeItem
			item.Title = memberNoticeText(ctx, row.SourceKind, item.Title, row.TextParams)
			item.Content = memberNoticeText(ctx, row.SourceKind, item.Content, row.TextParams)
			output.Items = append(output.Items, item)
		}
		return nil
	})
	return output, err
}

func (s *sMember) PortalNoticeRead(ctx context.Context, auth model.MemberPortalAuthenticatedInput, ids []int64) error {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return memberSessionExpiredError()
	}
	return tenancy.Service().WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := validatePortalMemberTx(ctx, tx, auth, false); err != nil {
			return err
		}
		// 只改还没读的：已读的保留第一次读到的时间，「全部已读」也不用每次把会员全部的收件记录重写一遍。
		query := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Where(do.TenantMemberNoticeRecipient{TenantId: auth.TenantId, MemberId: auth.MemberId, IsRead: false})
		if len(ids) > 0 {
			query = query.WhereIn("notice_id", batchids.UniqueInt64s(ids))
		}
		_, err := query.Data(do.TenantMemberNoticeRecipient{IsRead: true, ReadAt: gtime.Now()}).Update()
		return err
	})
}

func (s *sMember) PortalMenus(ctx context.Context, auth model.MemberPortalAuthenticatedInput) ([]model.MemberMenuItem, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	items := []model.MemberMenuItem{}
	err := tenancy.Service().WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, auth, false)
		if err != nil {
			return err
		}
		var rows []entity.TenantMemberMenu
		query := dao.TenantMemberMenu.Ctx(ctx).TX(tx).As("menu").Where("menu.tenant_id", auth.TenantId).Where("menu.status", 1)
		if member.GroupId > 0 {
			query = query.Where(`NOT EXISTS (SELECT 1 FROM tenant_member_group_menu any_map WHERE any_map.tenant_id=menu.tenant_id AND any_map.menu_id=menu.id AND any_map.deleted_at IS NULL)
				OR EXISTS (SELECT 1 FROM tenant_member_group_menu own_map WHERE own_map.tenant_id=menu.tenant_id AND own_map.menu_id=menu.id AND own_map.deleted_at IS NULL AND own_map.group_id=?)`, member.GroupId)
		} else {
			query = query.Where("NOT EXISTS (SELECT 1 FROM tenant_member_group_menu map WHERE map.tenant_id=menu.tenant_id AND map.menu_id=menu.id AND map.deleted_at IS NULL)")
		}
		if err = query.Order("menu.sort ASC,menu.id ASC").Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			items = append(items, model.MemberMenuItem{Id: row.Id, Pid: row.Pid, Name: row.Name, Path: row.Path, Icon: row.Icon,
				MenuType: row.MenuType, External: row.External, Status: row.Status, Sort: row.Sort})
		}
		return nil
	})
	return items, err
}

// memberUniqueConflictError 把账号名、联系电话的唯一冲突换成提示。已删除的会员保留期内也占用账号名和联系电话；
// 后台提示里说明这一点，方便到回收站查找，会员端只提示被占用。
func memberUniqueConflictError(err error, admin bool) error {
	switch {
	case isUniqueConstraint(err, "uk_tenant_member_username"):
		if admin {
			return inputerror.Invalid("member.username_taken_admin")
		}
		return inputerror.Invalid("member.username_taken")
	case isUniqueConstraint(err, "uk_tenant_member_phone"):
		if admin {
			return inputerror.Invalid("member.phone_taken_admin")
		}
		return inputerror.Invalid("member.phone_taken")
	}
	return err
}

func isUniqueConstraint(err error, constraint string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == "23505" && (constraint == "" || pqErr.Constraint == constraint)
}

// MenuSort 只允许完整、可编辑的同级记录重排。
func (s *sMember) MenuSort(ctx context.Context, pid int64, original, ids []int64) error {
	if !fieldpolicy.CanEdit(ctx, "member:menu", "sort") {
		return fieldpolicy.Denied()
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var check func(gdb.Record) error
		siblings := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberMenu{TenantId: tenant, Pid: pid}).Fields("id,sort")
		return pgmodel.Reorder(ctx, tx, tenant, "tenant_member_menu", pid, original, ids, siblings, check, func(id int64, position int) error {
			result, err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberMenu{Id: id, TenantId: tenant, Pid: pid}).Data(do.TenantMemberMenu{Sort: position, UpdatedBy: bizctx.UserID(ctx)}).Update()
			return pgmodel.RequireAffected(result, err, 1, "data.changed")
		})
	})
}
