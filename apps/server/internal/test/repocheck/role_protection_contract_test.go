package repocheck

import (
	"strings"
	"testing"
)

func TestBuiltInRoleProtectionIsAppliedAcrossManagementLifecycle(t *testing.T) {
	roleSource := readAccountValiditySource(t, "../../service/system/role/role.go")
	userSource := readAccountValiditySource(t, "../../service/system/user/user.go")

	for _, snippet := range []string{
		"ValidateRoleCreate(",
		"ValidateRoleUpdate(",
		"ValidateRoleDelete(",
		"IsBuiltin",
	} {
		if !strings.Contains(roleSource, snippet) {
			t.Fatalf("role lifecycle is missing %q", snippet)
		}
	}
	for _, snippet := range []string{
		"LockPlatformSuperAdminRole(",
		"ValidateLastPlatformSuperAdmin(",
	} {
		if !strings.Contains(userSource, snippet) {
			t.Fatalf("user lifecycle is missing %q", snippet)
		}
	}
}
