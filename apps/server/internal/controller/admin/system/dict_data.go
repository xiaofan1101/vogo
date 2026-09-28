package system

import (
	"context"

	v1 "vogo/api/admin/system"
	systemservice "vogo/internal/service/system"
)

var DictData = cDictData{}

type cDictData struct{}

// List 获取字典数据列表
func (c *cDictData) List(ctx context.Context, req *v1.DictDataListReq) (res *v1.DictDataListRes, err error) {
	output, err := systemservice.DictData().List(ctx, mapDictDataListInput(req))
	if err != nil {
		return nil, err
	}
	return mapDictDataListOutput(output), nil
}

// Edit 创建或更新字典数据
func (c *cDictData) Edit(ctx context.Context, req *v1.DictDataEditReq) (res *v1.DictDataEditRes, err error) {
	err = systemservice.DictData().Edit(ctx, mapDictDataEditInput(req))
	return &v1.DictDataEditRes{}, err
}

// Delete 删除字典数据
func (c *cDictData) Delete(ctx context.Context, req *v1.DictDataDeleteReq) (res *v1.DictDataDeleteRes, err error) {
	err = systemservice.DictData().Delete(ctx, req.Ids)
	return &v1.DictDataDeleteRes{}, err
}

// SetStatus 修改字典数据状态
func (c *cDictData) SetStatus(ctx context.Context, req *v1.DictDataStatusReq) (res *v1.DictDataStatusRes, err error) {
	err = systemservice.DictData().SetStatus(ctx, req.Ids, req.Status)
	return &v1.DictDataStatusRes{}, err
}

// GetByType 根据字典类型获取字典数据
func (c *cDictData) GetByType(ctx context.Context, req *v1.DictDataGetByTypeReq) (res *v1.DictDataGetByTypeRes, err error) {
	items, err := systemservice.DictData().GetByType(ctx, req.DictType)
	if err != nil {
		return nil, err
	}
	return &v1.DictDataGetByTypeRes{Items: mapDictDataItems(items)}, nil
}
