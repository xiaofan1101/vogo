package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
)

// Execute 执行代码生成
func (c *ControllerV1) Execute(ctx context.Context, req *v1.ExecuteReq) (res *v1.ExecuteRes, err error) {
	output, err := c.genSvc.Execute(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.ExecuteRes{Files: output.Files}, nil
}
