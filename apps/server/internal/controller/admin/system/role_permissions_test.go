package system

import (
	"encoding/json"
	"testing"

	"vogo/internal/model"
)

func TestRoleWorkspaceEmptyCatalogsSerializeAsArrays(t *testing.T) {
	for _, output := range []*model.RolePermissionWorkspace{
		{},
		{Menus: []model.RolePermissionMenu{}, Fields: []model.FieldPermissionResource{}, APIs: []model.OpenAPIPermission{}, Departments: []model.RolePermissionDept{}},
	} {
		res, err := roleWorkspaceResponse(output)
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
		for _, key := range []string{"menuIds", "menus", "fields", "apis", "departments"} {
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
			Role:    model.RoleItem{Id: 9007199254740999, Code: "operator", APIPermissions: []string{"config:read"}},
			MenuIds: []string{"9007199254740998"}, Version: "role-v1",
		},
		APIs: []model.OpenAPIPermission{{Code: "config:read", ServiceName: "配置服务", Enabled: false}},
	}
	res, err := roleWorkspaceResponse(output)
	if err != nil {
		t.Fatal(err)
	}
	if res.Role.Id != output.Snapshot.Role.Id || res.Version != "role-v1" || res.CatalogVersion != "catalog-v1" || !res.CanGrantAllData ||
		len(res.MenuIds) != 1 || res.MenuIds[0] != output.Snapshot.MenuIds[0] ||
		len(res.Role.APIPermissions) != 1 || res.Role.APIPermissions[0] != "config:read" ||
		len(res.APIs) != 1 || res.APIs[0].Enabled || res.APIs[0].ServiceName != "配置服务" {
		t.Fatalf("workspace conversion changed role grants, API status or version: %+v", res)
	}
}
