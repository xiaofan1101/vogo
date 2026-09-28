package system

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/model"
)

func validateUserSearchFields(permissions fieldPermissionSet, input *model.UserListInput) error {
	if input.LockedState != "" && input.LockedState != "locked" && input.LockedState != "unlocked" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "账号锁定筛选值无效")
	}
	for _, field := range []struct{ name, value string }{{"phone", input.Phone}, {"email", input.Email}, {"realName", input.RealName}} {
		if strings.TrimSpace(field.value) != "" && !permissions.CanView("system:user", field.name) {
			return fieldPermissionInputError("当前角色无权按此字段筛选：system:user." + field.name)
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
