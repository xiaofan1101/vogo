package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

// GetList 获取生成配置列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "gen", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.genSvc.List(ctx, model.GenCodesListInput{
		Page: req.Page, PageSize: req.PageSize, GenType: req.GenType, VarName: req.VarName, GenStatus: req.GenStatus,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{
			Id: item.Id, GenType: item.GenType, GenTemplate: item.GenTemplate, VarName: item.VarName,
			DbName: item.DbName, TableName: item.TableName, TableComment: item.TableComment,
			ModuleName: item.ModuleName, BusinessName: item.BusinessName, GenStatus: item.GenStatus, CreatedAt: viewtime.Format(item.CreatedAt),
		})
	}
	return &v1.GetListRes{Items: items, Total: output.Total}, nil
}
