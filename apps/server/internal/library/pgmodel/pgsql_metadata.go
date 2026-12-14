package pgmodel

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gutil"
)

// GoFrame 2.10 quotes qualified tables before converting UPDATE values, then
// DriverWrapperDB.TableFields trims the outer quotes only. PostgreSQL receives
// schema"."table as a regclass and aborts the transaction. Restore the identifier
// quotes at this single driver boundary; actual SQL stays schema-qualified and
// continues to use the original transaction/connection.
type postgresMetadataDriver struct{ *pgsql.Driver }

func init() {
	if err := gdb.Register("pgsql", &postgresMetadataDriver{Driver: &pgsql.Driver{}}); err != nil {
		panic(err)
	}
}

func (d *postgresMetadataDriver) New(core *gdb.Core, _ *gdb.ConfigNode) (gdb.DB, error) {
	return &postgresMetadataDriver{Driver: &pgsql.Driver{Core: core}}, nil
}

var postgresMetadataIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func normalizePostgresMetadataTable(table string) string {
	parts := strings.Split(table, `"."`)
	if len(parts) == 2 && postgresMetadataIdentifier.MatchString(parts[0]) && postgresMetadataIdentifier.MatchString(parts[1]) {
		return `"` + table + `"`
	}
	return table
}

// tableFieldsSQL 与 GoFrame pgsql 驱动读表结构的语句相同，只有两处不同：
//   - 表按 search_path 解析到租户分区时，改读它的父表（pg_partition_root）：分区不带父表上后来加的列注释，
//     而且字段信息应以父表为准；
//   - information_schema.columns 按 schema 和表名一起关联。租户分区与父表同名，每个租户一个 schema，只按表名关联时
//     每个租户的同名表都会被关联一遍，租户越多越慢。
const tableFieldsSQL = `
SELECT
    a.attname                                                                            AS field,
    t.typname                                                                            AS type,
    a.attnotnull                                                                         AS null,
    (CASE WHEN d.contype = 'p' THEN 'pri' WHEN d.contype = 'u' THEN 'uni' ELSE '' END)   AS key,
    ic.column_default                                                                    AS default_value,
    b.description                                                                        AS comment,
    COALESCE(character_maximum_length, numeric_precision, -1)                            AS length,
    numeric_scale                                                                        AS scale
FROM pg_attribute a
    LEFT JOIN pg_class c                 ON a.attrelid = c.oid
    LEFT JOIN pg_namespace n             ON n.oid = c.relnamespace
    LEFT JOIN pg_constraint d            ON d.conrelid = c.oid AND a.attnum = d.conkey[1]
    LEFT JOIN pg_description b           ON a.attrelid = b.objoid AND a.attnum = b.objsubid
    LEFT JOIN pg_type t                  ON a.atttypid = t.oid
    LEFT JOIN information_schema.columns ic
           ON ic.table_schema = n.nspname AND ic.table_name = c.relname AND ic.column_name = a.attname
WHERE c.oid = COALESCE(pg_partition_root('%[1]s'::regclass), '%[1]s'::regclass)
    AND a.attisdropped IS FALSE
    AND a.attnum > 0
ORDER BY a.attnum`

// TableFields 读表的字段信息，结果的组装与 GoFrame pgsql 驱动相同（重复字段按 pri > uni 合并键信息）。
func (d *postgresMetadataDriver) TableFields(ctx context.Context, table string, schema ...string) (map[string]*gdb.TableField, error) {
	link, err := d.SlaveLink(gutil.GetOrDefaultStr(d.GetSchema(), schema...))
	if err != nil {
		return nil, err
	}
	result, err := d.DoSelect(ctx, link, fmt.Sprintf(tableFieldsSQL, normalizePostgresMetadataTable(table)))
	if err != nil {
		return nil, err
	}
	fields := make(map[string]*gdb.TableField, len(result))
	for _, row := range result {
		name := row["field"].String()
		if existing, ok := fields[name]; ok {
			key := row["key"].String()
			if key == "pri" || (key == "uni" && existing.Key != "pri") {
				existing.Key = key
			}
			continue
		}
		fieldType := row["type"].String()
		if length := row["length"].Int(); length > 0 {
			fieldType = fmt.Sprintf("%s(%d)", fieldType, length)
		}
		fields[name] = &gdb.TableField{
			Index:   len(fields),
			Name:    name,
			Type:    fieldType,
			Null:    !row["null"].Bool(),
			Key:     row["key"].String(),
			Default: row["default_value"].Val(),
			Comment: row["comment"].String(),
		}
	}
	return fields, nil
}
