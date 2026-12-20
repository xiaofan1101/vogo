package member

import (
	"context"
	"strings"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/audituser"
	membermenu "vogo/internal/service/member/menuaccess"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

func (s *MemberService) MenuList(ctx context.Context) ([]model.MemberMenuItem, error) {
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

func (s *MemberService) MenuCreate(ctx context.Context, input *model.MemberMenuCreateInput) (int64, error) {

	if input.Pid < 0 {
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
	menuId := snowflake.GenID()

	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if lockErr := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), "tenant_member_menu"); lockErr != nil {
			return lockErr
		}

		moved := true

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

		data.Id, data.TenantId, data.CreatedBy = menuId, tenantId, bizctx.UserID(ctx)
		_, err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
	return menuId, err
}

func (s *MemberService) MenuUpdate(ctx context.Context, input *model.MemberMenuUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}

	if input.Pid < 0 {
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

	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if lockErr := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), "tenant_member_menu"); lockErr != nil {
			return lockErr
		}

		if input.Pid == input.Id {
			return membermenu.MemberOperationInputError("member.menu_self_parent")
		}
		moved := false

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
				if parent.Id == input.Id {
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

		result, err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberMenu{Id: input.Id, TenantId: tenantId}).Data(data).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return membermenu.MemberOperationInputError("member.menu_not_found")
		}
		return nil
	})
	return menuId, err
}

func (s *MemberService) MenuDelete(ctx context.Context, ids []int64) error {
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

func (s *MemberService) MenuStatus(ctx context.Context, ids []int64, status int) error {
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

// MenuSort 只允许完整、可编辑的同级记录重排。
func (s *MemberService) MenuSort(ctx context.Context, pid int64, original, ids []int64) error {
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
