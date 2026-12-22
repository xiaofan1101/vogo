package parser

import (
	"database/sql"
	"github.com/lib/pq"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

// Column 数据库列信息
type Column struct {
	Name            string
	Type            string
	SqlType         string // SQL类型（如 "varchar(255)"）
	Length          int64  // 字段长度
	GoType          string
	TsType          string
	Comment         string
	IsNullable      bool
	IsPrimary       bool
	PrimaryPosition int // 主键约束中的位置，从 1 开始，非主键列为 0
	Identity        bool
	UniqueIndexes   []string // 本列或本列与租户组成的唯一索引，必须覆盖所有活动记录
	HasGIN          bool     // jsonb 原列上可用于 @> 的完整 GIN 索引，包含已软删除的记录
	Default         string
	Index           string // 索引类型（"PRI"/"UNI"/""）
	Extra           string // 额外信息（PostgreSQL中为空）
}

// TableInfo 表信息
type TableInfo struct {
	Name    string
	Comment string
	Columns []Column
}

// ParseTableWithDB 用已有的数据库连接解析表结构，服务端复用应用连接池，不另建连接。
func ParseTableWithDB(db *sql.DB, schema, tableName string) (*TableInfo, error) {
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
			COALESCE(c.character_maximum_length::bigint, 0),
			CASE
				WHEN c.data_type = 'character varying' AND c.character_maximum_length IS NOT NULL THEN 'varchar(' || c.character_maximum_length::text || ')'
				WHEN c.data_type = 'character' THEN 'char(' || COALESCE(c.character_maximum_length::text, '1') || ')'
				WHEN c.data_type = 'numeric' AND c.numeric_precision IS NOT NULL THEN 'numeric(' || c.numeric_precision::text || ',' || c.numeric_scale::text || ')'
				ELSE c.data_type
			END,
			COALESCE(c.column_default, ''),
			c.is_nullable = 'YES',
			COALESCE(pgd.description, ''),
			COALESCE(tc.constraint_type = 'PRIMARY KEY', false),
			COALESCE(tc.constraint_type, ''),
			CASE WHEN tc.constraint_type = 'PRIMARY KEY' THEN kcu.ordinal_position ELSE 0 END,
			c.is_identity = 'YES',
            c.data_type = 'jsonb' AND EXISTS (
                SELECT 1
                  FROM pg_catalog.pg_index i
                  JOIN pg_catalog.pg_class idx ON idx.oid = i.indexrelid
                  JOIN pg_catalog.pg_am am ON am.oid = idx.relam AND am.amname = 'gin'
                  JOIN pg_catalog.pg_opclass op ON op.oid = i.indclass[array_position(i.indkey::smallint[], c.ordinal_position::smallint)]
                 WHERE i.indrelid = st.oid AND i.indisvalid AND i.indisready AND i.indpred IS NULL
                   AND op.opcname IN ('jsonb_ops', 'jsonb_path_ops')
            ),
            ARRAY(
                SELECT idx.relname
                  FROM pg_catalog.pg_index i
                  JOIN pg_catalog.pg_class idx ON idx.oid = i.indexrelid
                 WHERE i.indrelid = st.oid AND i.indisunique AND i.indisvalid AND i.indisready
                   AND i.indexprs IS NULL
                   AND (i.indpred IS NULL OR pg_get_expr(i.indpred, i.indrelid) = '(deleted_at IS NULL)')
                   AND ((i.indnkeyatts = 1 AND i.indkey[0] = c.ordinal_position)
                     OR (i.indnkeyatts = 2 AND EXISTS (
                       SELECT 1 FROM pg_catalog.pg_attribute a
                        WHERE a.attrelid = st.oid AND a.attname = 'tenant_id'
                          AND ((i.indkey[0] = c.ordinal_position AND i.indkey[1] = a.attnum)
                            OR (i.indkey[1] = c.ordinal_position AND i.indkey[0] = a.attnum))
                     )))
                 ORDER BY idx.relname
            )
		FROM information_schema.columns c
        JOIN pg_catalog.pg_namespace ns ON ns.nspname = c.table_schema
        JOIN pg_catalog.pg_class st ON st.relnamespace = ns.oid AND st.relname = c.table_name
		LEFT JOIN pg_catalog.pg_description pgd ON pgd.objoid = st.oid AND pgd.objsubid = c.ordinal_position
		LEFT JOIN information_schema.key_column_usage kcu ON kcu.table_schema = c.table_schema AND kcu.table_name = c.table_name AND kcu.column_name = c.column_name
		LEFT JOIN information_schema.table_constraints tc ON tc.table_schema = kcu.table_schema AND tc.table_name = kcu.table_name AND tc.constraint_name = kcu.constraint_name AND tc.constraint_type IN ('PRIMARY KEY', 'UNIQUE')
		WHERE c.table_schema = $1 AND c.table_name = $2
		ORDER BY c.ordinal_position
	`, schema, tableName)
	if err != nil {
		return nil, gerror.Wrap(err, "查询列信息失败")
	}
	defer rows.Close()

	for rows.Next() {
		var col Column
		var constraintType string
		err = rows.Scan(&col.Name, &col.Type, &col.Length, &col.SqlType, &col.Default, &col.IsNullable, &col.Comment, &col.IsPrimary, &constraintType, &col.PrimaryPosition, &col.Identity, &col.HasGIN, pq.Array(&col.UniqueIndexes))
		if err != nil {
			return nil, err
		}
		// 映射约束类型
		switch constraintType {
		case "PRIMARY KEY":
			col.Index = "PRI"
		case "UNIQUE":
			col.Index = "UNI"
		default:
			col.Index = ""
		}
		col.Extra = ""
		col.SetColumnTypes()
		// 约束按列位置相邻返回。多条约束合成一列，主键优先于唯一约束。
		if n := len(info.Columns); n > 0 && info.Columns[n-1].Name == col.Name {
			if col.IsPrimary || info.Columns[n-1].Index == "" {
				info.Columns[n-1] = col
			}
			continue
		}
		info.Columns = append(info.Columns, col)
	}

	return info, rows.Err()
}

// pgTypeToGoType 把 PostgreSQL 类型映射成生成代码的 Go 类型。只有 bigint 映射成 int64：生成模板把 int64 当作雪花 ID，
// JSON 按字符串输出、TS 用 string；integer、smallint 是普通数字，映射成 int，JSON 和 TS 都是数字。
// SetColumnTypes 统一数据库目录读取和建表预检使用的 Go、TS 类型。
func (col *Column) SetColumnTypes() {
	col.GoType = pgTypeToGoType(col.Type)
	col.TsType = pgTypeToTsType(col.Type)
}

func pgTypeToGoType(pgType string) string {
	switch strings.ToLower(pgType) {
	case "bigint", "int8":
		return "int64"
	case "integer", "int", "int4", "smallint", "int2":
		return "int"
	case "boolean", "bool":
		return "bool"
	case "character varying", "varchar", "text", "char", "character":
		return "string"
	case "timestamp with time zone", "timestamptz", "timestamp without time zone", "timestamp":
		return "*gtime.Time"
	case "date":
		return "*gtime.Time"
	case "real", "double precision", "float4", "float8":
		return "float64"
	case "jsonb", "json":
		return "*gjson.Json"
	default:
		return "string"
	}
}

func pgTypeToTsType(pgType string) string {
	switch strings.ToLower(pgType) {
	case "bigint", "int8":
		return "string"
	case "integer", "int", "int4", "smallint", "int2",
		"real", "double precision", "float4", "float8":
		return "number"
	case "boolean", "bool":
		return "boolean"
	case "jsonb", "json":
		return "unknown"
	default:
		return "string"
	}
}
