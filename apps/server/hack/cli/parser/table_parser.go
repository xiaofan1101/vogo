package parser

import (
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/lib/pq"
)

// Column 数据库列信息
type Column struct {
	Name       string
	Type       string
	GoType     string
	TsType     string
	Comment    string
	IsNullable bool
	IsPrimary  bool
	Default    string
}

// TableInfo 表信息
type TableInfo struct {
	Name    string
	Comment string
	Columns []Column
}

// ParseTable 解析数据库表结构
func ParseTable(dsn, schema, tableName string) (*TableInfo, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}
	defer db.Close()

	info := &TableInfo{Name: tableName}

	// 获取表注释
	_ = db.QueryRow(
		"SELECT COALESCE(obj_description(c.oid), '') FROM pg_class c JOIN pg_namespace n ON c.relnamespace = n.oid WHERE c.relname = $1 AND n.nspname = $2",
		tableName, schema,
	).Scan(&info.Comment)
	if info.Comment == "" {
		info.Comment = tableName
	}

	// 获取列信息
	rows, err := db.Query(`
		SELECT
			c.column_name,
			c.data_type,
			COALESCE(c.column_default, ''),
			c.is_nullable = 'YES',
			COALESCE(pgd.description, ''),
			COALESCE(tc.constraint_type = 'PRIMARY KEY', false)
		FROM information_schema.columns c
		LEFT JOIN pg_catalog.pg_statio_all_tables st ON st.schemaname = c.table_schema AND st.relname = c.table_name
		LEFT JOIN pg_catalog.pg_description pgd ON pgd.objoid = st.relid AND pgd.objsubid = c.ordinal_position
		LEFT JOIN information_schema.key_column_usage kcu ON kcu.table_schema = c.table_schema AND kcu.table_name = c.table_name AND kcu.column_name = c.column_name
		LEFT JOIN information_schema.table_constraints tc ON tc.table_schema = kcu.table_schema AND tc.table_name = kcu.table_name AND tc.constraint_name = kcu.constraint_name AND tc.constraint_type = 'PRIMARY KEY'
		WHERE c.table_schema = $1 AND c.table_name = $2
		ORDER BY c.ordinal_position
	`, schema, tableName)
	if err != nil {
		return nil, fmt.Errorf("查询列信息失败: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var col Column
		err = rows.Scan(&col.Name, &col.Type, &col.Default, &col.IsNullable, &col.Comment, &col.IsPrimary)
		if err != nil {
			return nil, err
		}
		col.GoType = pgTypeToGoType(col.Type)
		col.TsType = pgTypeToTsType(col.Type)
		info.Columns = append(info.Columns, col)
	}

	return info, nil
}

func pgTypeToGoType(pgType string) string {
	switch strings.ToLower(pgType) {
	case "bigint", "integer", "int", "int4", "int8":
		return "int64"
	case "smallint", "int2":
		return "int"
	case "boolean", "bool":
		return "bool"
	case "character varying", "varchar", "text", "char", "character":
		return "string"
	case "timestamp with time zone", "timestamptz", "timestamp without time zone", "timestamp":
		return "*gtime.Time"
	case "date":
		return "*gtime.Time"
	case "numeric", "decimal", "real", "double precision", "float4", "float8":
		return "float64"
	case "jsonb", "json":
		return "*gjson.Json"
	default:
		return "string"
	}
}

func pgTypeToTsType(pgType string) string {
	switch strings.ToLower(pgType) {
	case "bigint", "integer", "int", "int4", "int8", "smallint", "int2",
		"numeric", "decimal", "real", "double precision", "float4", "float8":
		return "number"
	case "boolean", "bool":
		return "boolean"
	case "jsonb", "json":
		return "Record<string, any>"
	default:
		return "string"
	}
}
