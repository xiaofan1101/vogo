package dict

import (
	"cmp"
	"context"
	"slices"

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

type DictTypeService struct{}

func NewDictTypeService() *DictTypeService { return &DictTypeService{} }

// List 获取字典类型分页列表
func (s *DictTypeService) List(ctx context.Context, req *model.DictTypeListInput) (*model.DictTypeListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	filters, err := listfilter.Prepare(ctx, nil, tenant, "dictType", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	query := func(ctx context.Context, tx gdb.TX, scope string) *gdb.Model {
		model := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: scope})
		model = applyDictTextKeyword(ctx, model, "name", req.Name)
		if req.Type != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "type ILIKE ?"), pgmodel.LikeContains(req.Type))
		}
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		return filters.Apply(createdRange.Apply(model, "created_at"))
	}
	scan := func(model *gdb.Model, items *[]model.DictTypeItem) error {
		return model.Fields("id,name,type,status,remark,is_builtin,created_by,updated_by,created_at,updated_at").
			Order(listfilter.Order(ctx, "dictType", "", "type ASC, id ASC")).Scan(items)
	}
	output := &model.DictTypeListOutput{Items: []model.DictTypeItem{}}
	err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if tenant == consts.DefaultTenantId {
			total, err := query(ctx, tx, tenant).Count()
			if err != nil {
				return err
			}
			output.Total = total
			if err := scan(query(ctx, tx, tenant).Limit((req.Page-1)*req.PageSize, req.PageSize), &output.Items); err != nil {
				return err
			}
		} else {
			merged, err := tenantDictTypesWithPlatformTx(ctx, tx, tenant, query, scan)
			if err != nil {
				return err
			}
			output.Total = len(merged)
			from := min((req.Page-1)*req.PageSize, len(merged))
			output.Items = merged[from:min(from+req.PageSize, len(merged))]
		}
		return audituser.Fill(ctx, tenant, output.Items, func(item *model.DictTypeItem) *model.AuditInfo {
			return &item.AuditInfo
		})
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

// tenantDictTypesWithPlatformTx 返回租户自己的字典类型，以及租户没有同编码类型、继承的启用平台字典。
// 字典类型数量很少，合并后在内存中分页。
func tenantDictTypesWithPlatformTx(
	ctx context.Context, tx gdb.TX, tenant string,
	query func(context.Context, gdb.TX, string) *gdb.Model,
	scan func(*gdb.Model, *[]model.DictTypeItem) error,
) ([]model.DictTypeItem, error) {
	var own []model.DictTypeItem
	if err := scan(query(ctx, tx, tenant), &own); err != nil {
		return nil, err
	}
	codes, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: tenant}).Fields("type").Array()
	if err != nil {
		return nil, err
	}
	overridden := make(map[string]bool, len(codes))
	for _, code := range codes {
		overridden[code.String()] = true
	}
	var platform []model.DictTypeItem
	if err := withPlatformDictScopeTx(ctx, tx, func(ctx context.Context, nested gdb.TX) error {
		return scan(query(ctx, nested, consts.DefaultTenantId).Where("status", consts.StatusEnabled), &platform)
	}); err != nil {
		return nil, err
	}
	merged := own
	for _, item := range platform {
		if overridden[item.Type] {
			continue
		}
		// 平台字典只读，不暴露平台账号的创建人信息。
		item.Inherited, item.AuditInfo = true, model.AuditInfo{}
		merged = append(merged, item)
	}
	slices.SortStableFunc(merged, func(a, b model.DictTypeItem) int {
		if a.Type != b.Type {
			return cmp.Compare(a.Type, b.Type)
		}
		return cmp.Compare(a.Id, b.Id)
	})
	if listfilter.Descending(ctx, "dictType") {
		slices.Reverse(merged)
	}
	return merged, nil
}

// Create 新增字典类型
func (s *DictTypeService) Create(ctx context.Context, req *model.DictTypeCreateInput) error {
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		return createDictTypeTx(ctx, tx, req)
	}))
}

