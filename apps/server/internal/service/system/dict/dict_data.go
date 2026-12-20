package dict

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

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
	"vogo/internal/service/audituser"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type DictDataService struct{}

func NewDictDataService() *DictDataService { return &DictDataService{} }

// List 获取字典数据分页列表
func (s *DictDataService) List(ctx context.Context, req *model.DictDataListInput) (*model.DictDataListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	filters, err := listfilter.Prepare(ctx, nil, tenant, "dictData", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	query := func(ctx context.Context, tx gdb.TX, scope string) *gdb.Model {
		model := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: scope})
		if req.DictType != "" {
			model = model.Where("dict_type", req.DictType)
		}
		model = applyDictTextKeyword(ctx, model, "label", req.Label)
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		model = createdRange.Apply(model, "created_at")
		if req.Value != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "value ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Value)))
		}
		return filters.Apply(model)
	}
	page := func(ctx context.Context, tx gdb.TX, scope string, output *model.DictDataListOutput) error {
		total, err := query(ctx, tx, scope).Count()
		if err != nil {
			return err
		}
		output.Total = total
		return query(ctx, tx, scope).
			Fields("id,dict_type,label,value,css_class,list_class,is_default,status,sort,remark,created_by,updated_by,created_at,updated_at").
			Order(listfilter.Order(ctx, "dictData", "", "sort ASC, id ASC")).Limit((req.Page-1)*req.PageSize, req.PageSize).Scan(&output.Items)
	}
	output := &model.DictDataListOutput{Items: []model.DictDataItem{}}
	err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if req.DictType == "" {
			return fillDictDataAudit(ctx, tx, tenant, output, page)
		}
		own, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: tenant, Type: req.DictType}).Fields("id,is_builtin").One()
		if err != nil {
			return err
		}
		if !own.IsEmpty() || tenant == consts.DefaultTenantId {
			output.Builtin = own["is_builtin"].Bool()
			return fillDictDataAudit(ctx, tx, tenant, output, page)
		}
		return inheritedDictDataTx(ctx, tx, req.DictType, output, page)
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

// inheritedDictDataTx 租户没有这个编码的字典时，展示继承的启用平台字典，只读，不暴露平台账号的创建人信息。
func inheritedDictDataTx(ctx context.Context, tx gdb.TX, dictType string, output *model.DictDataListOutput, page func(context.Context, gdb.TX, string, *model.DictDataListOutput) error) error {
	if err := withPlatformDictScopeTx(ctx, tx, func(ctx context.Context, nested gdb.TX) error {
		platform, err := dao.SysDictType.Ctx(ctx).TX(nested).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: dictType, Status: consts.StatusEnabled}).Fields("id,is_builtin").One()
		if err != nil || platform.IsEmpty() {
			return err
		}
		output.Inherited, output.Builtin = true, platform["is_builtin"].Bool()
		return page(ctx, nested, consts.DefaultTenantId, output)
	}); err != nil {
		return err
	}
	for index := range output.Items {
		output.Items[index].AuditInfo = model.AuditInfo{}
	}
	return nil
}

// fillDictDataAudit 读取本租户的一页字典项并补全创建人、修改人。
func fillDictDataAudit(ctx context.Context, tx gdb.TX, tenant string, output *model.DictDataListOutput, page func(context.Context, gdb.TX, string, *model.DictDataListOutput) error) error {
	if err := page(ctx, tx, tenant, output); err != nil {
		return err
	}
	return audituser.Fill(ctx, tenant, output.Items, func(item *model.DictDataItem) *model.AuditInfo {
		return &item.AuditInfo
	})
}

// Create 新增字典数据
func (s *DictDataService) Create(ctx context.Context, req *model.DictDataCreateInput) error {
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		return createDictDataTx(ctx, tx, req)
	}))
}

// Update 修改字典数据
func (s *DictDataService) Update(ctx context.Context, req *model.DictDataUpdateInput) error {
	if req.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		return updateDictDataTx(ctx, tx, req)
	}))
}

