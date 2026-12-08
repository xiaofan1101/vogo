package common

import (
	"bytes"
	"context"
	"errors"
	"mime"
	"strconv"

	"github.com/gogf/gf/v2/net/ghttp"

	commonApi "vogo/api/admin/common"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tablefile"
	systemconfig "vogo/internal/service/system/config"
)

var TableExport = cTableExport{}

type cTableExport struct{}

// File 把列表当前页或勾选的行生成导出文件
func (c *cTableExport) File(ctx context.Context, req *commonApi.TableExportFileReq) (*commonApi.TableExportFileRes, error) {
	if err := tablefile.Validate(req.Rows); err != nil {
		return nil, tableExportError(err)
	}
	format := systemconfig.Config().ExportFormat(ctx)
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

func tableExportError(err error) error {
	switch {
	case errors.Is(err, tablefile.ErrTooManyRows):
		// 校验标签（max-length:5001）用同一个提示，提示里的行数直接写在文案里。
		return inputerror.Invalid("table_export.too_many_rows")
	case errors.Is(err, tablefile.ErrTooManyColumns):
		return inputerror.Invalid("table_export.too_many_columns", i18n.Params{"limit": tablefile.MaxColumns})
	case errors.Is(err, tablefile.ErrCellTooLong):
		return inputerror.Invalid("table_export.cell_too_long", i18n.Params{"limit": tablefile.MaxCellRunes})
	default:
		return inputerror.Invalid("table_export.rows_required")
	}
}
