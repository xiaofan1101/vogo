package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
)

// Usage 获取附件用量、存储配额与上传限制
func (c *ControllerV1) Usage(ctx context.Context, req *v1.UsageReq) (res *v1.UsageRes, err error) {
	output, err := c.attachmentSvc.Usage(ctx)
	if err != nil {
		return nil, err
	}
	allowedExt := output.AllowedExt
	if allowedExt == nil {
		allowedExt = []string{}
	}
	return &v1.UsageRes{
		FileCount: output.FileCount, TotalSize: output.TotalSize, QuotaMb: output.QuotaMb,
		MaxSizeMb: output.MaxSizeMb, AllowedExt: allowedExt,
	}, nil
}
