package tableexport

import (
	"bytes"
	"context"
	"mime"
	"strconv"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/common/tableexport/v1"
	"vogo/utility/tablefile"
)

// File 把列表当前页或勾选的行生成导出文件
func (c *ControllerV1) File(ctx context.Context, req *v1.FileReq) (*v1.FileRes, error) {
	if err := tablefile.Validate(req.Rows); err != nil {
		return nil, tableExportError(err)
	}
	format := c.configSvc.ExportFormat(ctx)
	var buffer bytes.Buffer
	if err := tablefile.Write(&buffer, format, req.Rows); err != nil {
		return nil, err
	}
	r := ghttp.RequestFromCtx(ctx)
	r.Response.Header().Set("Content-Type", tablefile.ContentType(format))
	r.Response.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "export." + format}))
	r.Response.Header().Set("Content-Length", strconv.Itoa(buffer.Len()))
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	_, err := r.Response.RawWriter().Write(buffer.Bytes())
	return nil, err
}
