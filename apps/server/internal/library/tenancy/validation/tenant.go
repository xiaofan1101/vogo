package validation

import (
	"regexp"

	"vogo/internal/library/inputerror"
)

var tenantIdPattern = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

func ValidateTenantId(tenantId string) error {
	if !tenantIdPattern.MatchString(tenantId) {
		return inputerror.Invalid("tenancy.tenant_id_invalid")
	}
	return nil
}
