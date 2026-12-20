package tables

import (
	"context"

	"vogo/api/admin/devtool/tables/v1"
	"vogo/internal/model"
)

// GetList 获取数据库表列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	items, err := c.genSvc.GetTableList(ctx, model.GenTableListInput{TableName: req.TableName})
	if err != nil {
		return nil, err
	}
	itemsOut := make(v1.GetListRes, 0, len(items))
	for _, item := range items {
		itemsOut = append(itemsOut, v1.Item{TableName: item.TableName, TableComment: item.TableComment})
	}
	return &itemsOut, nil
}
