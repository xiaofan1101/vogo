package columns

import (
	"context"

	"vogo/api/admin/devtool/columns/v1"
	"vogo/internal/model"
)

// GetList 获取表列信息
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	items, err := c.genSvc.GetColumnList(ctx, model.GenColumnListInput{TableName: req.TableName, Schema: req.Schema})
	if err != nil {
		return nil, err
	}
	itemsOut := make(v1.GetListRes, 0, len(items))
	for _, item := range items {
		itemsOut = append(itemsOut, v1.Item{
			RefTable: item.RefTable, Name: item.Name, Type: item.Type, SqlType: item.SqlType, Length: item.Length,
			GoType: item.GoType, TsType: item.TsType, Comment: item.Comment,
			HasDefault: item.HasDefault, IsNullable: item.IsNullable, IsPrimary: item.IsPrimary, Index: item.Index,
		})
	}
	return &itemsOut, nil
}
