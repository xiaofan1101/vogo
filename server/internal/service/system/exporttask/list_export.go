package exporttask

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	systemaccess "vogo/internal/service/system/access"
	systemcsvio "vogo/internal/service/system/csvio"
	systemsession "vogo/internal/service/system/session"
)

// listSource 只接收白名单中的业务条件。分页、租户和操作人均由服务端设置。
type listSource struct {
	generated        bool
	filters, columns string
	// values 是取值为代码的列和它的取值类别，写文件时按导出人的语言换成名称（见 csvio.ValueName）。
	values map[string]string
	read   func(context.Context, map[string]any, int, int) (listPage, error)
}

type listPage struct {
	total int
	rows  [][]string
}

func exportRows[T any](items []T, total int, cells func(T) []any) listPage {
	out := listPage{total: total, rows: make([][]string, 0, len(items))}
	for _, item := range items {
		values := cells(item)
		row := make([]string, len(values))
		for i, value := range values {
			row[i] = gconv.String(value)
		}
		out.rows = append(out.rows, row)
	}
	return out
}

// writeHeader 写表头。生成的列表没有登记列的名称，写列名。
func (source listSource) writeHeader(w *systemcsvio.CsvDownloadWriter, kind string, columns []string) error {
	if source.generated {
		return w.Write(columns)
	}
	return w.WriteHeader(kind, columns)
}

// named 把一行里的代码换成名称，不改传入的行。
func (source listSource) named(w *systemcsvio.CsvDownloadWriter, columns, row []string) []string {
	if len(source.values) == 0 {
		return row
	}
	named := slices.Clone(row)
	for index, column := range columns {
		if set, ok := source.values[column]; ok {
			named[index] = w.ValueName(set, row[index])
		}
	}
	return named
}

func statusOrAll(q map[string]any) int {
	if v, ok := q["status"]; ok {
		return gconv.Int(v)
	}
	return -1
}

func (source listSource) normalize(query map[string]any) (map[string]any, error) {
	allowed := map[string]string{}
	for _, field := range strings.Fields(source.filters) {
		key, kind, _ := strings.Cut(field, ":")
		allowed[key] = kind
	}
	result := map[string]any{}
	for key, v := range query {
		kind, ok := allowed[key]
		if !ok {
			return nil, exportTaskInputError("export.query_field_unsupported", i18n.Params{"field": key})
		}
		if source.generated {
			value, err := normalizeGeneratedValue(key, kind, v)
			if err != nil {
				return nil, err
			}
			if value != nil {
				result[key] = value
			}
			continue
		}
		if v == nil {
			continue
		}
		raw := strings.TrimSpace(gconv.String(v))
		if raw == "" {
			continue
		}
		if key == "filters" {
			if len(raw) > 8192 || !json.Valid([]byte(raw)) {
				return nil, exportTaskInputError("export.filters_invalid")
			}
		} else if len([]rune(raw)) > 200 {
			return nil, exportTaskInputError("export.query_value_too_long")
		}
		switch kind {
		case "int", "int64":
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || (kind == "int64" && n < 0) {
				return nil, exportTaskInputError("export.query_id_invalid")
			}
			if kind == "int" && (n < -1 || n > 100) {
				return nil, exportTaskInputError("export.query_status_invalid")
			}
		case "bool":
			if raw != "true" && raw != "false" {
				return nil, exportTaskInputError("export.filters_invalid")
			}
		default:
			if _, ok := v.(string); !ok {
				return nil, exportTaskInputError("export.filters_invalid")
			}
		}
		// JSONB 中保留十进制文本，避免雪花 ID 在中间转换时丢失精度。
		result[key] = raw
	}
	return result, nil
}

// 每一页在操作人当前的租户事务中读取；生成期间会话被撤销后停止。
func (source listSource) page(ctx context.Context, kind string, e exportTaskEnvelope, page, size int) (listPage, error) {
	var result listPage
	tenant := bizctx.TenantIDOrDefault(ctx)
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenant, e.ActorUserId, e.ActorSessionVersion); err != nil {
			return err
		}
		ctx, err := systemaccess.PrepareExportReadContext(ctx, fieldpolicy.ExportResources[kind], e.Filters)
		if err != nil {
			return err
		}
		result, err = source.read(ctx, e.Filters, page, size)
		return err
	})
	return result, err
}

func (source listSource) build(ctx context.Context, kind string, e exportTaskEnvelope) (*exportTaskArtifact, error) {
	// 列表的分页契约最多 100 条。任何一页返回异常条数都不发布残缺的文件。
	const size = 100
	written, total := 0, 0
	download, bytes, err := systemaccess.PrepareFieldCSVDownload(ctx, fieldpolicy.ExportResources[kind], func(w *systemcsvio.CsvDownloadWriter) error {
		columns := strings.Fields(source.columns)
		if err := source.writeHeader(w, kind, columns); err != nil {
			return err
		}
		for page := 1; ; page++ {
			data, err := source.page(ctx, kind, e, page, size)
			if err != nil {
				return err
			}
			if data.total > maxExportTaskRows {
				return exportTaskInputError("export.too_many_rows")
			}
			if page == 1 {
				total = data.total
			}
			if data.total != total || len(data.rows) != min(size, total-written) {
				return exportTaskInputError("export.data_scope_changed")
			}
			for _, row := range data.rows {
				if len(row) != len(columns) {
					return exportTaskInputError("export.file_invalid")
				}
				if err := w.Write(source.named(w, columns, row)); err != nil {
					return err
				}
				written++
			}
			if written >= total {
				return validateExportCount(written, true)
			}
		}
	})
	return preparedExportTaskArtifact(download, bytes, err, written, kind+".csv")
}
