package attachment

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/attachment/v1"
	systemservice "vogo/internal/service/system"
)

var Attachment = cAttachment{}

type cAttachment struct{}

func (c *cAttachment) Download(ctx context.Context, req *v1.DownloadReq) (*v1.DownloadRes, error) {
	file, err := systemservice.Attachment().ResolveLocalDownload(ctx, req.Token)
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
