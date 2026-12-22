package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
	"vogo/internal/model"
)

// Update 保存或更新生成配置
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	output, err := c.genSvc.Update(ctx, model.GenCodesUpdateInput{Id: req.Id, GenCodesCreateInput: model.GenCodesCreateInput{GenType: req.GenType, GenTemplate: req.GenTemplate, DbName: req.DbName, TableName: req.TableName, TableComment: req.TableComment, ModuleName: req.ModuleName, BusinessName: req.BusinessName, SchemaName: req.SchemaName, Options: req.Options, MasterColumns: req.MasterColumns, Remark: req.Remark}})
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Id: output.Id}, nil
}
