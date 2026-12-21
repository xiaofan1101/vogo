package role

import (
	"encoding/json"
	"testing"

	"vogo/internal/model"
)

func TestRoleWorkspaceEmptyCatalogsSerializeAsArrays(t *testing.T) {
	for _, output := range []*model.RolePermissionWorkspace{
		{},
		{Menus: []model.RolePermissionMenu{}, Fields: []model.FieldPermissionResource{}, Departments: []model.RolePermissionDept{}},
	} {
		res, err := RoleWorkspaceResponse(output)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		var document map[string]json.RawMessage
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"menuIds", "menus", "fields", "departments"} {
			if string(document[key]) != "[]" {
				t.Errorf("empty workspace %s must be [], got %s", key, document[key])
			}
		}
	}
}

func TestRoleWorkspaceResponsePreservesGrantsAndVersion(t *testing.T) {
	output := &model.RolePermissionWorkspace{
		CanGrantAllData: true, CatalogVersion: "catalog-v1",
		Snapshot: model.RolePermissionSnapshot{
			Role:    model.RoleItem{Id: 9007199254740999, Code: "operator", FieldPermissions: []string{"system:user.phone:read"}},
			MenuIds: []string{"9007199254740998"}, Version: "role-v1",
		},
	}
	res, err := RoleWorkspaceResponse(output)
	if err != nil {
		t.Fatal(err)
	}
	if res.Role.Id != output.Snapshot.Role.Id || res.Version != "role-v1" || res.CatalogVersion != "catalog-v1" || !res.CanGrantAllData ||
		len(res.MenuIds) != 1 || res.MenuIds[0] != output.Snapshot.MenuIds[0] ||
		len(res.Role.FieldPermissions) != 1 || res.Role.FieldPermissions[0] != "system:user.phone:read" {
		t.Fatalf("workspace conversion changed role grants or version: %+v", res)
	}
}
