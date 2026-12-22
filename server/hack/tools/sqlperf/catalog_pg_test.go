package main

import (
	"os"
	"testing"

	"vogo/internal/test/pgtest"
	"vogo/internal/test/pgtest/pgdsn"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

// 用同一条样本生成多行。即使覆盖索引附带了各不相同的 ID，编码和名称仍须各自满足唯一约束。
func TestGenerateRowsWithCoveringUniqueIndexesPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := t.Context()
	db, err := pgdsn.Open(ctx, os.Getenv(pgtest.PostgresDSNEnv), false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // 临时表只在创建它的连接中可见。
	if _, err = db.ExecContext(ctx, `
		CREATE TEMP TABLE perf_cover (id bigint PRIMARY KEY, tenant_id text, code text, name text, is_default boolean, deleted_at timestamptz);
		CREATE UNIQUE INDEX perf_code ON perf_cover (tenant_id, code) INCLUDE (id) WHERE deleted_at IS NULL;
		CREATE UNIQUE INDEX perf_name ON perf_cover (tenant_id, lower(name)) INCLUDE (id);
		CREATE UNIQUE INDEX perf_default ON perf_cover (tenant_id) WHERE is_default AND deleted_at IS NULL;
	`); err != nil {
		t.Fatal(err)
	}
	tbl := &table{Schema: "pg_temp", Name: "perf_cover", Indexed: map[string]bool{}, Trigram: map[string]bool{}}
	if err = loadColumns(ctx, db, tbl); err != nil {
		t.Fatal(err)
	}
	if err = loadIndexes(ctx, db, tbl); err != nil {
		t.Fatal(err)
	}
	// 每个租户只允许一个默认环境，列规则已限制满足谓词的行数。
	plan := &tablePlan{tbl: tbl, SeedRows: 1, targetRows: 3, overrides: map[string]string{"is_default": "g = 1"}}
	planColumns(plan, nil)
	if plan.Rows != plan.targetRows {
		t.Fatalf("partial index unexpectedly limited the load to %d rows: %v", plan.Rows, plan.Notes)
	}
	code := columnExpr(plan, tbl.column("code"), nil, "test", nil)
	name := columnExpr(plan, tbl.column("name"), nil, "test", nil)
	isDefault := columnExpr(plan, tbl.column("is_default"), nil, "test", nil)
	if _, err = db.ExecContext(ctx, `INSERT INTO pg_temp.perf_cover (id, tenant_id, code, name, is_default)
		SELECT g, 'test', `+code+`, `+name+`, `+isDefault+` FROM generate_series(1, 3) g
		CROSS JOIN (VALUES ('env', 'sample')) AS s(code, name)`); err != nil {
		t.Fatal(err)
	}
}
