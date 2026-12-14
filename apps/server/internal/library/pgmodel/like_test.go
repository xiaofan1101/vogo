package pgmodel

import "testing"

// 关键字里的 %、_、\ 按普通字符搜：搜 user_1 不会把 userX1 也搜出来。
func TestLikeContainsEscapesWildcards(t *testing.T) {
	for keyword, want := range map[string]string{
		"user_1": `%user\_1%`,
		"50%":    `%50\%%`,
		`a\b`:    `%a\\b%`,
		"张三":     "%张三%",
	} {
		if got := LikeContains(keyword); got != want {
			t.Errorf("LikeContains(%q) = %q, want %q", keyword, got, want)
		}
	}
}
