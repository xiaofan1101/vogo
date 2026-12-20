package exporttask

import (
	"context"
	"io"
	"mime"
	"strconv"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/system/exporttask/v1"
)

func (c *ControllerV1) Download(ctx context.Context, req *v1.DownloadReq) (*v1.DownloadRes, error) {
	output, err := c.exportTaskSvc.Download(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	defer output.Reader.Close()
	r := ghttp.RequestFromCtx(ctx)
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": output.FileName})
	r.Response.Header().Set("Content-Type", "text/csv; charset=utf-8")
	r.Response.Header().Set("Content-Disposition", disposition)
	r.Response.Header().Set("Content-Length", strconv.FormatInt(output.Size, 10))
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	written, err := io.CopyN(r.Response.RawWriter(), output.Reader, output.Size)
	if err == io.EOF || (err == nil && written != output.Size) {
		err = io.ErrUnexpectedEOF
	}
	return nil, err
}
