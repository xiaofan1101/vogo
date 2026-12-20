package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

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
	"vogo/internal/service/audituser"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

func (s *MemberService) LevelList(ctx context.Context, req *model.MemberLevelListInput) (*model.MemberLevelListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "memberLevel", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.TenantMemberLevel.Ctx(ctx).Where(do.TenantMemberLevel{TenantId: tenantId})
		if req.Keyword != "" {
			keyword := pgmodel.LikeContains(strings.TrimSpace(req.Keyword))
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "(name ILIKE ? OR code ILIKE ?)"), keyword, keyword)
		}
		if req.Status >= 0 {
			model = model.Where("status", req.Status)
		}
		model = createdRange.Apply(model, "created_at")
		return model
	}
	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.MemberLevelItem
	if err := buildModel().
		Fields("id, name, code, points_min, discount, status, remark, created_by, updated_by, created_at, updated_at").
		Order(listfilter.Order(ctx, "memberLevel", "", "points_min ASC, id ASC")).
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.MemberLevelItem{}
	}
	if err := audituser.Fill(ctx, tenantId, items, func(item *model.MemberLevelItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &model.MemberLevelListOutput{Items: items, Total: total}, nil
}

func (s *MemberService) LevelCreate(ctx context.Context, req *model.MemberLevelCreateInput) error {
	if err := validateMemberLevelValues(req.PointsMin, req.Discount, req.Status); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	code := normalizeMemberIdentity(req.Code)

	_, err := dao.TenantMemberLevel.Ctx(ctx).Data(do.TenantMemberLevel{
		Id:        snowflake.GenID(),
		TenantId:  tenantId,
		Name:      req.Name,
		Code:      code,
		PointsMin: req.PointsMin,
		Discount:  req.Discount,
		Status:    req.Status,
		Remark:    req.Remark,
		CreatedBy: userId,
	}).Insert()
	return err
}

func (s *MemberService) LevelUpdate(ctx context.Context, req *model.MemberLevelUpdateInput) error {
	if req.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	if err := validateMemberLevelValues(req.PointsMin, req.Discount, req.Status); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	code := normalizeMemberIdentity(req.Code)

	result, err := dao.TenantMemberLevel.Ctx(ctx).
		Where(do.TenantMemberLevel{Id: req.Id, TenantId: tenantId}).
		Data(do.TenantMemberLevel{
			Name:      req.Name,
			Code:      code,
			PointsMin: req.PointsMin,
			Discount:  req.Discount,
			Status:    req.Status,
			Remark:    req.Remark,
			UpdatedBy: userId,
		}).
		Update()
	return pgmodel.RequireAffected(result, err, 1, "data.changed")
}

func (s *MemberService) LevelDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			var level struct {
				Id int64 `json:"id"`
			}
			if err := dao.TenantMemberLevel.Ctx(ctx).TX(tx).Fields("id").
				Where(do.TenantMemberLevel{Id: id, TenantId: tenantId}).LockUpdate().Scan(&level); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if level.Id == 0 {
				continue
			}
			// 只看有没有会员在用，不数有多少：等级下有几十万会员时数一遍要近 1 秒。
			inUse, err := dao.TenantMember.Ctx(ctx).TX(tx).
				Where(do.TenantMember{TenantId: tenantId, LevelId: id}).Exist()
			if err != nil {
				return err
			}
			if inUse {
				return inputerror.New(consts.CodeParamInvalid, "member.level_in_use")
			}
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "tenant_member_level", id, true); err != nil {
				return err
			}
			// 回收站里的会员不占用等级，但不会被彻底删除，之后可能由后台或本人恢复：一并改为无等级，
			// 免得恢复后指向已删除的等级。
			if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().
				Where(do.TenantMember{TenantId: tenantId, LevelId: id}).WhereNotNull("deleted_at").
				Data(do.TenantMember{LevelId: nilMemberLevelId(0)}).Update(); err != nil {
				return err
			}
			if _, err = dao.TenantMemberLevel.Ctx(ctx).TX(tx).
				Where(do.TenantMemberLevel{Id: id, TenantId: tenantId}).
				Data(do.TenantMemberLevel{DeletedBy: userId}).Update(); err != nil {
				return err
			}
			if _, err = dao.TenantMemberLevel.Ctx(ctx).TX(tx).
				Where(do.TenantMemberLevel{Id: id, TenantId: tenantId}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *MemberService) LevelStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "member.level_status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	result, err := dao.TenantMemberLevel.Ctx(ctx).
		Where(do.TenantMemberLevel{TenantId: tenantId}).WhereIn("id", ids).
		Data(do.TenantMemberLevel{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
		return inputerror.New(consts.CodeParamInvalid, "member.levels_partially_missing")
	}
	return nil
}
