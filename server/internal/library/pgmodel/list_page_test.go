package pgmodel

import (
	"math"
	"testing"
)

func TestNearestSliceSkipsTheFewestRows(t *testing.T) {
	const size = 100
	cases := map[string]struct {
		start    int
		position ListPosition
		want     pageSlice
	}{
		"第一页从开头取":          {0, ListPosition{KnownTotal: 1000, AnchorId: 9, AnchorIndex: 100}, pageSlice{fromStart, false, 0, size}},
		"没有线索时从开头数":        {900_000, ListPosition{}, pageSlice{fromStart, false, 900_000, size}},
		"后半段从末尾倒数":         {900_000, ListPosition{KnownTotal: 1_000_000}, pageSlice{fromEnd, true, 99_900, size}},
		"最后一页不满一页":         {950, ListPosition{KnownTotal: 1005}, pageSlice{fromEnd, true, 0, 55}},
		"前半段仍从开头数":         {100_000, ListPosition{KnownTotal: 1_000_000}, pageSlice{fromStart, false, 100_000, size}},
		"页码超出已知总数时从开头数":    {2000, ListPosition{KnownTotal: 1000}, pageSlice{fromStart, false, 2000, size}},
		"下一页接着当前页末行":       {500_100, ListPosition{KnownTotal: 1_000_000, AnchorId: 9, AnchorIndex: 500_099}, pageSlice{fromAnchor, false, 0, size}},
		"往后跳三页":            {500_300, ListPosition{AnchorId: 9, AnchorIndex: 500_099}, pageSlice{fromAnchor, false, 200, size}},
		"上一页从当前页首行往前取":     {499_900, ListPosition{AnchorId: 9, AnchorIndex: 500_000}, pageSlice{fromAnchor, true, 0, size}},
		"往前跳三页":            {499_700, ListPosition{AnchorId: 9, AnchorIndex: 500_000}, pageSlice{fromAnchor, true, 200, size}},
		"当前行在要取的这一页里时不从它数": {500_000, ListPosition{AnchorId: 9, AnchorIndex: 500_050}, pageSlice{fromStart, false, 500_000, size}},
		"离末尾更近时不从当前页数":     {999_900, ListPosition{KnownTotal: 1_000_000, AnchorId: 9, AnchorIndex: 99}, pageSlice{fromEnd, true, 0, size}},
		"序号是负数的线索不用":       {500, ListPosition{AnchorId: 9, AnchorIndex: -1}, pageSlice{fromStart, false, 500, size}},
		"往前取时前面不足一页不从当前页数": {0, ListPosition{AnchorId: 9, AnchorIndex: 50}, pageSlice{fromStart, false, 0, size}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := nearestSlice(c.start, size, c.position); got != c.want {
				t.Fatalf("nearestSlice() = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestPageStartNeverOverflows(t *testing.T) {
	if got := pageStart(3, 20); got != 40 {
		t.Fatalf("pageStart(3, 20) = %d", got)
	}
	if got := pageStart(math.MaxInt, 100); got != math.MaxInt-100 {
		t.Fatalf("a huge page must stay inside the integer range, got %d", got)
	}
}

func TestOrderReversesExactly(t *testing.T) {
	cases := map[string]struct {
		reversed, columns string
		comparable        bool
	}{
		"l.created_at DESC, l.id DESC":    {"l.created_at ASC, l.id ASC", "l.created_at, l.id", true},
		"sort ASC, id ASC":                {"sort DESC, id DESC", "sort, id", true},
		"e.id":                            {"e.id DESC", "e.id", true},
		"LOWER(m.username) ASC, m.id ASC": {"LOWER(m.username) DESC, m.id DESC", "LOWER(m.username), m.id", true},
		"a.sort ASC, a.published_at DESC NULLS LAST, a.id DESC": {"a.sort DESC, a.published_at ASC NULLS FIRST, a.id ASC", "a.sort, a.published_at, a.id", false},
		"COALESCE(x.done_at, x.created_at) DESC,x.id DESC":      {"COALESCE(x.done_at, x.created_at) ASC, x.id ASC", "COALESCE(x.done_at, x.created_at), x.id", true},
		"p.sort ASC, p.id DESC":                                 {"p.sort DESC, p.id ASC", "p.sort, p.id", false},
	}
	for order, want := range cases {
		terms, ok := parseOrder(order)
		if !ok {
			t.Fatalf("%q must be understood", order)
		}
		if terms.reversed().String() != want.reversed || terms.columns() != want.columns || terms.comparable() != want.comparable {
			t.Errorf("%q: reversed=%q columns=%q comparable=%t", order, terms.reversed().String(), terms.columns(), terms.comparable())
		}
	}
	for _, order := range []string{"", "a DESC,", "f(a DESC"} {
		if _, ok := parseOrder(order); ok {
			t.Errorf("%q must not be guessed at", order)
		}
	}
}
