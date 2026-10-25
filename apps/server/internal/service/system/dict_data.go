package system

import (
	"context"
	"strings"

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

type sDictData struct{}

var dictDataService = &sDictData{}

func DictData() *sDictData {
	return dictDataService
}

// List 获取字典数据分页列表
func (s *sDictData) List(ctx context.Context, req *model.DictDataListInput) (*model.DictDataListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "dictData", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.SysDictData.Ctx(ctx).Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx)})
		if req.DictType != "" {
			model = model.Where("dict_type", req.DictType)
		}
		if req.Label != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "label ILIKE ?"), "%"+req.Label+"%")
		}
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		model = createdRange.Apply(model, "created_at")
		if req.Value != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "value ILIKE ?"), "%"+strings.TrimSpace(req.Value)+"%")
		}
		return model
	}

	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize

	var result []model.DictDataItem
	if err := buildModel().
		Fields("id,dict_type,label,value,css_class,list_class,is_default,status,sort,remark,created_by,updated_by,created_at,updated_at").
		Order("sort ASC, id ASC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.DictDataItem{}
	}
	if err := audituser.Fill(ctx, bizctx.TenantIDOrDefault(ctx), result, func(item *model.DictDataItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.DictDataListOutput{Items: result, Total: total}, nil
}

// Edit 创建或更新字典数据
func (s *sDictData) Edit(ctx context.Context, req *model.DictDataEditInput) error {
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		// 锁住字典类型后检查，同一类型的并发保存依次进行。
		if err := relations.LockDictionaryTypeTx(ctx, tx, req.DictType); err != nil {
			return err
		}
		if err := ensureDictValueUniqueTx(ctx, tx, req); err != nil {
			return err
		}
		if req.Id > 0 {
			_, err := dao.SysDictData.Ctx(ctx).TX(tx).
				Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx)}).
				Where("id", req.Id).
				Data(do.SysDictData{
					DictType:  req.DictType,
					Label:     req.Label,
					Value:     req.Value,
					CssClass:  req.CssClass,
					ListClass: req.ListClass,
					IsDefault: req.IsDefault,
					Status:    req.Status,
					Sort:      req.Sort,
					Remark:    req.Remark,
					UpdatedBy: bizctx.UserID(ctx),
				}).
				Update()
			return err
		}

		_, err := dao.SysDictData.Ctx(ctx).TX(tx).Data(do.SysDictData{
			Id:        utility.GenID(),
			TenantId:  bizctx.TenantIDOrDefault(ctx),
			DictType:  req.DictType,
			Label:     req.Label,
			Value:     req.Value,
			CssClass:  req.CssClass,
			ListClass: req.ListClass,
			IsDefault: req.IsDefault,
			Status:    req.Status,
			Sort:      req.Sort,
			Remark:    req.Remark,
			CreatedBy: bizctx.UserID(ctx),
		}).Insert()
		return err
	}))
}

// ensureDictValueUniqueTx 字典值在同一字典类型内唯一。
func ensureDictValueUniqueTx(ctx context.Context, tx gdb.TX, req *model.DictDataEditInput) error {
	query := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx), DictType: req.DictType, Value: req.Value})
	if req.Id > 0 {
		query = query.WhereNot("id", req.Id)
	}
	count, err := query.Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("字典值已存在")
	}
	return nil
}

// Delete 删除字典数据
func (s *sDictData) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := relations.SoftDeleteNaturalChildTx(ctx, tx, "sys_dict_data", id); err != nil {
				return err
			}
		}
		return nil
	}))
}

// SetStatus 修改字典数据状态
func (s *sDictData) SetStatus(ctx context.Context, ids []int64, status int) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysDictData.Ctx(ctx).TX(tx).
			Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx)}).
			WhereIn("id", ids).
			Data(do.SysDictData{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
			Update()
		return err
	}))
}
