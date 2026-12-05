package system

import (
	"context"
	"strings"

	"vogo/internal/consts"
	"vogo/internal/fieldpolicy"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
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
func ValidateFieldPermissionCodes(values []string) error { return fieldpolicy.Validate(values) }

func HasFieldPermissionWildcard(values []string) bool {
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

func EnsureFieldWritable(permissions fieldPermissionSet, resource, field string, changed bool) error {
	if !changed || permissions.CanEdit(resource, field) {
		return nil
	}
	return fieldPermissionInputError("field_permission.field_not_writable", i18n.Params{"field": resource + "." + field})
}

// fieldPermissionInputError 创建权限、字段授权类的报错（CodeNoPermission）；key 是翻译表里的编码。
func fieldPermissionInputError(key string, params ...i18n.Params) error {
	return inputerror.New(consts.CodeNoPermission, key, params...)
}

// CurrentFieldPolicy resolves effective roles again for every request/background
// export. It never trusts client supplied field modes or stale frontend state.
func (s *sRole) CurrentFieldPolicy(ctx context.Context) (fieldpolicy.Policy, error) {
	return currentFieldPolicyInTenant(ctx)
}

// localizeFieldResources 按请求语言选字段权限目录里资源和字段的名称（目录里存了中英文两份），返回新的列表。
func localizeFieldResources(ctx context.Context, resources []model.FieldPermissionResource) []model.FieldPermissionResource {
	localized := make([]model.FieldPermissionResource, 0, len(resources))
	for _, resource := range resources {
		fields := make([]model.FieldPermissionField, 0, len(resource.Fields))
		for _, field := range resource.Fields {
			field.Name = i18n.Pick(ctx, field.Name, field.NameEn)
			fields = append(fields, field)
		}
		resource.Name = i18n.Pick(ctx, resource.Name, resource.NameEn)
		resource.Fields = fields
		localized = append(localized, resource)
	}
	return localized
}
