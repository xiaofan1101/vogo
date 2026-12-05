package i18n

import (
	"context"
	"strings"
)

var likeEscaper = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)

// LikePattern 把关键字转成 ILIKE 的「包含」匹配串，转义其中的 %、_ 和反斜杠。
func LikePattern(keyword string) string {
	return "%" + likeEscaper.Replace(keyword) + "%"
}

// SearchCondition 生成按页面上看到的文字搜索「存编码的列」的条件：
//   - 列里的原文（用户填写的内容、第三方返回的原文）按 ILIKE 匹配；
//   - 登记过的编码按查看人语言下的文案匹配，只在 candidates 里找（这一列可能存的编码）；
//   - paramsColumn 非空时，参数列也参与匹配，规则见 ParamsSearchCondition。
//
// 返回带括号的 SQL 和对应的参数；关键字为空时返回空串，调用方不加条件。
func SearchCondition(ctx context.Context, column, paramsColumn string, candidates []string, keyword string) (string, []any) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return "", nil
	}
	pattern := LikePattern(keyword)
	conditions := []string{column + " ILIKE ?"}
	args := []any{pattern}
	if keys := MatchingKeys(FromContext(ctx), candidates, keyword); len(keys) > 0 {
		conditions = append(conditions, column+" IN (?)")
		args = append(args, keys)
	}
	if paramsColumn != "" {
		condition, paramsArgs := ParamsSearchCondition(ctx, paramsColumn, keyword)
		conditions = append(conditions, condition)
		args = append(args, paramsArgs...)
	}
	return "(" + strings.Join(conditions, " OR ") + ")", args
}

// ParamsSearchCondition 生成参数列（jsonb）的匹配条件：任一层的文字和数字取值（如文件名、租户名、告警指标）包含关键字，
// 或嵌套的编码（如「新设备」「已通过」这类作为参数的文字）在查看人语言下的文案包含关键字。关键字为空时返回空串。
func ParamsSearchCondition(ctx context.Context, paramsColumn, keyword string) (string, []any) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return "", nil
	}
	conditions := []string{"(jsonb_typeof(v) IN ('string','number') AND v #>> '{}' ILIKE ?)"}
	args := []any{LikePattern(keyword)}
	if keys := MatchingKeys(FromContext(ctx), Keys(nil), keyword); len(keys) > 0 {
		conditions = append(conditions, "(jsonb_typeof(v) = 'object' AND v->>'key' IN (?))")
		args = append(args, keys)
	}
	return "EXISTS (SELECT 1 FROM jsonb_path_query(" + paramsColumn + ", 'strict $.**') v WHERE " + strings.Join(conditions, " OR ") + ")", args
}
