package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
	"vogo/internal/model"
)

// Create 保存或更新生成配置
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	output, err := c.genSvc.Create(ctx, model.GenCodesCreateInput{
		GenType: req.GenType, GenTemplate: req.GenTemplate,
		DbName: req.DbName, TableName: req.TableName, TableComment: req.TableComment,
		ModuleName: req.ModuleName, BusinessName: req.BusinessName, SchemaName: req.SchemaName,
		Options: req.Options, MasterColumns: req.MasterColumns, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: output.Id}, nil
}
