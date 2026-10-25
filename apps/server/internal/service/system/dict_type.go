package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/fieldpolicy"
	"vogo/internal/inputerror"
	"vogo/internal/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/relations"
	"vogo/internal/service/audituser"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

type sDictType struct{}

var dictTypeService = &sDictType{}

func DictType() *sDictType {
	return dictTypeService
}

// List 获取字典类型分页列表
func (s *sDictType) List(ctx context.Context, req *model.DictTypeListInput) (*model.DictTypeListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "dictType", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.SysDictType.Ctx(ctx).Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx)})
		if req.Name != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ?"), "%"+req.Name+"%")
		}
		if req.Type != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "type ILIKE ?"), "%"+req.Type+"%")
		}
		if req.Status > 0 {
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

	var result []model.DictTypeItem
	if err := buildModel().
		Fields("id,name,type,status,sort,remark,created_by,updated_by,created_at,updated_at").
		Order("sort ASC, id ASC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.DictTypeItem{}
	}
	if err := audituser.Fill(ctx, bizctx.TenantIDOrDefault(ctx), result, func(item *model.DictTypeItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.DictTypeListOutput{Items: result, Total: total}, nil
}

// Edit 创建或更新字典类型
func (s *sDictType) Edit(ctx context.Context, req *model.DictTypeEditInput) error {
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		if req.Id > 0 {
			row, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx), Id: req.Id}).Fields("id,type").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				return inputerror.Invalid("字典类型不存在")
			}
			if row["type"].String() != req.Type {
				if err := relations.ValidateDeletedDataReferences(ctx, tx, "sys_dict_type", req.Id, false); err != nil {
					return err
				}
			}

			_, err = dao.SysDictType.Ctx(ctx).TX(tx).
				Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx)}).
				Where("id", req.Id).
				Data(do.SysDictType{
					Name:      req.Name,
					Type:      req.Type,
					Status:    req.Status,
					Sort:      req.Sort,
					Remark:    req.Remark,
					UpdatedBy: bizctx.UserID(ctx),
				}).
				Update()
			return err
		}

		_, err := dao.SysDictType.Ctx(ctx).TX(tx).Data(do.SysDictType{
			Id:        utility.GenID(),
			TenantId:  bizctx.TenantIDOrDefault(ctx),
			Name:      req.Name,
			Type:      req.Type,
			Status:    req.Status,
			Sort:      req.Sort,
			Remark:    req.Remark,
			CreatedBy: bizctx.UserID(ctx),
		}).Insert()
		return err
	}))
}

// Delete 删除字典类型
func (s *sDictType) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			root := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx), Id: id})
			row, err := root.Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				return inputerror.Invalid("字典类型不存在")
			}
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "sys_dict_type", id, true); err != nil {
				return err
			}
			if _, err := root.Data(do.SysDictType{DeletedBy: bizctx.UserID(ctx)}).Update(); err != nil {
				return err
			}
			if _, err := root.Delete(); err != nil {
				return err
			}
		}
		return nil
	}))
}

// SetStatus 修改字典类型状态
func (s *sDictType) SetStatus(ctx context.Context, ids []int64, status int) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysDictType.Ctx(ctx).TX(tx).
			Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx)}).
			WhereIn("id", ids).
			Data(do.SysDictType{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
			Update()
		return err
	}))
}
