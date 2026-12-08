package access

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

const (
	FieldPermissionHidden   = "hidden"
	FieldPermissionReadonly = "readonly"
	FieldPermissionEditable = "editable"
)

var FieldPermissionResources = func() []model.FieldPermissionResource {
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

func FieldPermissionCatalog() *model.FieldPermissionCatalogOutput {
	resources := make([]model.FieldPermissionResource, len(FieldPermissionResources))
	for index, resource := range FieldPermissionResources {
		resources[index] = resource
		resources[index].Fields = append([]model.FieldPermissionField(nil), resource.Fields...)
	}
	return &model.FieldPermissionCatalogOutput{Resources: resources}
}

func DefaultFieldPermissionMode(resource, field string) string {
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

func MergeFieldPermissionSets(roleValues [][]string) FieldPermissionSet {
	if len(roleValues) == 0 {
		return FieldPermissionSet{}
	}

	merged := make(FieldPermissionSet)
	sets := make([]FieldPermissionSet, len(roleValues))
	for i, values := range roleValues {
		sets[i] = NewFieldPermissionSet(values)
	}
	for _, resource := range FieldPermissionResources {
		for _, field := range resource.Fields {
			mode := FieldPermissionEditable
			for _, values := range sets {
				candidate := values.Mode(resource.Code, field.Code)
				if candidate == FieldPermissionHidden {
					mode = FieldPermissionHidden
					break
				}
				if candidate == FieldPermissionReadonly {
					mode = FieldPermissionReadonly
				}
			}
			merged[resource.Code+"."+field.Code+":"+mode] = struct{}{}
		}
	}
	return merged
}

func EnsureFieldWritable(permissions FieldPermissionSet, resource, field string, changed bool) error {
	if !changed || permissions.CanEdit(resource, field) {
		return nil
	}
	return FieldPermissionInputError("field_permission.field_not_writable", i18n.Params{"field": resource + "." + field})
}

// FieldPermissionInputError 创建权限、字段授权类的报错（CodeNoPermission）；key 是翻译表里的编码。
func FieldPermissionInputError(key string, params ...i18n.Params) error {
	return inputerror.New(consts.CodeNoPermission, key, params...)
}

// CurrentFieldPolicy resolves effective roles again for every request/background
// export. It never trusts client supplied field modes or stale frontend state.
func CurrentFieldPolicy(ctx context.Context) (fieldpolicy.Policy, error) {
	return currentFieldPolicyInTenant(ctx)
}

// LocalizeFieldResources 按请求语言选字段权限目录里资源和字段的名称（目录里存了中英文两份），返回新的列表。
func LocalizeFieldResources(ctx context.Context, resources []model.FieldPermissionResource) []model.FieldPermissionResource {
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

// CurrentFieldPermissions merges the current operator's effective role field rules.
// CurrentFieldPermissions 读取操作人的字段权限。自己开事务的接口会在进入事务前调用，
// 这里加入调用方的租户事务，没有时开启一个，保证读到当前租户的角色。
func CurrentFieldPermissions(ctx context.Context) (FieldPermissionSet, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var result FieldPermissionSet
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		result, err = CurrentFieldPermissionsTx(ctx, tx, tenantId, bizctx.UserID(ctx))
		return err
	})
	return result, err
}

func CurrentFieldPermissionsTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) (FieldPermissionSet, error) {
	roleIds, err := RoleIdsForUserTx(ctx, tx, tenantId, userId)
	if err != nil || len(roleIds) == 0 {
		return FieldPermissionSet{}, err
	}
	roleCodes, err := RoleCodesForIdsTx(ctx, tx, tenantId, roleIds)
	if err != nil {
		return nil, err
	}
	if HasPlatformSuperRoleCode(tenantId, roleCodes) {
		return NewFieldPermissionSet([]string{"*"}), nil
	}

	var roles []entity.AdminRole
	err = dao.AdminRole.Ctx(ctx).TX(tx).
		Fields("field_permissions").
		Where(do.AdminRole{TenantId: tenantId, Status: 1}).
		WhereIn("id", roleIds).
		Scan(&roles)
	if err != nil {
		return nil, err
	}
	rolePermissions := make([][]string, 0, len(roles))
	for _, role := range roles {
		permissions := make([]string, 0)
		if role.FieldPermissions != nil {
			for _, item := range role.FieldPermissions.Array() {
				if permission := strings.TrimSpace(gconv.String(item)); permission != "" {
					permissions = append(permissions, permission)
				}
			}
		}
		rolePermissions = append(rolePermissions, permissions)
	}
	return MergeFieldPermissionSets(rolePermissions), nil
}
