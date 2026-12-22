package backup

import (
	"testing"

	"vogo/internal/library/fieldpolicy"
)

func TestBackupDoesNotBypassFieldPermissions(t *testing.T) {
	if validateBackupFieldAccess(fieldpolicy.New(nil), false) == nil {
		t.Fatal("default hidden fields leaked into full backup")
	}
	if err := validateBackupFieldAccess(fieldpolicy.New([]string{"*"}), true); err != nil {
		t.Fatal(err)
	}
	permissions := []string{}
	for _, resource := range fieldpolicy.Catalog.Resources {
		for _, field := range resource.Fields {
			if field.FixedReason != "" {
				continue
			}
			mode := "readonly"
			if field.Writable {
				mode = "editable"
			}
			permissions = append(permissions, resource.Code+"."+field.Code+":"+mode)
		}
	}
	permissions = append(permissions, "system:user.realName:readonly")
	p := fieldpolicy.New(permissions)
	if err := validateBackupFieldAccess(p, false); err != nil {
		t.Fatal(err)
	}
	if validateBackupFieldAccess(p, true) == nil {
		t.Fatal("readonly business values changed through restore")
	}
}
