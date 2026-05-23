package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/service"
)

var DictType = cDictType{}

type cDictType struct{}

// List 获取字典类型列表
func (c *cDictType) List(ctx context.Context, req *v1.DictTypeListReq) (res *v1.DictTypeListRes, err error) {
	return service.DictType().List(ctx, req)
}

// Edit 创建或更新字典类型
func (c *cDictType) Edit(ctx context.Context, req *v1.DictTypeEditReq) (res *v1.DictTypeEditRes, err error) {
	err = service.DictType().Edit(ctx, req)
	return &v1.DictTypeEditRes{}, err
}

// Delete 删除字典类型
func (c *cDictType) Delete(ctx context.Context, req *v1.DictTypeDeleteReq) (res *v1.DictTypeDeleteRes, err error) {
	err = service.DictType().Delete(ctx, req.Ids)
	return &v1.DictTypeDeleteRes{}, err
}

// SetStatus 修改字典类型状态
func (c *cDictType) SetStatus(ctx context.Context, req *v1.DictTypeStatusReq) (res *v1.DictTypeStatusRes, err error) {
	err = service.DictType().SetStatus(ctx, req.Id, req.Status)
	return &v1.DictTypeStatusRes{}, err
}
