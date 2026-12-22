package main

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"strings"

	"github.com/lib/pq"
)

type column struct {
	Name     string
	Type     string // format_type，例如 character varying(64)
	TypName  string // 基础类型名，例如 varchar、int8、timestamptz
	NotNull  bool
	HasDef   bool
	DefExpr  string
	MaxLen   int // varchar(n) 的 n，没有上限时为 0
	Position int
}

type uniqueIndex struct {
	Name             string
	Columns          []string // 键列及键表达式引用的列
	PredicateColumns []string // 部分唯一索引的 WHERE 条件引用的列
}

type table struct {
	Schema      string // shared 或 public
	Name        string
	Partitioned bool
	HasTenant   bool
	Columns     []column
	Uniques     []uniqueIndex
	Trigram     map[string]bool
	Indexed     map[string]bool     // 出现在索引键里的列，不含 INCLUDE 附带的列
	Enums       map[string][]string // 单列 CHECK 约束允许的取值（status IN ('a','b') 这类）
}

func (t *table) column(name string) *column {
	for i := range t.Columns {
		if t.Columns[i].Name == name {
			return &t.Columns[i]
		}
	}
	return nil
}

// loadCatalog 读 shared 的分区父表和 public 的普通表。
func loadCatalog(ctx context.Context, db *sql.DB) (map[string]*table, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT n.nspname, c.relname, c.relkind = 'p'
		  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE (n.nspname = 'shared' AND c.relkind = 'p') OR (n.nspname = 'public' AND c.relkind = 'r')`)
	if err != nil {
		return nil, err
	}
	tables := map[string]*table{}
	for rows.Next() {
		t := &table{Trigram: map[string]bool{}, Indexed: map[string]bool{}, Enums: map[string][]string{}}
		if err = rows.Scan(&t.Schema, &t.Name, &t.Partitioned); err != nil {
			rows.Close()
			return nil, err
		}
		tables[t.Name] = t
	}
	rows.Close()
	for _, t := range tables {
		if err = loadColumns(ctx, db, t); err != nil {
			return nil, err
		}
		if err = loadIndexes(ctx, db, t); err != nil {
			return nil, err
		}
		if err = loadEnums(ctx, db, t); err != nil {
			return nil, err
		}
	}
	return tables, nil
}

func loadColumns(ctx context.Context, db *sql.DB, t *table) error {
	rows, err := db.QueryContext(ctx, `
		SELECT a.attname, format_type(a.atttypid, a.atttypmod), ty.typname, a.attnotnull, a.atthasdef,
		       CASE WHEN ty.typname IN ('varchar', 'bpchar') AND a.atttypmod > 4 THEN a.atttypmod - 4 ELSE 0 END, a.attnum,
		       coalesce(pg_get_expr(d.adbin, d.adrelid), '')
		  FROM pg_attribute a JOIN pg_type ty ON ty.oid = a.atttypid
		  LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		 WHERE a.attrelid = ($1 || '.' || $2)::regclass AND a.attnum > 0 AND NOT a.attisdropped AND a.attgenerated = ''
		 ORDER BY a.attnum`, t.Schema, t.Name)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c column
		if err = rows.Scan(&c.Name, &c.Type, &c.TypName, &c.NotNull, &c.HasDef, &c.MaxLen, &c.Position, &c.DefExpr); err != nil {
			return err
		}
		t.Columns = append(t.Columns, c)
		if c.Name == "tenant_id" {
			t.HasTenant = true
		}
	}
	return rows.Err()
}

func loadIndexes(ctx context.Context, db *sql.DB, t *table) error {
	// indkey 末尾还有 INCLUDE 列，只有前 indnkeyatts 项参与唯一性判断。
	// 表达式单独从 indexprs 取，避免把附带列或部分索引的过滤条件当成键。
	rows, err := db.QueryContext(ctx, `
		SELECT ic.relname, ix.indisunique, pg_get_indexdef(ix.indexrelid),
		       ARRAY(SELECT a.attname
		               FROM unnest(ix.indkey) WITH ORDINALITY AS k(attnum, pos)
		               JOIN pg_attribute a ON a.attrelid = ix.indrelid AND a.attnum = k.attnum
		              WHERE k.pos <= ix.indnkeyatts AND k.attnum > 0
		              ORDER BY k.pos),
		       COALESCE(pg_get_expr(ix.indexprs, ix.indrelid), ''),
		       COALESCE(pg_get_expr(ix.indpred, ix.indrelid), '')
		  FROM pg_index ix JOIN pg_class ic ON ic.oid = ix.indexrelid
		 WHERE ix.indrelid = ($1 || '.' || $2)::regclass`, t.Schema, t.Name)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name, def, expressions, predicate string
		var unique bool
		var cols pq.StringArray
		if err = rows.Scan(&name, &unique, &def, &cols, &expressions, &predicate); err != nil {
			return err
		}
		if expressions != "" {
			for _, col := range expressionColumns(t, expressions) {
				if !slices.Contains(cols, col) {
					cols = append(cols, col)
				}
			}
		}
		for _, c := range cols {
			t.Indexed[c] = true
		}
		if strings.Contains(def, "gin_trgm_ops") {
			for _, c := range t.Columns {
				if strings.Contains(def, "("+c.Name+" gin_trgm_ops") {
					t.Trigram[c.Name] = true
				}
			}
		}
		if !unique {
			continue
		}
		t.Uniques = append(t.Uniques, uniqueIndex{
			Name: name, Columns: cols, PredicateColumns: expressionColumns(t, predicate),
		})
	}
	return rows.Err()
}

var enumLiteral = regexp.MustCompile(`'((?:[^']|'')*)'`)

// loadEnums 读单列 CHECK 约束里列出的取值。
func loadEnums(ctx context.Context, db *sql.DB, t *table) error {
	rows, err := db.QueryContext(ctx, `
		SELECT a.attname, pg_get_constraintdef(c.oid) FROM pg_constraint c
		  JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
		 WHERE c.conrelid = ($1 || '.' || $2)::regclass AND c.contype = 'c' AND array_length(c.conkey, 1) = 1`, t.Schema, t.Name)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var col, def string
		if err = rows.Scan(&col, &def); err != nil {
			return err
		}
		if !strings.Contains(def, "ANY") && !strings.Contains(def, " IN ") {
			continue
		}
		for _, m := range enumLiteral.FindAllStringSubmatch(def, -1) {
			t.Enums[col] = append(t.Enums[col], m[1])
		}
	}
	return rows.Err()
}

// expressionColumns 找索引键表达式或过滤条件引用的列。
func expressionColumns(t *table, expressions string) []string {
	if expressions == "" {
		return nil
	}
	expressions = "(" + expressions + ")"
	var cols []string
	for _, c := range t.Columns {
		for _, quote := range []string{"(" + c.Name + ")", "(" + c.Name + ",", " " + c.Name + ")", " " + c.Name + ",", "(" + c.Name + " ", " " + c.Name + " "} {
			if strings.Contains(expressions, quote) {
				cols = append(cols, c.Name)
				break
			}
		}
	}
	return cols
}

func isTextType(c *column) bool {
	switch c.TypName {
	case "varchar", "text", "bpchar", "citext":
		return true
	}
	return false
}

func isIntType(c *column) bool {
	switch c.TypName {
	case "int2", "int4", "int8":
		return true
	}
	return false
}

func isTimeType(c *column) bool {
	switch c.TypName {
	case "timestamptz", "timestamp", "date":
		return true
	}
	return false
}
