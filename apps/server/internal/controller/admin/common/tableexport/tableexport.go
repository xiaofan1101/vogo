package tableexport

import (
	"errors"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/utility/tablefile"
)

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
