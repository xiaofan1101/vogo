package configcenter

import (
	"context"

	"vogo/internal/fieldpolicy"
	systemservice "vogo/internal/service/system"
)

func configFieldContext(ctx context.Context) (context.Context, error) {
	policy, err := systemservice.Role().CurrentFieldPolicy(ctx)
	if err != nil {
		return ctx, err
	}
	return fieldpolicy.With(ctx, policy, "config-center:item"), nil
}

// Import and cross-environment synchronization use full item records. Check the
// actual changed values before encryption or writes, in their owning transaction.
func validateConfigItemFieldChange(ctx context.Context, next, previous configCenterSyncItem) error {
	policy, _, ok := fieldpolicy.Current(ctx)
	if !ok {
		return fieldpolicy.Denied()
	}
	for field, pair := range map[string][2]any{
		"key": {next.Key, previous.Key}, "value": {next.Value, previous.Value},
		"valueType": {next.ValueType, previous.ValueType}, "isSecret": {next.IsSecret, previous.IsSecret},
		"status": {next.Status, previous.Status}, "sort": {next.Sort, previous.Sort}, "remark": {next.Remark, previous.Remark},
	} {
		if err := fieldpolicy.ValidateChanged(policy, "config-center:item."+field, pair[0], pair[1]); err != nil {
			return err
		}
	}
	return nil
}
