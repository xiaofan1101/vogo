package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
)

const (
	dictImportMaxTypes = 100
	dictImportMaxItems = 1000
	// dictImportMaxTotalItems 是单次导入的字典项总数上限；导入在一个事务里完成，避免长时间锁表。
	dictImportMaxTotalItems = 2000
)

// Export 导出本租户的字典及其全部字典项；继承的平台字典不在本租户，不会导出。
func (s *sDictType) Export(ctx context.Context, ids []int64) (*model.DictTransfer, error) {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return nil, err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	result := &model.DictTransfer{Dictionaries: []model.DictTransferType{}}
	err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var types []entity.SysDictType
		if err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: tenant}).WhereIn("id", ids).
			OrderAsc("sort").OrderAsc("id").Scan(&types); err != nil {
			return err
		}
		if len(types) == 0 {
			return inputerror.Invalid("请选择本租户的字典")
		}
		codes := make([]string, 0, len(types))
		for _, item := range types {
			codes = append(codes, item.Type)
		}
		var items []entity.SysDictData
		if err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: tenant}).WhereIn("dict_type", codes).
			OrderAsc("sort").OrderAsc("id").Scan(&items); err != nil {
			return err
		}
		byType := make(map[string][]model.DictTransferItem, len(types))
		for _, item := range items {
			byType[item.DictType] = append(byType[item.DictType], model.DictTransferItem{
				Label: item.Label, Value: item.Value, CssClass: item.CssClass, ListClass: item.ListClass,
				IsDefault: item.IsDefault, Status: item.Status, Sort: item.Sort, Remark: item.Remark,
			})
		}
		for _, item := range types {
			result.Dictionaries = append(result.Dictionaries, model.DictTransferType{
				Type: item.Type, Name: item.Name, Status: item.Status, Sort: item.Sort, Remark: item.Remark,
				Items: append([]model.DictTransferItem{}, byType[item.Type]...),
			})
		}
		return nil
	})
	return result, err
}

// Import 按编码新建或更新字典、按值新建或更新字典项，沿用逐条编辑的全部校验；
// 文件里没有的字典项保持不变。任一条不通过时整个文件都不生效，提交后清一次字典缓存。
func (s *sDictType) Import(ctx context.Context, data *model.DictTransfer) (model.DictImportResult, error) {
	var result model.DictImportResult
	if err := validateDictTransfer(ctx, data); err != nil {
		return result, err
	}
	err := invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		for _, dictionary := range data.Dictionaries {
			if err := importDictTypeTx(ctx, tx, dictionary); err != nil {
				return err
			}
			result.Types++
			result.Items += len(dictionary.Items)
		}
		return nil
	}))
	if err != nil {
		return model.DictImportResult{}, err
	}
	return result, nil
}

func validateDictTransfer(ctx context.Context, data *model.DictTransfer) error {
	if data == nil || len(data.Dictionaries) == 0 {
		return inputerror.Invalid("导入文件里没有字典")
	}
	if len(data.Dictionaries) > dictImportMaxTypes {
		return inputerror.Invalid("单次最多导入 100 个字典")
	}
	total := 0
	for _, dictionary := range data.Dictionaries {
		total += len(dictionary.Items)
	}
	if total > dictImportMaxTotalItems {
		return inputerror.Invalid("单次最多导入 2000 个字典项，请分批导入")
	}
	seenTypes := make(map[string]struct{}, len(data.Dictionaries))
	for _, dictionary := range data.Dictionaries {
		if err := g.Validator().Data(dictionary).Run(ctx); err != nil {
			return inputerror.Invalid(dictionary.Type + "：" + err.FirstError().Error())
		}
		if _, ok := seenTypes[dictionary.Type]; ok {
			return inputerror.Invalid("导入文件里字典编码重复：" + dictionary.Type)
		}
		seenTypes[dictionary.Type] = struct{}{}
		if len(dictionary.Items) > dictImportMaxItems {
			return inputerror.Invalid(dictionary.Type + "：单个字典最多导入 1000 个字典项")
		}
		seenValues := make(map[string]struct{}, len(dictionary.Items))
		for _, item := range dictionary.Items {
			if err := g.Validator().Data(item).Run(ctx); err != nil {
				return inputerror.Invalid(dictionary.Type + "：" + err.FirstError().Error())
			}
			if _, ok := seenValues[item.Value]; ok {
				return inputerror.Invalid(dictionary.Type + "：字典值重复：" + item.Value)
			}
			seenValues[item.Value] = struct{}{}
		}
	}
	return nil
}

func importDictTypeTx(ctx context.Context, tx gdb.TX, dictionary model.DictTransferType) error {
	tenant := bizctx.TenantIDOrDefault(ctx)
	typeID, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: tenant, Type: dictionary.Type}).Fields("id").Value()
	if err != nil {
		return err
	}
	if err := editDictTypeTx(ctx, tx, &model.DictTypeEditInput{
		Id: typeID.Int64(), Name: dictionary.Name, Type: dictionary.Type,
		Status: dictionary.Status, Sort: dictionary.Sort, Remark: dictionary.Remark,
	}); err != nil {
		return err
	}
	for _, item := range dictionary.Items {
		itemID, err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: tenant, DictType: dictionary.Type, Value: item.Value}).Fields("id").Value()
		if err != nil {
			return err
		}
		if err := editDictDataTx(ctx, tx, &model.DictDataEditInput{
			Id: itemID.Int64(), DictType: dictionary.Type, Label: item.Label, Value: item.Value,
			CssClass: item.CssClass, ListClass: item.ListClass, IsDefault: item.IsDefault,
			Status: item.Status, Sort: item.Sort, Remark: item.Remark,
		}); err != nil {
			return err
		}
	}
	return nil
}
