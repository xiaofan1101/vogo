package attachment

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/api/attachment/v1"
	systemattachment "vogo/internal/service/system/attachment"
)

var Attachment = cAttachment{}

type cAttachment struct{}

func (c *cAttachment) Download(ctx context.Context, req *v1.DownloadReq) (*v1.DownloadRes, error) {
	file, err := systemattachment.Attachment().ResolveLocalDownload(ctx, req.Token)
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
