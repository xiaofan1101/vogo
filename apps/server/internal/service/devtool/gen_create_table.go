package devtool

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
)

var (
	genIdentifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	genVarcharPattern    = regexp.MustCompile(`^varchar\(([1-9][0-9]{0,3})\)$`)
	genNumericPattern    = regexp.MustCompile(`^numeric\(([1-9][0-9]?)(,([0-9]+))?\)$`)
	genIntegerPattern    = regexp.MustCompile(`^-?[0-9]+$`)
	genDecimalPattern    = regexp.MustCompile(`^-?[0-9]+\.[0-9]+$`)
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
	IsPrimary    bool   `json:"isPrimary"`
	Nullable     bool   `json:"nullable"`
	DefaultValue string `json:"defaultValue"`
}

// CreateTable 根据可视化字段配置在共享 schema 中创建租户业务表。
func (s *sGen) CreateTable(ctx context.Context, in model.GenCreateTableInput) (*model.GenCreateTableOutput, error) {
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

	if err := g.DB("ddl").Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO pg_catalog, pg_temp"); err != nil {
			return gerror.Wrap(err, "收紧可视化建表 search_path 失败")
		}
		if _, err := tx.ExecContext(
			ctx,
			"SELECT public.vogo_create_visual_table($1, $2::jsonb, $3)",
			tableName,
			string(columnsJSON),
			in.TableComment,
		); err != nil {
			return gerror.Wrap(err, "执行受控可视化建表失败")
		}
		return nil
	}); err != nil {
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
	if !validateGenIdentifier(tableName) || len(tableName) > maxGenTenantTableNameLength {
		return "", nil, newGenParamError("devtool.table_name_invalid")
	}
	if len(in.TableComment) > maxGenTableCommentBytes {
		return "", nil, newGenParamError("devtool.table_comment_too_long", i18n.Params{"max": maxGenTableCommentBytes})
	}
	if len(in.Columns) == 0 || len(in.Columns) > maxGenVisualTableColumns {
		return "", nil, newGenParamError("devtool.column_count_invalid", i18n.Params{"max": maxGenVisualTableColumns})
	}

	var (
		columns      = make([]genVisualTableColumnSpec, 0, len(in.Columns))
		seenNames    = make(map[string]struct{}, len(in.Columns))
		hasTenantId  bool
		primaryCount int
	)
	for _, column := range in.Columns {
		name := strings.TrimSpace(column.Name)
		if !validateGenIdentifier(name) {
			return "", nil, newGenParamError("devtool.column_name_invalid", i18n.Params{"name": column.Name})
		}
		if _, exists := seenNames[name]; exists {
			return "", nil, newGenParamError("devtool.column_name_duplicate", i18n.Params{"name": name})
		}
		seenNames[name] = struct{}{}
		if len(column.Comment) > maxGenColumnCommentBytes {
			return "", nil, newGenParamError("devtool.column_comment_too_long", i18n.Params{"name": name, "max": maxGenColumnCommentBytes})
		}
		if len(column.DefaultValue) > maxGenDefaultValueBytes {
			return "", nil, newGenParamError("devtool.column_default_too_long", i18n.Params{"name": name, "max": maxGenDefaultValueBytes})
		}
		if column.IsPrimary {
			primaryCount++
			if primaryCount > 1 {
				return "", nil, newGenParamError("devtool.primary_key_too_many")
			}
		}

		sqlType, err := normalizeGenColumnType(column.SqlType)
		if err != nil {
			return "", nil, err
		}
		defaultValue, err := normalizeGenDefaultValue(column.DefaultValue)
		if err != nil {
			// normalizeGenDefaultValue 只返回按编码创建的报错，原因按同一语言翻译后代入。
			reason, _ := inputerror.Message(err)
			return "", nil, newGenParamError("devtool.column_default_invalid", i18n.Params{"name": name, "reason": reason})
		}
		if name == "tenant_id" {
			if sqlType != "varchar(32)" || column.Nullable || column.IsPrimary {
				return "", nil, newGenParamError("devtool.tenant_id_column_invalid")
			}
			if defaultValue != "" {
				return "", nil, newGenParamError("devtool.tenant_id_default_forbidden")
			}
			hasTenantId = true
		}
		columns = append(columns, genVisualTableColumnSpec{
			Name:         name,
			SqlType:      sqlType,
			Comment:      column.Comment,
			IsPrimary:    column.IsPrimary,
			Nullable:     column.Nullable,
			DefaultValue: defaultValue,
		})
	}
	if !hasTenantId {
		return "", nil, newGenParamError("devtool.tenant_id_column_required")
	}
	return tableName, columns, nil
}

func validateGenIdentifier(name string) bool {
	name = strings.TrimSpace(name)
	return len(name) <= 63 && genIdentifierPattern.MatchString(name)
}

func normalizeGenColumnType(sqlType string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(sqlType))
	switch normalized {
	case "bigint", "bigserial", "integer", "serial", "smallint", "boolean", "text", "jsonb", "date", "timestamp", "timestamptz":
		return normalized, nil
	}
	if genVarcharPattern.MatchString(normalized) {
		return normalized, nil
	}
	if matches := genNumericPattern.FindStringSubmatch(normalized); matches != nil {
		precision, _ := strconv.Atoi(matches[1])
		if precision > 38 {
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