// createDictDataTx 在调用方事务里新建字典项；调用方负责提交后清字典缓存。
func createDictDataTx(ctx context.Context, tx gdb.TX, req *model.DictDataCreateInput) error {
	// 锁住字典类型后检查，同一类型的并发保存依次进行。
	if err := relations.LockDictionaryTypeTx(ctx, tx, req.DictType); err != nil {
		return err
	}
	if err := ensureCreateDictValueUniqueTx(ctx, tx, req); err != nil {
		return err
	}
	position, orderErr := pgmodel.ManualOrder(dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx), DictType: req.DictType}), req.Sort, true, 0)
	if orderErr != nil {
		return orderErr
	}
	if err := ensureBuiltinDictItemEditTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), int64(0), req.DictType, req.Value, req.Status); err != nil {
		return err
	}

	_, err := dao.SysDictData.Ctx(ctx).TX(tx).Data(do.SysDictData{
		Id:        snowflake.GenID(),
		TenantId:  bizctx.TenantIDOrDefault(ctx),
		DictType:  req.DictType,
		Label:     req.Label,
		Value:     req.Value,
		CssClass:  req.CssClass,
		ListClass: req.ListClass,
		IsDefault: req.IsDefault,
		Status:    req.Status,
		Sort:      position,
		Remark:    req.Remark,
		CreatedBy: bizctx.UserID(ctx),
	}).Insert()
	return err
}

// updateDictDataTx 在调用方事务里修改字典项；调用方负责提交后清字典缓存。
func updateDictDataTx(ctx context.Context, tx gdb.TX, req *model.DictDataUpdateInput) error {
	// 锁住字典类型后检查，同一类型的并发保存依次进行。
	if err := relations.LockDictionaryTypeTx(ctx, tx, req.DictType); err != nil {
		return err
	}
	if err := ensureUpdateDictValueUniqueTx(ctx, tx, req); err != nil {
		return err
	}
	position, orderErr := pgmodel.ManualOrder(dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx), DictType: req.DictType}), req.Sort, false, 0)
	if orderErr != nil {
		return orderErr
	}
	if err := ensureBuiltinDictItemEditTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), req.Id, req.DictType, req.Value, req.Status); err != nil {
		return err
	}

	current, err := dao.SysDictData.Ctx(ctx).TX(tx).
		Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx), Id: req.Id}).Fields("label").One()
	if err != nil {
		return err
	}
	result, err := dao.SysDictData.Ctx(ctx).TX(tx).
		Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Where("id", req.Id).
		Data(do.SysDictData{
			DictType:  req.DictType,
			Label:     i18n.KeepSeedKey(current["label"].String(), req.Label),
			Value:     req.Value,
			CssClass:  req.CssClass,
			ListClass: req.ListClass,
			IsDefault: req.IsDefault,
			Status:    req.Status,
			Sort:      position,
			Remark:    req.Remark,
			UpdatedBy: bizctx.UserID(ctx),
		}).
		Update()
	return pgmodel.RequireAffected(result, err, 1, "dict.item_not_found")
}

// ensureCreateDictValueUniqueTx 字典值在同一字典类型内唯一。
func ensureCreateDictValueUniqueTx(ctx context.Context, tx gdb.TX, req *model.DictDataCreateInput) error {
	query := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx), DictType: req.DictType, Value: req.Value})

	count, err := query.Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("dict.value_exists")
	}
	return nil
}

// ensureUpdateDictValueUniqueTx 字典值在同一字典类型内唯一。
func ensureUpdateDictValueUniqueTx(ctx context.Context, tx gdb.TX, req *model.DictDataUpdateInput) error {
	query := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx), DictType: req.DictType, Value: req.Value})

	query = query.WhereNot("id", req.Id)

	count, err := query.Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("dict.value_exists")
	}
	return nil
}

// Delete 删除字典数据
func (s *DictDataService) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		if err := ensureDictItemsNotBuiltinTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), ids); err != nil {
			return err
		}
		for _, id := range ids {
			if err := relations.SoftDeleteNaturalChildTx(ctx, tx, "sys_dict_data", id); err != nil {
				return err
			}
		}
		return nil
	}))
}

// SetStatus 修改字典数据状态
func (s *DictDataService) SetStatus(ctx context.Context, ids []int64, status int) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		if status != consts.StatusEnabled {
			if err := ensureDictItemsNotBuiltinTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), ids); err != nil {
				return err
			}
		}
		result, err := dao.SysDictData.Ctx(ctx).TX(tx).
			Where(do.SysDictData{TenantId: bizctx.TenantIDOrDefault(ctx)}).
			WhereIn("id", ids).
			Data(do.SysDictData{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
			Update()
		return pgmodel.RequireAffected(result, err, len(ids), "dict.item_not_found")
	}))
}
