package attachment

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/api/attachment/v1"
	"vogo/internal/service"
)

var Attachment = cAttachment{}

type cAttachment struct{}

func (c *cAttachment) Download(ctx context.Context, req *v1.DownloadReq) (*v1.DownloadRes, error) {
	file, err := service.Attachment().ResolveLocalDownload(ctx, req.Token)
	if err != nil {
		return nil, err
	}
	response := ghttp.RequestFromCtx(ctx).Response
	response.Header().Set("Content-Type", "application/octet-stream")
	response.Header().Set("Content-Disposition", "attachment")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.ServeFile(file.Path)
	return nil, nil
}
