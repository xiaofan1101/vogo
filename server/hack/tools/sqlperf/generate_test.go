package main

import (
	"strings"
	"testing"
)

// 带 deleted_at IS NULL 条件的部分唯一索引，生成器原来挑 deleted_at 让每行不同，结果几乎每行都是已删除（订单、运行环境的
// 列表在大库上全是空的）。现在不挑它：找不到别的列就只装样本行数，并提示去 profile.yaml 写列规则。
func TestPlanColumnsNeverSatisfiesAUniqueIndexWithDeletedAt(t *testing.T) {
	p := &tablePlan{Name: "tenant_order", targetRows: 100_000, targetSmall: 10, SeedRows: 3, tbl: &table{Name: "tenant_order", Columns: []column{
		{Name: "id", TypName: "int8"}, {Name: "tenant_id", TypName: "varchar"}, {Name: "is_default", TypName: "bool"},
		{Name: "created_at", TypName: "timestamptz"}, {Name: "deleted_at", TypName: "timestamptz"},
	}, Uniques: []uniqueIndex{{Name: "uk_default", Columns: []string{"tenant_id", "is_default", "deleted_at"}}}}}

	planColumns(p, map[string]*tablePlan{})

	if mode := p.Columns["deleted_at"].Mode; mode != modeSoftDelete {
		t.Errorf("deleted_at must keep the 5%% soft-delete rule, got %q", mode)
	}
	if p.Rows != p.SeedRows || len(p.Notes) == 0 {
		t.Errorf("an index nothing can satisfy must load only the seed rows with a note, got rows=%d notes=%v", p.Rows, p.Notes)
	}
}

// 写入时间随行号递增（和行在表里的存放顺序一致），越近越密；其他时间列照旧随机平移。
func TestInsertTimeColumnsGrowWithTheRowNumber(t *testing.T) {
	p := &tablePlan{Name: "sys_log", targetRows: 1000, targetSmall: 10, SeedRows: 3, tbl: &table{Name: "sys_log", Columns: []column{
		{Name: "id", TypName: "int8"}, {Name: "created_at", TypName: "timestamptz"}, {Name: "updated_at", TypName: "timestamptz"},
	}}}

	planColumns(p, map[string]*tablePlan{})

	if mode := p.Columns["created_at"].Mode; mode != modeInsertTime {
		t.Fatalf("created_at must follow the row number, got %q", mode)
	}
	if mode := p.Columns["updated_at"].Mode; mode != modeShift {
		t.Errorf("other time columns keep the random shift, got %q", mode)
	}
	expr := columnExpr(p, p.tbl.column("created_at"), nil, "t1", func(t *tablePlan) int64 { return t.Rows })
	if want := "power(1 - g::float8 / 1000, 2)"; !strings.Contains(expr, want) {
		t.Errorf("created_at expression %q must contain %q", expr, want)
	}
}
