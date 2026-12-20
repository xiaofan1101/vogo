package devtool

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

var (
	genVarcharPattern = regexp.MustCompile(`^varchar\(([1-9][0-9]{0,3})\)$`)
	genNumericPattern = regexp.MustCompile(`^numeric\(([1-9][0-9]{0,3})(,([0-9]{1,4}))?\)$`)
	genIntegerPattern = regexp.MustCompile(`^-?[0-9]+$`)
	genDecimalPattern = regexp.MustCompile(`^-?[0-9]+\.[0-9]+$`)
)

const (
	maxGenTenantTableNameLength = 46
	maxGenVisualTableColumns    = 128
	maxGenTableCommentBytes     = 4096
	maxGenColumnCommentBytes    = 1024
	maxGenDefaultValueBytes     = 1024
)

type genVisualTableColumnSpec struct {
	Name         string `json:"name"`
	SqlType      string `json:"sqlType"`
	Comment      string `json:"comment"`
	IsMultiValue bool   `json:"isMultiValue"`
	IsPrimary    bool   `json:"isPrimary"`
	Nullable     bool   `json:"nullable"`
	DefaultValue string `json:"defaultValue"`
}

// CreateTable 根据可视化字段配置在共享 schema 中创建租户业务表：按数据库规范的标准建表模板建表（tenant_id 默认 'default'、
// tenant_id 索引、启用并强制 RLS、租户隔离策略），并把建表语句追加进初始化 SQL，建出的表直接通过生成前的表检查。
// 只在开发环境可用（路由挂了 DevToolsOutsideProduction），与代码生成写源码文件的限制一致。
func (s *Service) CreateTable(ctx context.Context, in model.GenCreateTableInput) (*model.GenCreateTableOutput, error) {
	if err := validateGenCreateTableAccess(bizctx.TenantID(ctx)); err != nil {
		return nil, err
	}
	tableName, columns, err := normalizeGenCreateTableInput(in)
	if err != nil {
		return nil, err
	}
	if err = ensureVisualTableNameAvailable(ctx, tableName); err != nil {
		return nil, err
	}
	columnsJSON, err := json.Marshal(columns)
	if err != nil {
		return nil, gerror.Wrap(err, "序列化可视化建表字段失败")
	}

	// 建表并把建表语句追加进初始化 SQL（见 gen_visual_table_sql.go），两者一起成功或一起不做。
	if err := createVisualTableWithInitSQL(ctx, tableName, string(columnsJSON), in.TableComment); err != nil {
		return nil, err
	}
	return &model.GenCreateTableOutput{TableName: tableName}, nil
}

func validateGenCreateTableAccess(tenantId string) error {
	if tenantId != consts.DefaultTenantId {
		return inputerror.New(consts.CodeNoPermission, "devtool.create_table_forbidden")
	}
	return nil
}

