package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/library/listfilter"
	systemdict "vogo/internal/service/system/dict"
)

var DictType = cDictType{}

type cDictType struct{}

// List 获取字典类型列表
func (c *cDictType) List(ctx context.Context, req *v1.DictTypeListReq) (res *v1.DictTypeListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "dictType", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := systemdict.DictType().List(ctx, mapDictTypeListInput(req))
	if err != nil {
		return nil, err
	}
	return mapDictTypeListOutput(output), nil
}

// Edit 创建或更新字典类型
func (c *cDictType) Edit(ctx context.Context, req *v1.DictTypeEditReq) (res *v1.DictTypeEditRes, err error) {
	err = systemdict.DictType().Edit(ctx, mapDictTypeEditInput(req))
	return &v1.DictTypeEditRes{}, err
}

// Delete 删除字典类型
func (c *cDictType) Delete(ctx context.Context, req *v1.DictTypeDeleteReq) (res *v1.DictTypeDeleteRes, err error) {
	err = systemdict.DictType().Delete(ctx, req.Ids)
	return &v1.DictTypeDeleteRes{}, err
}

// SetStatus 修改字典类型状态
func (c *cDictType) SetStatus(ctx context.Context, req *v1.DictTypeStatusReq) (res *v1.DictTypeStatusRes, err error) {
	err = systemdict.DictType().SetStatus(ctx, req.Ids, req.Status)
	return &v1.DictTypeStatusRes{}, err
}

// Export 导出字典及字典项
func (c *cDictType) Export(ctx context.Context, req *v1.DictTypeExportReq) (res *v1.DictTypeExportRes, err error) {
	data, err := systemdict.DictType().Export(ctx, req.Ids)
	if err != nil {
		return nil, err
	}
	return &v1.DictTypeExportRes{Dictionaries: mapDictTransferTypes(data.Dictionaries)}, nil
}

// Import 导入字典及字典项
func (c *cDictType) Import(ctx context.Context, req *v1.DictTypeImportReq) (res *v1.DictTypeImportRes, err error) {
	result, err := systemdict.DictType().Import(ctx, mapDictTransferInput(req.Dictionaries))
	if err != nil {
		return nil, err
	}
	return &v1.DictTypeImportRes{Types: result.Types, Items: result.Items}, nil
}
