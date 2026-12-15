package user

import (
	"strings"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
)

func validateUserSearchFields(permissions systemaccess.FieldPermissionSet, input *model.UserListInput) error {
	if input.LockedState != "" && input.LockedState != "locked" && input.LockedState != "unlocked" {
		return inputerror.New(consts.CodeParamInvalid, "user.locked_state_invalid")
	}
	for _, field := range []struct{ name, value string }{{"phone", input.Phone}, {"email", input.Email}, {"realName", input.RealName}} {
		if strings.TrimSpace(field.value) != "" && !permissions.CanView("system:user", field.name) {
			return systemaccess.FieldPermissionInputError("user.filter_field_forbidden", i18n.Params{"field": "system:user." + field.name})
		}
	}
	return nil
}

func userSearchableFields(permissions systemaccess.FieldPermissionSet) []string {
	result := []string{}
	for _, field := range []string{"realName", "phone", "email", "validFrom", "validUntil", "restoreRenamedFrom"} {
		if permissions.CanView("system:user", field) {
			result = append(result, field)
		}
	}
	return result
}
