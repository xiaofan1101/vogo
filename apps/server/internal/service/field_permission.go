package service

import (
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/model"
)

const (
	fieldPermissionHidden   = "hidden"
	fieldPermissionReadonly = "readonly"
	fieldPermissionEditable = "editable"
)

var fieldPermissionCatalog = []model.FieldPermissionResource{
	{Code: "system:user", Name: "后台用户", Fields: []model.FieldPermissionField{
		{Code: "email", Name: "邮箱", Sensitive: true, DefaultMode: fieldPermissionHidden},
		{Code: "phone", Name: "手机号", Sensitive: true, DefaultMode: fieldPermissionHidden},
		{Code: "realName", Name: "真实姓名", DefaultMode: fieldPermissionEditable},
		{Code: "validFrom", Name: "生效时间", DefaultMode: fieldPermissionEditable},
		{Code: "validUntil", Name: "失效时间", DefaultMode: fieldPermissionEditable},
	}},
	{Code: "member:tenant-member", Name: "会员", Fields: []model.FieldPermissionField{
		{Code: "phone", Name: "手机号", Sensitive: true, DefaultMode: fieldPermissionEditable},
		{Code: "email", Name: "邮箱", Sensitive: true, DefaultMode: fieldPermissionEditable},
		{Code: "realName", Name: "真实姓名", DefaultMode: fieldPermissionEditable},
		{Code: "birthday", Name: "出生日期", Sensitive: true, DefaultMode: fieldPermissionEditable},
		{Code: "balance", Name: "资金余额", Sensitive: true, DefaultMode: fieldPermissionEditable},
		{Code: "points", Name: "积分", DefaultMode: fieldPermissionEditable},
		{Code: "remark", Name: "备注", DefaultMode: fieldPermissionEditable},
	}},
}

func (s *sRole) FieldPermissionCatalog() *model.FieldPermissionCatalogOutput {
	resources := make([]model.FieldPermissionResource, len(fieldPermissionCatalog))
	for index, resource := range fieldPermissionCatalog {
		resources[index] = resource
		resources[index].Fields = append([]model.FieldPermissionField(nil), resource.Fields...)
	}
	return &model.FieldPermissionCatalogOutput{Resources: resources}
}

func defaultFieldPermissionMode(resource, field string) string {
	for _, item := range fieldPermissionCatalog {
		if item.Code != resource {
			continue
		}
		for _, candidate := range item.Fields {
			if candidate.Code == field {
				return candidate.DefaultMode
			}
		}
	}
	return fieldPermissionEditable
}

func validateFieldPermissionCodes(values []string) error {
	allowed := map[string]struct{}{"*": {}}
	for _, resource := range fieldPermissionCatalog {
		for _, field := range resource.Fields {
			allowed[resource.Code+":"+field.Code] = struct{}{}
			for _, mode := range []string{fieldPermissionHidden, fieldPermissionReadonly, fieldPermissionEditable} {
				allowed[resource.Code+"."+field.Code+":"+mode] = struct{}{}
			}
		}
	}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if _, ok := allowed[value]; !ok {
			return fieldPermissionInputError(fmt.Sprintf("字段权限码 %s 无效", value))
		}
	}
	return nil
}

func hasFieldPermissionWildcard(values []string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "*" {
			return true
		}
	}
	return false
}

func mergeFieldPermissionSets(roleValues [][]string) fieldPermissionSet {
	if len(roleValues) == 0 {
		return fieldPermissionSet{}
	}

	merged := make(fieldPermissionSet)
	for _, resource := range fieldPermissionCatalog {
		for _, field := range resource.Fields {
			mode := fieldPermissionEditable
			for _, values := range roleValues {
				candidate := newFieldPermissionSet(values).Mode(resource.Code, field.Code)
				if candidate == fieldPermissionHidden {
					mode = fieldPermissionHidden
					break
				}
				if candidate == fieldPermissionReadonly {
					mode = fieldPermissionReadonly
				}
			}
			merged[resource.Code+"."+field.Code+":"+mode] = struct{}{}
		}
	}
	return merged
}

func ensureFieldWritable(permissions fieldPermissionSet, resource, field string, changed bool) error {
	if !changed || permissions.CanEdit(resource, field) {
		return nil
	}
	return fieldPermissionInputError("当前角色无权修改字段：" + resource + "." + field)
}

func fieldPermissionInputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), message)
}
