package main

import (
	"slices"
	"testing"
)

// 写语句反复回滚会撑大表，排在它后面的查询会测出实际没有的慢（通知收件统计从 24 毫秒变成 470 毫秒），所以查询必须先测完。
func TestBenchMeasuresReadsBeforeWrites(t *testing.T) {
	var items []benchItem
	for _, it := range [][2]string{{"UPDATE", "u1"}, {"SELECT", "s1"}, {"INSERT", "i1"}, {"SELECT", "s2"}} {
		items = append(items, benchItem{result: &benchResult{Kind: it[0], Key: it[1]}})
	}
	var got []string
	for _, it := range readsFirst(items) {
		got = append(got, it.result.Key)
	}
	if want := []string{"s1", "s2", "u1", "i1"}; !slices.Equal(got, want) {
		t.Errorf("readsFirst = %v, want %v", got, want)
	}
}
