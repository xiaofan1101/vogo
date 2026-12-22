package i18n

import (
	"context"
	"maps"
	"slices"
)

// CodeName 按查看人的语言显示代码的名称，names 是代码到名称编码的对照；没有名称的显示代码本身。
func CodeName(ctx context.Context, names map[string]string, code string) string {
	if key, ok := names[code]; ok {
		return T(ctx, key, nil)
	}
	return code
}

// CodeSearchCondition 生成按页面上看到的名称搜索代码列的条件：有名称的代码只按名称匹配，没有名称的按代码本身匹配。
func CodeSearchCondition(ctx context.Context, column string, names map[string]string, keyword string) (string, []any) {
	condition := "(" + column + " ILIKE ? AND " + column + " NOT IN (?))"
	args := []any{LikePattern(keyword), slices.Sorted(maps.Keys(names))}
	matchedKeys := MatchingKeys(FromContext(ctx), slices.Collect(maps.Values(names)), keyword)
	var matched []string
	for code, key := range names {
		if slices.Contains(matchedKeys, key) {
			matched = append(matched, code)
		}
	}
	if len(matched) == 0 {
		return condition, args
	}
	return "(" + condition + " OR " + column + " IN (?))", append(args, matched)
}
