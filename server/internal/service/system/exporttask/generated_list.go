package exporttask

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/genfield"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	systemaccess "vogo/internal/service/system/access"
)

// GeneratedColumn 的顺序和控件直接来自生成配置，无需把仅用于导出的数据暴露到列表 API。
type GeneratedColumn struct {
	Name string
	Code string
	Mode string
}

func (col GeneratedColumn) value(row gdb.Record) string {
	value := row[col.Name]
	if value == nil || value.IsNil() {
		return ""
	}
	switch col.Mode {
	case consts.FormModeInputEditor:
		return genfield.Summary(value.String())
	case consts.FormModeDate, consts.FormModeDateTime:
		return genfield.Time(value.GTime(), col.Mode == consts.FormModeDate)
	default:
		return value.String()
	}
}

// RegisterGeneratedList 由生成模块在 init 调用。服务端固定任务、权限、筛选白名单和列顺序，
// 只复用列表的租户和业务查询，不把分页和树的展开层级当作筛选条件。
func RegisterGeneratedList[T any](kind, resource, order string, fields []GeneratedColumn, filters string, listQuery func(context.Context, T) (*gdb.Model, error)) {
	if !strings.HasPrefix(kind, "gen_") || len(fields) == 0 || resource == "" || listQuery == nil || exportTypePermissions[kind] != nil {
		panic("invalid generated export registration: " + kind)
	}
	exportTypePermissions[kind] = []string{resource + ":list", resource + ":export"}
	fieldpolicy.ExportResources[kind] = resource
	// 生成模块的列表按租户查询，未额外限制部门或创建人。
	exportDataScopeColumns[kind] = systemaccess.DataScopeColumns{}
	columns := make([]string, len(fields))
	for i, field := range fields {
		columns[i] = field.Code
	}
	systemaccess.ExportFieldColumns[kind] = columns
	listSources[kind] = listSource{
		generated: true, columns: strings.Join(columns, " "), filters: filters,
		read: func(ctx context.Context, params map[string]any, page, size int) (listPage, error) {
			// 每页都使用 PrepareExportReadContext 刷新的字段权限，隐藏列不从数据库读取。
			visible := make([]string, 0, len(fields))
			for _, field := range fields {
				if fieldpolicy.CanView(ctx, resource, field.Code) {
					visible = append(visible, field.Name)
				}
			}
			if len(visible) == 0 {
				return listPage{}, fieldpolicy.Denied()
			}
			var input T
			if err := gconv.Struct(params, &input); err != nil {
				return listPage{}, exportTaskInputError("export.filters_invalid")
			}
			query, err := listQuery(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			if selected, ok := params["selectedIds"]; ok {
				ids, err := normalizeGeneratedValue("selectedIds", "ids", selected)
				if err != nil {
					return listPage{}, err
				}
				query = query.WhereIn("id", ids)
			}
			total, _, err := pgmodel.ListTotal(ctx, query)
			if err != nil {
				return listPage{}, err
			}
			rows, err := query.Fields(visible).Order(listfilter.Order(ctx, resource, "", order)).Page(page, size).All()
			if err != nil {
				return listPage{}, err
			}
			return exportRows(rows, total, func(row gdb.Record) []any {
				cells := make([]any, len(columns))
				for i, col := range fields {
					cells[i] = col.value(row)
				}
				return cells
			}), nil
		},
	}
}

const generatedSelectionLimit = 1000

// 生成的筛选参数可以是单值、IN、ANY 或区间端点。按列表实际类型校验，
// JSONB 一律存文本值以保留 bigint 和定点数精度。选中范围无效时禁止退回全量导出。
func normalizeGeneratedValue(key, kind string, value any) (any, error) {
	if kind == "ids" || strings.HasPrefix(kind, "[]") {
		var values []any
		switch items := value.(type) {
		case []any:
			values = items
		case []string:
			for _, v := range items {
				values = append(values, v)
			}
		default:
			return nil, exportTaskInputError("export.filters_invalid")
		}
		if kind == "ids" && len(values) > generatedSelectionLimit {
			return nil, exportTaskInputError("export.selection_limit", i18n.Params{"max": generatedSelectionLimit})
		}
		if len(values) == 0 || (kind != "ids" && len(values) > 100) {
			return nil, exportTaskInputError("export.filters_invalid")
		}
		result := make([]string, 0, len(values))
		for _, item := range values {
			raw, err := generatedScalar(key, strings.TrimPrefix(kind, "[]"), item)
			if err != nil {
				return nil, err
			}
			result = append(result, raw)
		}
		return result, nil
	}
	if value == nil {
		return nil, nil
	}
	return generatedScalar(key, strings.TrimPrefix(kind, "*"), value)
}

func generatedScalar(key, kind string, value any) (string, error) {
	raw := gconv.String(value)
	if len(raw) > 8192 {
		return "", exportTaskInputError("export.query_value_too_long")
	}
	invalid := func() (string, error) { return "", exportTaskInputError("export.filters_invalid") }
	switch kind {
	case "ids", "int64", "int":
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || kind == "ids" && (n <= 0 || strconv.FormatInt(n, 10) != raw) {
			return "", exportTaskInputError("export.query_id_invalid")
		}
	case "bool":
		if raw != "true" && raw != "false" {
			return invalid()
		}
	case "float64":
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return invalid()
		}
	case "", "string":
		if _, ok := value.(string); !ok {
			return invalid()
		}
		if key == "filters" && !json.Valid([]byte(raw)) {
			return invalid()
		}
	default:
		return invalid()
	}
	return raw, nil
}
