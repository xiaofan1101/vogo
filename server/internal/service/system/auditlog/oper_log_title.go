package auditlog

import (
	"context"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
)

// 操作日志标题存编码 operlog.title 和参数（模块、操作），读出时按查看人的语言显示成「模块 - 操作」。
// 模块是后台接口 /admin/ 后的第一段路由，操作是最后一段；有翻译（operlog.modules.<模块>、operlog.actions.<操作>）时
// 显示翻译，没有时显示路由原文。
const (
	operationLogTitleKey     = "operlog.title"
	operationLogModulePrefix = "operlog.modules."
	operationLogActionPrefix = "operlog.actions."
	operationLogTargetPrefix = "operlog.targets."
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

// OperationLogTitleParams 把标题参数转成写进 text_params 列的值。
func OperationLogTitleParams(params i18n.Params) *gjson.Json {
	return gjson.New(i18n.EncodeParams(params))
}

// localizeOperationLogItems 按查看人的语言渲染标题和操作对象类型；没有变更时变更前后返回空。
func localizeOperationLogItems(ctx context.Context, items []model.OperLogItem) {
	for index := range items {
		item := &items[index]
		item.Title = i18n.Stored(ctx, item.Title, item.TextParams)
		item.TextParams = ""
		item.TargetType = operationLogTargetLabel(ctx, item.TargetType)
		if item.ChangeDetail == "[]" {
			item.ChangeDetail = ""
		}
		if item.TargetIds == nil {
			item.TargetIds = []string{}
		}
	}
}

// operationLogTargetLabel 按查看人的语言返回操作对象类型的名称（operlog.targets.<类型>），没有翻译时返回类型编码。
func operationLogTargetLabel(ctx context.Context, targetType string) string {
	if targetType == "" || !i18n.Has(operationLogTargetPrefix+targetType) {
		return targetType
	}
	return i18n.T(ctx, operationLogTargetPrefix+targetType, nil)
}

// applyOperationLogTargetFilter 按操作对象编号精确筛选：变更涉及的任一对象编号相同即命中。
func applyOperationLogTargetFilter(query *gdb.Model, target string) *gdb.Model {
	if target == "" {
		return query
	}
	return query.Where("l.target_ids @> ?::jsonb", gjson.New([]string{target}).MustToJsonString())
}

// OperationLogReportedAction 返回标题里显示的动作：业务交来的动作有翻译时用它，否则用路由的最后一段。
func OperationLogReportedAction(routeAction, reported string) string {
	if reported != "" && i18n.Has(operationLogActionPrefix+reported) {
		return reported
	}
	return routeAction
}

// OperationLogModuleOptions 按查看人的语言列出操作日志的全部模块，供页面按模块筛选：
// 先列可配置的模块（与后台菜单顺序大致一致），再列始终记录的模块。
func OperationLogModuleOptions(ctx context.Context) []model.OperationLogModuleOption {
	modules := operationLogModules()
	options := make([]model.OperationLogModuleOption, 0, len(modules))
	for _, module := range modules {
		options = append(options, model.OperationLogModuleOption{Value: module, Label: i18n.T(ctx, operationLogModulePrefix+module, nil)})
	}
	return options
}

// IsOperationLogModule 判断 module 是否是操作日志的模块之一。
func IsOperationLogModule(module string) bool {
	return slices.Contains(operationLogModules(), module)
}

func operationLogModules() []string {
	return slices.Concat(systemconfig.OperationLogModules, systemconfig.AlwaysAuditedOperationLogModules)
}

// validateOperationLogModule 只接受模块列表里的模块；不选模块（空）表示不限。
func validateOperationLogModule(module string) error {
	if module != "" && !IsOperationLogModule(module) {
		return inputerror.Invalid("monitor.oper_module_invalid")
	}
	return nil
}

// applyOperationLogModuleFilter 按模块筛选：标题参数里的模块写的是模块名称的翻译编码，按编码精确匹配。
// 看不到标题列的人不能按模块筛选，否则能从筛选结果反推出隐藏的标题。
func applyOperationLogModuleFilter(ctx context.Context, query *gdb.Model, module string) *gdb.Model {
	if module == "" {
		return query
	}
	if !fieldpolicy.KeywordColumnVisible(ctx, "title") {
		return query.Where("1 = 0")
	}
	return query.Where("l.text_params->'module'->>'key' = ?", operationLogModulePrefix+module)
}
