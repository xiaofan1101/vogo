package system

import (
	"context"

	v1 "vogo/api/admin/system"
	systemservice "vogo/internal/service/system"
)

var DictType = cDictType{}

type cDictType struct{}

// List 获取字典类型列表
func (c *cDictType) List(ctx context.Context, req *v1.DictTypeListReq) (res *v1.DictTypeListRes, err error) {
	output, err := systemservice.DictType().List(ctx, mapDictTypeListInput(req))
	if err != nil {
		return nil, err
	}
	return mapDictTypeListOutput(output), nil
}

// Edit 创建或更新字典类型
func (c *cDictType) Edit(ctx context.Context, req *v1.DictTypeEditReq) (res *v1.DictTypeEditRes, err error) {
	err = systemservice.DictType().Edit(ctx, mapDictTypeEditInput(req))
	return &v1.DictTypeEditRes{}, err
}

// Delete 删除字典类型
func (c *cDictType) Delete(ctx context.Context, req *v1.DictTypeDeleteReq) (res *v1.DictTypeDeleteRes, err error) {
	err = systemservice.DictType().Delete(ctx, req.Ids)
	return &v1.DictTypeDeleteRes{}, err
}

// SetStatus 修改字典类型状态
func (c *cDictType) SetStatus(ctx context.Context, req *v1.DictTypeStatusReq) (res *v1.DictTypeStatusRes, err error) {
	err = systemservice.DictType().SetStatus(ctx, req.Ids, req.Status)
	return &v1.DictTypeStatusRes{}, err
}
