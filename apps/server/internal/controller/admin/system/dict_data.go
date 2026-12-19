package system

import (
	"strings"

	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/library/listfilter"
	systemdict "vogo/internal/service/system/dict"
)

var DictData = cDictData{}

type cDictData struct{}

// List 获取字典数据列表
func (c *cDictData) List(ctx context.Context, req *v1.DictDataListReq) (res *v1.DictDataListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "dictData", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := systemdict.DictData().List(ctx, mapDictDataListInput(req))
	if err != nil {
		return nil, err
	}
	return mapDictDataListOutput(output), nil
}

// Edit 创建或更新字典数据
func (c *cDictData) Edit(ctx context.Context, req *v1.DictDataEditReq) (res *v1.DictDataEditRes, err error) {
	err = systemdict.DictData().Edit(ctx, mapDictDataEditInput(req))
	return &v1.DictDataEditRes{}, err
}

// Delete 删除字典数据
func (c *cDictData) Delete(ctx context.Context, req *v1.DictDataDeleteReq) (res *v1.DictDataDeleteRes, err error) {
	err = systemdict.DictData().Delete(ctx, req.Ids)
	return &v1.DictDataDeleteRes{}, err
}

// SetStatus 修改字典数据状态
func (c *cDictData) SetStatus(ctx context.Context, req *v1.DictDataStatusReq) (res *v1.DictDataStatusRes, err error) {
	err = systemdict.DictData().SetStatus(ctx, req.Ids, req.Status)
	return &v1.DictDataStatusRes{}, err
}

// Options 获取字典选项
func (c *cDictData) Options(ctx context.Context, req *v1.DictOptionsReq) (res *v1.DictOptionsRes, err error) {
	options, err := systemdict.DictData().Options(ctx, strings.Split(req.Types, ","))
	if err != nil {
		return nil, err
	}
	items := make(map[string][]v1.DictOption, len(options))
	for dictType, values := range options {
		mapped := make([]v1.DictOption, 0, len(values))
		for _, value := range values {
			mapped = append(mapped, v1.DictOption{Label: value.Label, Value: value.Value, ListClass: value.ListClass, CssClass: value.CssClass, IsDefault: value.IsDefault})
		}
		items[dictType] = mapped
	}
	return &v1.DictOptionsRes{Items: items}, nil
}
