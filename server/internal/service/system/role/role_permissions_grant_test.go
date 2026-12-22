package role

import (
	"testing"

	"vogo/internal/model"
)

// 角色上已有、但操作人看不到的字段规则由更大权限的管理员配置，修改角色其他内容时原样保留，不能整单被拒。
func TestWorkspaceGrantsKeepExistingFieldRulesOutsideTheCatalog(t *testing.T) {
	catalog := &model.RolePermissionWorkspace{}
	before := &model.RolePermissionSnapshot{Role: model.RoleItem{FieldPermissions: []string{"member:tenant-member.phone:hidden"}}}

	kept := &model.RoleCreateInput{FieldPermissions: []string{"member:tenant-member.phone:hidden"}}
	if err := validateWorkspaceGrants(catalog, before, kept); err != nil {
		t.Fatalf("existing field rules must be kept, got %v", err)
	}
	added := &model.RoleCreateInput{FieldPermissions: []string{"member:tenant-member.phone:hidden", "member:tenant-member.email:hidden"}}
	if err := validateWorkspaceGrants(catalog, before, added); err == nil {
		t.Fatal("a new field rule outside the catalog must still be rejected")
	}
}
