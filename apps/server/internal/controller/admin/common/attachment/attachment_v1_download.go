package attachment

import (
	"context"
	"io"
	"mime"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/common/attachment/v1"
)

// Download 把选中的附件打包成 zip 下载
func (c *ControllerV1) Download(ctx context.Context, req *v1.DownloadReq) (res *v1.DownloadRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	return nil, c.attachmentSvc.DownloadArchive(ctx, req.Ids, func(size int64, deadline time.Time) (io.Writer, error) {
		// 慢速读取的客户端到截止时间后写入失败，服务端随即结束下载、释放打包名额。
		if err := setResponseWriteDeadline(r, deadline); err != nil {
			return nil, err
		}
		fileName := "files-" + time.Now().Format("20060102-150405") + ".zip"
		r.Response.Header().Set("Content-Type", "application/zip")
		r.Response.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		r.Response.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName}))
		r.Response.Header().Set("Cache-Control", "no-store")
		r.Response.Header().Set("X-Content-Type-Options", "nosniff")
		return r.Response.RawWriter(), nil
	})
}
