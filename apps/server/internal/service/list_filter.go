package service

import (
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/model"
)

type listCreatedRange struct{ from, to *time.Time }

// Offset-bearing timestamps keep date filters independent of the server timezone.
// The upper bound is exclusive; the UI advances its inclusive end second by one second.
func parseListCreatedRange(from, to string) (listCreatedRange, error) {
	result := listCreatedRange{}
	for _, bound := range []struct {
		value  string
		target **time.Time
	}{{from, &result.from}, {to, &result.to}} {
		if strings.TrimSpace(bound.value) == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(bound.value))
		if err != nil {
			return result, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "筛选时间格式无效")
		}
		*bound.target = &parsed
	}
	if result.from != nil && result.to != nil && !result.to.After(*result.from) {
		return result, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "筛选结束时间必须晚于开始时间")
	}
	return result, nil
}

func (r listCreatedRange) apply(query *gdb.Model, column string) *gdb.Model {
	if r.from != nil {
		query = query.WhereGTE(column, *r.from)
	}
	if r.to != nil {
		query = query.WhereLT(column, *r.to)
	}
	return query
}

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
