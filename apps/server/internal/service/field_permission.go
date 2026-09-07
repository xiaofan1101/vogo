package service

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"context"
	"vogo/internal/consts"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model"
)

const (
	fieldPermissionHidden   = "hidden"
	fieldPermissionReadonly = "readonly"
	fieldPermissionEditable = "editable"
)

var fieldPermissionCatalog = func() []model.FieldPermissionResource {
	result := []model.FieldPermissionResource{}
	for _, resource := range fieldpolicy.Catalog.Resources {
		item := model.FieldPermissionResource{Code: resource.Code, Name: resource.Name, NameEn: resource.NameEn, Module: resource.Module, Permissions: resource.Permissions, Fields: []model.FieldPermissionField{}}
		for _, field := range resource.Fields {
			item.Fields = append(item.Fields, model.FieldPermissionField{Code: field.Code, Name: field.Name, NameEn: field.NameEn, Group: field.Group, Sensitive: field.Sensitive, DefaultMode: field.DefaultMode, AllowedModes: field.AllowedModes, Sources: field.Sources, FixedReason: field.FixedReason})
		}
		result = append(result, item)
	}
	return result
}()

func (s *sRole) FieldPermissionCatalog() *model.FieldPermissionCatalogOutput {
	resources := make([]model.FieldPermissionResource, len(fieldPermissionCatalog))
	for index, resource := range fieldPermissionCatalog {
		resources[index] = resource
		resources[index].Fields = append([]model.FieldPermissionField(nil), resource.Fields...)
	}
	return &model.FieldPermissionCatalogOutput{Resources: resources}
}

func defaultFieldPermissionMode(resource, field string) string {
	return fieldpolicy.DefaultMode(resource, field)
}
func validateFieldPermissionCodes(values []string) error { return fieldpolicy.Validate(values) }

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
	sets := make([]fieldPermissionSet, len(roleValues))
	for i, values := range roleValues {
		sets[i] = newFieldPermissionSet(values)
	}
	for _, resource := range fieldPermissionCatalog {
		for _, field := range resource.Fields {
			mode := fieldPermissionEditable
			for _, values := range sets {
				candidate := values.Mode(resource.Code, field.Code)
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

// CurrentFieldPolicy resolves effective roles again for every request/background
// export. It never trusts client supplied field modes or stale frontend state.
func (s *sRole) CurrentFieldPolicy(ctx context.Context) (fieldpolicy.Policy, error) {
	return currentFieldPolicyInTenant(ctx)
}
