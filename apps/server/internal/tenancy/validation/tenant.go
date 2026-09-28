package validation

import (
	"regexp"

	"vogo/internal/inputerror"
)

var tenantIdPattern = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

func ValidateTenantId(tenantId string) error {
	if !tenantIdPattern.MatchString(tenantId) {
		return inputerror.Invalid("租户ID只能包含小写字母、数字和下划线，长度 1-32 位")
	}
	return nil
}
