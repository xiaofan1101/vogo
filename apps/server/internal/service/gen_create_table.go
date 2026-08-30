package service

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/model"
)

var (
	genIdentifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	genVarcharPattern    = regexp.MustCompile(`^varchar\(([1-9][0-9]{0,3})\)$`)
	genNumericPattern    = regexp.MustCompile(`^numeric\(([1-9][0-9]?)(,([0-9]+))?\)$`)
	genIntegerPattern    = regexp.MustCompile(`^-?[0-9]+$`)
	genDecimalPattern    = regexp.MustCompile(`^-?[0-9]+\.[0-9]+$`)
)

// CreateTable 根据可视化字段配置创建 PostgreSQL 表。
func (s *sGen) CreateTable(ctx context.Context, in model.GenCreateTableInput) (*model.GenCreateTableOutput, error) {
	stmts, err := buildCreateTableSQL(in)
	if err != nil {
		return nil, err
	}

	if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		for _, stmt := range stmts {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return &model.GenCreateTableOutput{TableName: in.TableName}, nil
}

func buildCreateTableSQL(in model.GenCreateTableInput) ([]string, error) {
	schemaName := strings.TrimSpace(in.SchemaName)
	if schemaName == "" {
		schemaName = "shared"
	}
	tableName := strings.TrimSpace(in.TableName)
	if !validateGenIdentifier(schemaName) || !validateGenIdentifier(tableName) {
		return nil, newGenParamErrorf("schema 或表名格式不合法")
	}
	if len(in.Columns) == 0 {
		return nil, newGenParamErrorf("字段不能为空")
	}

	var columnDefs []string
	for _, column := range in.Columns {
		name := strings.TrimSpace(column.Name)
		if !validateGenIdentifier(name) {
			return nil, newGenParamErrorf("字段名 %s 格式不合法", column.Name)
		}
		sqlType, err := normalizeGenColumnType(column.SqlType)
		if err != nil {
			return nil, err
		}

		def := quotePgIdentifier(name) + " " + sqlType
		if column.IsPrimary {
			def += " PRIMARY KEY"
		}
		if !column.Nullable && !column.IsPrimary {
			def += " NOT NULL"
		}
		defaultValue, err := normalizeGenDefaultValue(column.DefaultValue)
		if err != nil {
			return nil, newGenParamErrorf("字段 %s 默认值不合法: %v", name, err)
		}
		if defaultValue != "" {
			def += " DEFAULT " + defaultValue
		}
		columnDefs = append(columnDefs, def)
	}

	qualifiedTable := quotePgIdentifier(schemaName) + "." + quotePgIdentifier(tableName)
	stmts := []string{
		fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", quotePgIdentifier(schemaName)),
		fmt.Sprintf("CREATE TABLE %s (\n  %s\n)", qualifiedTable, strings.Join(columnDefs, ",\n  ")),
	}
	if in.TableComment != "" {
		stmts = append(stmts, fmt.Sprintf("COMMENT ON TABLE %s IS %s", qualifiedTable, quotePgLiteral(in.TableComment)))
	}
	for _, column := range in.Columns {
		if column.Comment == "" {
			continue
		}
		stmts = append(stmts, fmt.Sprintf(
			"COMMENT ON COLUMN %s.%s IS %s",
			qualifiedTable,
			quotePgIdentifier(column.Name),
			quotePgLiteral(column.Comment),
		))
	}
	return stmts, nil
}

func validateGenIdentifier(name string) bool {
	return genIdentifierPattern.MatchString(strings.TrimSpace(name))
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
			return "", newGenParamErrorf("numeric 精度不能超过 38")
		}
		if matches[3] != "" {
			scale, _ := strconv.Atoi(matches[3])
			if scale > precision {
				return "", newGenParamErrorf("numeric 小数位不能大于精度")
			}
		}
		return normalized, nil
	}
	return "", newGenParamErrorf("不支持的字段类型: %s", sqlType)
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
			return "", newGenParamErrorf("字符串默认值包含非法字符")
		}
		return quotePgLiteral(inner), nil
	}
	return "", newGenParamErrorf("仅支持数字、布尔值、now()、CURRENT_TIMESTAMP 或单引号字符串")
}

func newGenParamErrorf(format string, args ...interface{}) error {
	return gerror.NewCodef(gcode.New(consts.CodeParamInvalid, "", nil), format, args...)
}

func quotePgIdentifier(name string) string {
	return `"` + strings.ReplaceAll(strings.TrimSpace(name), `"`, `""`) + `"`
}

func quotePgLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
