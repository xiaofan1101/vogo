package main

import (
	"slices"
	"testing"

	"vogo/internal/test/sqlrecord"
)

const (
	matchedForm = `SELECT * FROM "t" WHERE ("id" IN ((SELECT "page_key" FROM ((SELECT id AS page_key FROM "t" WHERE "name" ILIKE $1) OFFSET 0) AS matched ORDER BY page_key ASC LIMIT 10 OFFSET 0))) ORDER BY id ASC`
	directForm  = `SELECT * FROM "t" WHERE ("id" IN ((SELECT "id" FROM "t" WHERE "name" ILIKE $1 ORDER BY id ASC LIMIT 10 OFFSET 0))) ORDER BY id ASC`
)

func planReturning(rows, matched float64) map[string]any {
	return map[string]any{"Actual Rows": rows, "Actual Loops": 1.0, "Plans": []any{
		map[string]any{"Node Type": "Subquery Scan", "Alias": "matched", "Actual Rows": matched, "Actual Loops": 1.0},
	}}
}

// 大表列表按总数选写法：不超过 1 万条时先取全部命中行再排序，更多时直接按顺序翻。回放时换了关键字，命中行数和选写法时
// 不一样，测出来的慢实际不会发生，不能算慢查询，也不能进并发测试。
func TestLargePageFormsAreOnlyJudgedWhereTheCodeUsesThem(t *testing.T) {
	cases := []struct {
		name      string
		statement string
		variant   string
		largePage bool
		plan      map[string]any
		unused    bool
	}{
		{"命中不超过上限时先取全部命中行", matchedForm, "base", true, planReturning(10, 10_000), false},
		{"命中超过上限不会先取全部命中行", matchedForm, "kw-common", true, planReturning(10, 10_001), true},
		{"命中多时直接按顺序翻", directForm, "base", true, planReturning(10, 0), false},
		{"不够一页说明命中很少，不会直接按顺序翻", directForm, "base", true, planReturning(3, 0), true},
		{"跳到中间的一页不按行数判断", directForm, "deep-page", true, planReturning(0, 0), false},
		{"普通列表总是直接按顺序翻", directForm, "base", false, planReturning(0, 0), false},
	}
	for _, c := range cases {
		if got := unusedLargePageForm(c.statement, c.variant, c.largePage, c.plan); (got != "") != c.unused {
			t.Errorf("%s：unusedLargePageForm = %q，want unused %v", c.name, got, c.unused)
		}
	}
}

// 先取全部命中行的写法只用在 1 万条以内，没有「跳到几百万行处」这种页；屏障的 OFFSET 0 也不能被换成别的数。
func TestMatchedFormHasNoDeepPageVariant(t *testing.T) {
	matched := &prepared{sql: matchedForm, hasLike: true}
	if got := matched.variants(); slices.Contains(got, "deep-page") {
		t.Errorf("variants of the matched form = %v, want no deep-page", got)
	}
	direct := &prepared{sql: directForm, hasLike: true}
	if got := direct.variants(); !slices.Contains(got, "deep-page") {
		t.Errorf("variants of the direct form = %v, want deep-page", got)
	}
}

func TestLargePageCallersAreThoseWithTheMatchedForm(t *testing.T) {
	got := largePageCallers([]*sqlrecord.Shape{
		{SQL: matchedForm, Callers: map[string]int{"vogo/internal/service/a.List": 1}},
		{SQL: directForm, Callers: map[string]int{"vogo/internal/service/a.Other": 1}},
	})
	// 查的时候用的是结果里的函数名，采集记录里的全名要先转成同一种写法。
	if name := topName(map[string]int{"vogo/internal/service/a.List": 1}); len(got) != 1 || !got[name] {
		t.Errorf("largePageCallers = %v, want only %s", got, name)
	}
}
