package system

import (
	"context"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/fieldpolicy"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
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
