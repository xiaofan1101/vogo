package system

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/fieldpolicy"
	"vogo/internal/i18n"
	"vogo/internal/model"
)

// 操作日志标题存编码 operlog.title 和参数（模块、操作），读出时按查看人的语言显示成「模块 - 操作」。
// 模块是后台接口 /admin/ 后的第一段路由，操作是最后一段；有翻译（operlog.modules.<模块>、operlog.actions.<操作>）时
// 显示翻译，没有时显示路由原文。
const (
	operationLogTitleKey     = "operlog.title"
	operationLogModulePrefix = "operlog.modules."
	operationLogActionPrefix = "operlog.actions."
)

// OperationLogTitle 返回操作日志标题的编码和参数。
func OperationLogTitle(module, action string) (string, i18n.Params) {
	return operationLogTitleKey, i18n.Params{
		"module": operationLogLabel(operationLogModulePrefix, module),
		"action": operationLogLabel(operationLogActionPrefix, action),
	}
}

func operationLogLabel(prefix, code string) any {
	if i18n.Has(prefix + code) {
		return i18n.M(prefix + code)
	}
	return code
}

// operationLogTitleParams 把标题参数转成写进 text_params 列的值。
func operationLogTitleParams(params i18n.Params) *gjson.Json {
	return gjson.New(i18n.EncodeParams(params))
}

// localizeOperationLogItems 按查看人的语言渲染标题。
func localizeOperationLogItems(ctx context.Context, items []model.OperLogItem) {
	for index := range items {
		items[index].Title = i18n.Stored(ctx, items[index].Title, items[index].TextParams)
		items[index].TextParams = ""
	}
}

// applyOperationLogTitleFilter 按页面上看到的标题文字搜索：找出文字包含关键字的模块和操作编码，再按参数列查；
// 没有翻译、按路由原文显示的模块和操作按原文匹配。
func applyOperationLogTitleFilter(ctx context.Context, query *gdb.Model, keyword string) *gdb.Model {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return query
	}
	if !fieldpolicy.KeywordColumnVisible(ctx, "title") {
		return query.Where("1 = 0")
	}
	lang := i18n.FromContext(ctx)
	modules := i18n.MatchingKeys(lang, i18n.KeysWithPrefix(operationLogModulePrefix), keyword)
	actions := i18n.MatchingKeys(lang, i18n.KeysWithPrefix(operationLogActionPrefix), keyword)
	pattern := "%" + keyword + "%"
	condition := []string{
		"(jsonb_typeof(l.text_params->'module') = 'string' AND l.text_params->>'module' ILIKE ?)",
		"(jsonb_typeof(l.text_params->'action') = 'string' AND l.text_params->>'action' ILIKE ?)",
	}
	args := []any{pattern, pattern}
	if len(modules) > 0 {
		condition = append(condition, "l.text_params->'module'->>'key' IN (?)")
		args = append(args, modules)
	}
	if len(actions) > 0 {
		condition = append(condition, "l.text_params->'action'->>'key' IN (?)")
		args = append(args, actions)
	}
	return query.Where("("+strings.Join(condition, " OR ")+")", args...)
}