func normalizeGenCreateTableInput(in model.GenCreateTableInput) (string, []genVisualTableColumnSpec, error) {
	tableName := strings.TrimSpace(in.TableName)
	if err := validateGenDisplayText("devtool.label_table_comment", in.TableComment); err != nil {
		return "", nil, err
	}
	if len(in.TableComment) > maxGenTableCommentBytes {
		return "", nil, newGenParamError("devtool.table_comment_too_long", i18n.Params{"max": maxGenTableCommentBytes})
	}
	if len(in.Columns) == 0 || len(in.Columns) > maxGenVisualTableColumns {
		return "", nil, newGenParamError("devtool.column_count_invalid", i18n.Params{"max": maxGenVisualTableColumns})
	}

	columns := make([]genVisualTableColumnSpec, 0, len(in.Columns))
	structure := make([]parser.Column, 0, len(in.Columns))
	for _, column := range in.Columns {
		name := strings.TrimSpace(column.Name)
		if len(column.Comment) > maxGenColumnCommentBytes {
			return "", nil, newGenParamError("devtool.column_comment_too_long", i18n.Params{"name": name, "max": maxGenColumnCommentBytes})
		}
		if len(column.DefaultValue) > maxGenDefaultValueBytes {
			return "", nil, newGenParamError("devtool.column_default_too_long", i18n.Params{"name": name, "max": maxGenDefaultValueBytes})
		}
		sqlType := strings.ToLower(strings.TrimSpace(column.SqlType))
		if column.IsMultiValue && sqlType != "jsonb" {
			return "", nil, newGenParamError("devtool.control_invalid", i18n.Params{"name": name, "field": "isMultiValue"})
		}
		defaultValue, err := normalizeGenDefaultValue(column.DefaultValue)
		if err != nil {
			// normalizeGenDefaultValue 只返回按编码创建的报错，原因按同一语言翻译后代入。
			reason, _ := inputerror.Message(err)
			return "", nil, newGenParamError("devtool.column_default_invalid", i18n.Params{"name": name, "reason": reason})
		}
		// 建表接口只用 isPrimary 标识 id。受控函数固定把 tenant_id 放在复合主键第一位。
		physical := parser.Column{Name: name, SqlType: sqlType, Default: defaultValue, IsNullable: column.Nullable, IsPrimary: column.IsPrimary}
		if name == "tenant_id" {
			if column.IsPrimary {
				return "", nil, newGenParamError("devtool.standard_column_invalid", i18n.Params{"name": "tenant_id", "expected": "isPrimary=false"})
			}
			if defaultValue != "" {
				return "", nil, newGenParamError("devtool.tenant_id_default_forbidden")
			}
			physical.IsPrimary, physical.PrimaryPosition = true, 1
		} else if column.IsPrimary {
			physical.PrimaryPosition = 2
		}
		kind, length, _ := generator.ColumnType(sqlType)
		physical.Type, physical.Length = kind, int64(length)
		physical.SetColumnTypes()
		structure = append(structure, physical)
		columns = append(columns, genVisualTableColumnSpec{
			Name:         name,
			SqlType:      sqlType,
			Comment:      column.Comment,
			IsMultiValue: column.IsMultiValue,
			IsPrimary:    column.IsPrimary,
			Nullable:     column.Nullable,
			DefaultValue: defaultValue,
		})
	}
	if err := validateGenStructure(tableName, structure); err != nil {
		return "", nil, err
	}
	// 在执行 DDL 之前按普通表默认推断做一次最终标识符检查，包括区间、附件和审计字段。
	raw, err := json.Marshal(InferColumns(tableName, structure, consts.GenTypeCrud))
	if err != nil {
		return "", nil, err
	}
	data, err := generator.BuildTplData(tableName, "gen", in.TableComment, "shared", consts.GenTypeCrud, "", string(raw))
	if err != nil {
		return "", nil, err
	}
	if err = validateGenIdentifiers(data); err != nil {
		return "", nil, err
	}
	return tableName, columns, nil
}

func normalizeGenColumnType(sqlType string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(sqlType))
	switch normalized {
	case "timestamp with time zone":
		return "timestamptz", nil
	case "timestamp without time zone":
		return "timestamp", nil
	case "character varying":
		return "varchar", nil
	}
	// 只有目录登记的基本类型可直接用于 DDL。numeric 必须指定精度。
	if normalized != "numeric" && generator.SupportsColumnType(normalized) {
		return normalized, nil
	}
	if genVarcharPattern.MatchString(normalized) {
		return normalized, nil
	}
	if matches := genNumericPattern.FindStringSubmatch(normalized); matches != nil {
		precision, _ := strconv.Atoi(matches[1])
		if precision > generator.MaxNumericPrecision {
			return "", newGenParamError("devtool.numeric_precision_too_large")
		}
		if matches[3] != "" {
			scale, _ := strconv.Atoi(matches[3])
			if scale > precision {
				return "", newGenParamError("devtool.numeric_scale_too_large")
			}
		}
		return normalized, nil
	}
	return "", newGenParamError("devtool.column_type_unsupported", i18n.Params{"type": sqlType})
}

func normalizeGenDefaultValue(value string) (string, error) {
	normalized := strings.TrimSpace(value)
	if normalized == "" {
		return "", nil
	}
	lower := strings.ToLower(normalized)
	switch lower {
	case "null", "true", "false", "now()":
		return lower, nil
	}
	if strings.EqualFold(normalized, "current_timestamp") {
		return "CURRENT_TIMESTAMP", nil
	}
	if genIntegerPattern.MatchString(normalized) || genDecimalPattern.MatchString(normalized) {
		return normalized, nil
	}
	if strings.HasPrefix(normalized, "'") && strings.HasSuffix(normalized, "'") && len(normalized) >= 2 {
		inner := strings.Trim(normalized, "'")
		if strings.ContainsAny(inner, ";\n\r\\") {
			return "", newGenParamError("devtool.default_string_invalid")
		}
		return quotePgLiteral(inner), nil
	}
	return "", newGenParamError("devtool.default_value_unsupported")
}

// newGenParamError 创建代码生成的输入报错；key 是翻译表里的编码（devtool.*）。
func newGenParamError(key string, params ...i18n.Params) error {
	return inputerror.Invalid(key, params...)
}

func quotePgLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
