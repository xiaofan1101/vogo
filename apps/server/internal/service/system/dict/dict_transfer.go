package dict

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gvalid"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
)

const (
	dictImportMaxTypes = 100
	dictImportMaxItems = 1000
	// dictImportMaxTotalItems 是单次导入的字典项总数上限；导入在一个事务里完成，避免长时间锁表。
	dictImportMaxTotalItems = 2000

	// 导入会按编码更新已有字典、按值更新已有字典项，更新已有的行还要求对应的编辑权限。
	dictTypeEditPermission = "system:dict-type:edit"
	dictDataEditPermission = "system:dict-data:edit"
)

// dictImportEditAccess 记录操作人能否通过导入更新已有字典、已有字典项；只新建时只需要导入权限。
type dictImportEditAccess struct {
	canEditTypes bool
	canEditItems bool
}

// Export 导出本租户的字典及其全部字典项；继承的平台字典不在本租户，不会导出。
func (s *DictTypeService) Export(ctx context.Context, ids []int64) (*model.DictTransfer, error) {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return nil, err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	result := &model.DictTransfer{Dictionaries: []model.DictTransferType{}}
	err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var types []entity.SysDictType
		if err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: tenant}).WhereIn("id", ids).
			OrderAsc("type").OrderAsc("id").Scan(&types); err != nil {
			return err
		}
		if len(types) == 0 {
			return inputerror.Invalid("dict.tenant_dict_required")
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
				Type: item.Type, Name: item.Name, Status: item.Status, Remark: item.Remark,
				Items: append([]model.DictTransferItem{}, byType[item.Type]...),
			})
		}
		return nil
	})
	return result, err
}

// Import 按编码新建或更新字典、按值新建或更新字典项，沿用逐条编辑的全部校验；
// 文件里没有的字典项保持不变。更新已有字典或字典项时还要求对应的编辑权限，只新建时只需要导入权限。
// 任一条不通过时整个文件都不生效，提交后清一次字典缓存。
func (s *DictTypeService) Import(ctx context.Context, data *model.DictTransfer) (model.DictImportResult, error) {
	var result model.DictImportResult
	if err := validateDictTransfer(ctx, data); err != nil {
		return result, err
	}
	access, err := loadDictImportEditAccess(ctx)
	if err != nil {
		return result, err
	}
	err = invalidateDictOptionsAfter(ctx, tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		for _, dictionary := range data.Dictionaries {
			if err := importDictTypeTx(ctx, tx, dictionary, access); err != nil {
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

func loadDictImportEditAccess(ctx context.Context) (dictImportEditAccess, error) {
	userID := bizctx.UserID(ctx)
	canEditTypes, err := systemaccess.HasAnyAccessCode(ctx, userID, []string{dictTypeEditPermission})
	if err != nil {
		return dictImportEditAccess{}, err
	}
	canEditItems, err := systemaccess.HasAnyAccessCode(ctx, userID, []string{dictDataEditPermission})
	if err != nil {
		return dictImportEditAccess{}, err
	}
	return dictImportEditAccess{canEditTypes: canEditTypes, canEditItems: canEditItems}, nil
}

// dictImportNoPermission 创建导入时缺少编辑权限的报错；key 是翻译表里的编码。
func dictImportNoPermission(key string, params i18n.Params) error {
	return inputerror.New(consts.CodeNoPermission, key, params)
}

// dictImportFieldError 把导入文件里某个字典的校验报错加上字典编码；校验提示是编码时按请求语言翻译。
func dictImportFieldError(dictType string, err gvalid.Error) error {
	reason := any(err.FirstError().Error())
	if key := err.FirstError().Error(); i18n.Has(key) {
		reason = i18n.M(key)
	}
	return inputerror.Invalid("dict.import_field_invalid", i18n.Params{"type": dictType, "reason": reason})
}

func validateDictTransfer(ctx context.Context, data *model.DictTransfer) error {
	if data == nil || len(data.Dictionaries) == 0 {
		return inputerror.Invalid("dict.import_empty")
	}
	if len(data.Dictionaries) > dictImportMaxTypes {
		return inputerror.Invalid("dict.import_types_too_many")
	}
	total := 0
	for _, dictionary := range data.Dictionaries {
		total += len(dictionary.Items)
	}
	if total > dictImportMaxTotalItems {
		return inputerror.Invalid("dict.import_total_items_too_many")
	}
	seenTypes := make(map[string]struct{}, len(data.Dictionaries))
	for _, dictionary := range data.Dictionaries {
		if err := g.Validator().Data(dictionary).Run(ctx); err != nil {
			return dictImportFieldError(dictionary.Type, err)
		}
		if _, ok := seenTypes[dictionary.Type]; ok {
			return inputerror.Invalid("dict.import_duplicate_type", i18n.Params{"type": dictionary.Type})
		}
		seenTypes[dictionary.Type] = struct{}{}
		if len(dictionary.Items) > dictImportMaxItems {
			return inputerror.Invalid("dict.import_type_items_too_many", i18n.Params{"type": dictionary.Type})
		}
		seenValues := make(map[string]struct{}, len(dictionary.Items))
		for _, item := range dictionary.Items {
			if err := g.Validator().Data(item).Run(ctx); err != nil {
				return dictImportFieldError(dictionary.Type, err)
			}
			if _, ok := seenValues[item.Value]; ok {
				return inputerror.Invalid("dict.import_duplicate_value", i18n.Params{"type": dictionary.Type, "value": item.Value})
			}
			seenValues[item.Value] = struct{}{}
		}
	}
	return nil
}

func importDictTypeTx(ctx context.Context, tx gdb.TX, dictionary model.DictTransferType, access dictImportEditAccess) error {
	tenant := bizctx.TenantIDOrDefault(ctx)
	typeID, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: tenant, Type: dictionary.Type}).Fields("id").Value()
	if err != nil {
		return err
	}
	if typeID.Int64() > 0 && !access.canEditTypes {
		return dictImportNoPermission("dict.import_type_edit_forbidden", i18n.Params{"type": dictionary.Type})
	}
	typeFields := model.DictTypeCreateInput{Name: dictionary.Name, Type: dictionary.Type, Status: dictionary.Status, Remark: dictionary.Remark}
	if typeID.Int64() > 0 {
		err = updateDictTypeTx(ctx, tx, &model.DictTypeUpdateInput{Id: typeID.Int64(), DictTypeCreateInput: typeFields})
	} else {
		err = createDictTypeTx(ctx, tx, &typeFields)
	}
	if err != nil {
		return err
	}
	for _, item := range dictionary.Items {
		itemID, err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: tenant, DictType: dictionary.Type, Value: item.Value}).Fields("id").Value()
		if err != nil {
			return err
		}
		if itemID.Int64() > 0 && !access.canEditItems {
			return dictImportNoPermission("dict.import_item_edit_forbidden", i18n.Params{"type": dictionary.Type, "value": item.Value})
		}
		dataFields := model.DictDataCreateInput{DictType: dictionary.Type, Label: item.Label, Value: item.Value, CssClass: item.CssClass, ListClass: item.ListClass, IsDefault: item.IsDefault, Status: item.Status, Sort: &item.Sort, Remark: item.Remark}
		if itemID.Int64() > 0 {
			err = updateDictDataTx(ctx, tx, &model.DictDataUpdateInput{Id: itemID.Int64(), DictDataCreateInput: dataFields})
		} else {
			err = createDictDataTx(ctx, tx, &dataFields)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
