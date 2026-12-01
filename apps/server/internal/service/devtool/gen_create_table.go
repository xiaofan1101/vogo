package devtool

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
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

// CreateTable 根据可视化字段配置创建 PostgreSQL 表。
func (s *sGen) CreateTable(ctx context.Context, in model.GenCreateTableInput) (*model.GenCreateTableOutput, error) {
	if err := validateGenCreateTableAccess(bizctx.TenantID(ctx)); err != nil {
		return nil, err
	}
	schemaName, tableName, columns, err := normalizeGenCreateTableInput(in)
	if err != nil {
		return nil, err
	}
	if err = validateGenTargetSchema(ctx, schemaName); err != nil {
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
			"SELECT public.vogo_create_visual_table($1, $2, $3::jsonb, $4)",
			schemaName,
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
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "只有平台管理员可以执行可视化建表")
	}
	return nil
}

func validateGenTargetSchema(ctx context.Context, schemaName string) error {
	if schemaName == "shared" {
		return nil
	}
	count, err := dbmodel.Public(ctx, dao.Tenant).
		Where(do.Tenant{SchemaMode: "isolated", SchemaName: schemaName}).
		Count()
	if err != nil {
		return gerror.Wrap(err, "校验可视化建表目标 schema 失败")
	}
	if count == 0 {
		return newGenParamErrorf("目标 schema 不是已登记的独立租户 schema")
	}
	return nil
}

func normalizeGenCreateTableInput(in model.GenCreateTableInput) (string, string, []genVisualTableColumnSpec, error) {
	schemaName := strings.TrimSpace(in.SchemaName)
	if schemaName == "" {
		schemaName = "shared"
	}
	tableName := strings.TrimSpace(in.TableName)
	if !validateManagedGenSchema(schemaName) || !validateGenIdentifier(tableName) || len(tableName) > maxGenTenantTableNameLength {
		return "", "", nil, newGenParamErrorf("schema 或表名格式不合法")
	}
	if len(in.TableComment) > maxGenTableCommentBytes {
		return "", "", nil, newGenParamErrorf("表注释不能超过 %d 字节", maxGenTableCommentBytes)
	}
	if len(in.Columns) == 0 || len(in.Columns) > maxGenVisualTableColumns {
		return "", "", nil, newGenParamErrorf("字段数量必须在 1 到 %d 之间", maxGenVisualTableColumns)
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
			return "", "", nil, newGenParamErrorf("字段名 %s 格式不合法", column.Name)
		}
		if _, exists := seenNames[name]; exists {
			return "", "", nil, newGenParamErrorf("字段名 %s 重复", name)
		}
		seenNames[name] = struct{}{}
		if len(column.Comment) > maxGenColumnCommentBytes {
			return "", "", nil, newGenParamErrorf("字段 %s 注释不能超过 %d 字节", name, maxGenColumnCommentBytes)
		}
		if len(column.DefaultValue) > maxGenDefaultValueBytes {
			return "", "", nil, newGenParamErrorf("字段 %s 默认值不能超过 %d 字节", name, maxGenDefaultValueBytes)
		}
		if column.IsPrimary {
			primaryCount++
			if primaryCount > 1 {
				return "", "", nil, newGenParamErrorf("最多只能配置一个主键字段")
			}
		}

		sqlType, err := normalizeGenColumnType(column.SqlType)
		if err != nil {
			return "", "", nil, err
		}
		defaultValue, err := normalizeGenDefaultValue(column.DefaultValue)
		if err != nil {
			return "", "", nil, newGenParamErrorf("字段 %s 默认值不合法: %v", name, err)
		}
		if name == "tenant_id" {
			if sqlType != "varchar(32)" || column.Nullable || column.IsPrimary {
				return "", "", nil, newGenParamErrorf("tenant_id 必须是 varchar(32) NOT NULL 且不能作为主键")
			}
			if defaultValue != "" {
				return "", "", nil, newGenParamErrorf("tenant_id 不能设置默认值，必须由受信租户上下文写入")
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
		return "", "", nil, newGenParamErrorf("租户业务表必须包含 tenant_id varchar(32) NOT NULL 字段")
	}
	return schemaName, tableName, columns, nil
}

func validateManagedGenSchema(name string) bool {
	name = strings.TrimSpace(name)
	return name == "shared" || tenancy.IsIsolatedTenantSchema(name)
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

func quotePgLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
