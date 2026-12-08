package backup

import (
	"context"

	"vogo/internal/library/fieldpolicy"
	systemaccess "vogo/internal/service/system/access"
)

// A database backup is an indivisible administrative artifact. It cannot safely
// redact individual columns and still be restorable. Require complete field
// visibility on export/download, and edit authority before a manual restore.
func ensureBackupFieldAccess(ctx context.Context, restore bool) error {
	policy, err := systemaccess.CurrentFieldPolicy(ctx)
	if err != nil {
		return err
	}
	return validateBackupFieldAccess(policy, restore)
}

func validateBackupFieldAccess(policy fieldpolicy.Policy, restore bool) error {
	if policy.AnyHiddenData() {
		return fieldpolicy.Denied()
	}
	if restore {
		for _, resource := range fieldpolicy.Catalog.Resources {
			for _, field := range resource.Fields {
				if field.Writable && field.FixedReason == "" && !policy.CanEdit(resource.Code, field.Code) {
					return fieldpolicy.Denied()
				}
			}
		}
	}
	return nil
}
