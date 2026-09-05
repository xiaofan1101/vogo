package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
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
	buildModel := func() *gdb.Model {
		model := dao.SysDictType.Ctx(ctx).Where(do.SysDictType{TenantId: tenantIdFromContext(ctx)})
		if req.Name != "" {
			model = model.Where("name ILIKE ?", "%"+req.Name+"%")
		}
		if req.Type != "" {
			model = model.Where("type ILIKE ?", "%"+req.Type+"%")
		}
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		return model
	}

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
	if err := audituser.Fill(ctx, tenantIdFromContext(ctx), result, func(item *model.DictTypeItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.DictTypeListOutput{Items: result, Total: total}, nil
}

// Edit 创建或更新字典类型
func (s *sDictType) Edit(ctx context.Context, req *model.DictTypeEditInput) error {
	if req.Id > 0 {
		_, err := dao.SysDictType.Ctx(ctx).
			Where(do.SysDictType{TenantId: tenantIdFromContext(ctx)}).
			Where("id", req.Id).
			Data(do.SysDictType{
				Name:      req.Name,
				Type:      req.Type,
				Status:    req.Status,
				Sort:      req.Sort,
				Remark:    req.Remark,
				UpdatedBy: userIdFromContext(ctx),
			}).
			Update()
		return err
	}

	_, err := dao.SysDictType.Ctx(ctx).Data(do.SysDictType{
		Id:        utility.GenID(),
		TenantId:  tenantIdFromContext(ctx),
		Name:      req.Name,
		Type:      req.Type,
		Status:    req.Status,
		Sort:      req.Sort,
		Remark:    req.Remark,
		CreatedBy: userIdFromContext(ctx),
	}).Insert()
	return err
}

// Delete 删除字典类型
func (s *sDictType) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := dao.SysDictType.Ctx(ctx).
			Where(do.SysDictType{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Data(do.SysDictType{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysDictType.Ctx(ctx).
			Where(do.SysDictType{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

// SetStatus 修改字典类型状态
func (s *sDictType) SetStatus(ctx context.Context, ids []int64, status int) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	_, err = dao.SysDictType.Ctx(ctx).
		Where(do.SysDictType{TenantId: tenantIdFromContext(ctx)}).
		WhereIn("id", ids).
		Data(do.SysDictType{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	return err
}
