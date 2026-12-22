package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
)

// Preview 预览生成代码
func (c *ControllerV1) Preview(ctx context.Context, req *v1.PreviewReq) (res *v1.PreviewRes, err error) {
	output, err := c.genSvc.Preview(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	files := make([]v1.PreviewFile, 0, len(output.Files))
	for _, file := range output.Files {
		files = append(files, v1.PreviewFile{Name: file.Name, Path: file.Path, Content: file.Content})
	}
	return &v1.PreviewRes{Files: files}, nil
}