// Update 修改字典类型
func (s *DictTypeService) Update(ctx context.Context, req *model.DictTypeUpdateInput) error {
	if req.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		return updateDictTypeTx(ctx, tx, req)
	}))
}

// createDictTypeTx 在调用方事务里新建字典类型；调用方负责提交后清字典缓存。
func createDictTypeTx(ctx context.Context, tx gdb.TX, req *model.DictTypeCreateInput) error {
	if err := ensureDictTypeCodeAllowed(bizctx.TenantIDOrDefault(ctx), req.Type); err != nil {
		return err
	}
	duplicate, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx), Type: req.Type}).
		WhereNot("id", int64(0)).Count()
	if err != nil {
		return err
	}
	if duplicate > 0 {
		return inputerror.Invalid("dict.type_code_exists")
	}

	_, err = dao.SysDictType.Ctx(ctx).TX(tx).Data(do.SysDictType{
		Id:        snowflake.GenID(),
		TenantId:  bizctx.TenantIDOrDefault(ctx),
		Name:      req.Name,
		Type:      req.Type,
		Status:    req.Status,
		Remark:    req.Remark,
		CreatedBy: bizctx.UserID(ctx),
	}).Insert()
	return err
}

// updateDictTypeTx 在调用方事务里修改字典类型；调用方负责提交后清字典缓存。
func updateDictTypeTx(ctx context.Context, tx gdb.TX, req *model.DictTypeUpdateInput) error {
	if err := ensureDictTypeCodeAllowed(bizctx.TenantIDOrDefault(ctx), req.Type); err != nil {
		return err
	}
	duplicate, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx), Type: req.Type}).
		WhereNot("id", req.Id).Count()
	if err != nil {
		return err
	}
	if duplicate > 0 {
		return inputerror.Invalid("dict.type_code_exists")
	}

	row, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx), Id: req.Id}).Fields("id,type,is_builtin,name,remark").LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return inputerror.Invalid("dict.type_not_found")
	}
	if row["is_builtin"].Bool() && (row["type"].String() != req.Type || req.Status != consts.StatusEnabled) {
		return inputerror.Invalid("dict.builtin_code_locked")
	}
	if row["type"].String() != req.Type {
		if err := relations.ValidateNaturalKeyReferences(ctx, tx, "sys_dict_type", req.Id); err != nil {
			return err
		}
	}

	_, err = dao.SysDictType.Ctx(ctx).TX(tx).
		Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Where("id", req.Id).
		Data(do.SysDictType{
			Name:      i18n.KeepSeedKey(row["name"].String(), req.Name),
			Type:      req.Type,
			Status:    req.Status,
			Remark:    i18n.KeepSeedKey(row["remark"].String(), req.Remark),
			UpdatedBy: bizctx.UserID(ctx),
		}).
		Update()
	return err
}

// Delete 删除字典类型
func (s *DictTypeService) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			root := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx), Id: id})
			row, err := root.Fields("id,is_builtin").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				return inputerror.Invalid("dict.type_not_found")
			}
			if row["is_builtin"].Bool() {
				return inputerror.Invalid("dict.builtin_cannot_delete")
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
func (s *DictTypeService) SetStatus(ctx context.Context, ids []int64, status int) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		if status != consts.StatusEnabled {
			builtin, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx), IsBuiltin: true}).WhereIn("id", ids).Count()
			if err != nil {
				return err
			}
			if builtin > 0 {
				return inputerror.Invalid("dict.builtin_cannot_disable")
			}
		}
		result, err := dao.SysDictType.Ctx(ctx).TX(tx).
			Where(do.SysDictType{TenantId: bizctx.TenantIDOrDefault(ctx)}).
			WhereIn("id", ids).
			Data(do.SysDictType{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
			Update()
		return pgmodel.RequireAffected(result, err, len(ids), "dict.not_found")
	}))
}
