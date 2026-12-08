package configcenter

import (
	"context"
	"slices"

	"vogo/internal/library/fieldpolicy"
	systemaccess "vogo/internal/service/system/access"
)

// configItemImportFields 是导入写入的配置项字段：导入把状态设为启用，不改排序。
var configItemImportFields = []string{"key", "value", "valueType", "isSecret", "status", "remark"}

// configItemSyncFields 是跨环境同步写入的配置项字段：同步复制源配置项的全部业务字段。
var configItemSyncFields = append(slices.Clone(configItemImportFields), "sort")

func configFieldContext(ctx context.Context) (context.Context, error) {
	policy, err := systemaccess.CurrentFieldPolicy(ctx)
	if err != nil {
		return ctx, err
	}
	return fieldpolicy.With(ctx, policy, "config-center:item"), nil
}

// ensureConfigItemFieldsVisible 在读取任何配置项之前拒绝写入隐藏字段的导入或同步：隐藏的字段无论值是否与原值相同
// 都不能写，否则“相同才放行”会让操作人逐个试出隐藏的配置值。
func ensureConfigItemFieldsVisible(ctx context.Context, fields []string) error {
	for _, field := range fields {
		if !fieldpolicy.CanView(ctx, "config-center:item", field) {
			return fieldpolicy.Denied()
		}
	}
	return nil
}

// Import and cross-environment synchronization use full item records. Check the
// fields the operation writes before encryption or writes, in their owning
// transaction: hidden fields are always denied and read-only ones must keep the
// stored value (see fieldpolicy.ValidateChanged).
func validateConfigItemFieldChange(ctx context.Context, fields []string, next, previous configCenterSyncItem) error {
	policy, _, ok := fieldpolicy.Current(ctx)
	if !ok {
		return fieldpolicy.Denied()
	}
	values := map[string][2]any{
		"key": {next.Key, previous.Key}, "value": {next.Value, previous.Value},
		"valueType": {next.ValueType, previous.ValueType}, "isSecret": {next.IsSecret, previous.IsSecret},
		"status": {next.Status, previous.Status}, "sort": {next.Sort, previous.Sort}, "remark": {next.Remark, previous.Remark},
	}
	for _, field := range fields {
		pair, known := values[field]
		if !known {
			return fieldpolicy.Denied()
		}
		if err := fieldpolicy.ValidateChanged(policy, "config-center:item."+field, pair[0], pair[1]); err != nil {
			return err
		}
	}
	return nil
}
