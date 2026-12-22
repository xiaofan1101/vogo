package attachment

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/attachment/v1"
)

func (c *ControllerV1) Download(ctx context.Context, req *v1.DownloadReq) (*v1.DownloadRes, error) {
	file, err := c.attachmentSvc.ResolveLocalDownload(ctx, req.Token)
	if err != nil {
		return nil, err
	}
	response := ghttp.RequestFromCtx(ctx).Response
	response.Header().Set("Content-Type", file.ContentType)
	response.Header().Set("Content-Disposition", file.Disposition)
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.ServeFile(file.Path)
	return nil, nil
}
