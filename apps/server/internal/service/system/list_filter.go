package system

import (
	"strings"

	"vogo/internal/consts"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/model"
)

func validateUserSearchFields(permissions fieldPermissionSet, input *model.UserListInput) error {
	if input.LockedState != "" && input.LockedState != "locked" && input.LockedState != "unlocked" {
		return inputerror.New(consts.CodeParamInvalid, "user.locked_state_invalid")
	}
	for _, field := range []struct{ name, value string }{{"phone", input.Phone}, {"email", input.Email}, {"realName", input.RealName}} {
		if strings.TrimSpace(field.value) != "" && !permissions.CanView("system:user", field.name) {
			return fieldPermissionInputError("user.filter_field_forbidden", i18n.Params{"field": "system:user." + field.name})
		}
	}
	return nil
}

func userSearchableFields(permissions fieldPermissionSet) []string {
	result := []string{}
	for _, field := range []string{"realName", "phone", "email", "validFrom", "validUntil"} {
		if permissions.CanView("system:user", field) {
			result = append(result, field)
		}
	}
	return result
}
