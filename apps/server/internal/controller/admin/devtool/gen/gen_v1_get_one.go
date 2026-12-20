package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
	"vogo/utility/viewtime"
)

// GetOne 获取生成配置详情
func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error) {
	output, err := c.genSvc.Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetOneRes{
		Id: output.Id, GenType: output.GenType, GenTemplate: output.GenTemplate, VarName: output.VarName,
		Options: output.Options, DbName: output.DbName, TableName: output.TableName, TableComment: output.TableComment,
		ModuleName: output.ModuleName, BusinessName: output.BusinessName, SchemaName: output.SchemaName,
		MasterColumns: output.MasterColumns, GenStatus: output.GenStatus, CreatedAt: viewtime.Format(output.CreatedAt),
	}, nil
}
