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
	pattern := LikePattern(keyword)
	conditions := []string{"(jsonb_typeof(v) IN ('string','number') AND v #>> '{}' ILIKE ?)"}
	args := []any{pattern}
	// 空对象没有可搜索的值。普通关键字还可先用 jsonb 文本的 trigram 索引缩小范围，
	// 再逐值复核，避免把参数名当成命中。翻译文案和 JSON 会转义的字符不一定原样存储。
	prefilter := paramsColumn + " <> '{}'::jsonb"
	if keys := MatchingKeys(FromContext(ctx), Keys(nil), keyword); len(keys) > 0 {
		conditions = append(conditions, "(jsonb_typeof(v) = 'object' AND v->>'key' IN (?))")
		args = append(args, keys)
	} else if !strings.ContainsFunc(keyword, func(r rune) bool { return r < ' ' || r == '"' || r == '\\' }) {
		prefilter = paramsColumn + "::text ILIKE ?"
		args = append(args, pattern)
	}
	// 保留相同的递归取值范围。参数树通常很小，直接用 jsonb_path_query 时 PostgreSQL
	// 每行按 1000 个节点估算，常见词的分页会为这段过滤耗费大量时间做 JIT 编译。
	values := "jsonb_array_elements(jsonb_path_query_array(" + paramsColumn + ", 'strict $.**'))"
	return "(" + prefilter + " AND EXISTS (SELECT 1 FROM " + values + " v WHERE " + strings.Join(conditions, " OR ") + "))", args
}
