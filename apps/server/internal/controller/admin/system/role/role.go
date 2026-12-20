package role

import (
	"github.com/gogf/gf/v2/util/gconv"

	systemapi "vogo/api/admin/system"
	rolev1 "vogo/api/admin/system/role/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func mapRoleListInput(req *rolev1.GetListReq) *model.RoleListInput {
	return &model.RoleListInput{Filters: req.Filters, Code: req.Code, DataScope: req.DataScope, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Name: req.Name, Status: req.Status}
}

func MapRoleListOutput(output *model.RoleListOutput) *rolev1.GetListRes {
	items := make([]rolev1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, mapRoleItem(item))
	}
	return &rolev1.GetListRes{Items: items, Total: output.Total}
}

func mapRoleItem(item model.RoleItem) rolev1.Item {
	return rolev1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Code: item.Code, IsBuiltin: item.IsBuiltin, DataScope: item.DataScope, DeptIds: item.DeptIds, FieldPermissions: item.FieldPermissions, APIPermissions: item.APIPermissions, ValidFrom: viewtime.Format(item.ValidFrom), ValidUntil: viewtime.Format(item.ValidUntil), Status: item.Status, Sort: item.Sort, Remark: item.Remark}
}

func mapRoleCreateInput(req *rolev1.CreateReq) *model.RoleCreateInput {
	return &model.RoleCreateInput{Name: req.Name, Code: req.Code, DataScope: req.DataScope, DeptIds: req.DeptIds, FieldPermissions: req.FieldPermissions, APIPermissions: req.APIPermissions, Version: req.Version, CatalogVersion: req.CatalogVersion, ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil, Status: req.Status, Sort: req.Sort, Remark: req.Remark, MenuIds: req.MenuIds}
}

func mapRoleUpdateInput(req *rolev1.UpdateReq) *model.RoleUpdateInput {
	return &model.RoleUpdateInput{Id: req.Id, RoleCreateInput: model.RoleCreateInput{Name: req.Name, Code: req.Code, DataScope: req.DataScope, DeptIds: req.DeptIds, FieldPermissions: req.FieldPermissions, APIPermissions: req.APIPermissions, Version: req.Version, CatalogVersion: req.CatalogVersion, ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil, Status: req.Status, Sort: req.Sort, Remark: req.Remark, MenuIds: req.MenuIds}}
}

func RoleWorkspaceResponse(output *model.RolePermissionWorkspace) (*rolev1.WorkspaceRes, error) {
	// gconv.Scan leaves empty source slices untouched. Initialize every workspace
	// list so an empty catalog remains a JSON array for permission editors.
	res := &rolev1.WorkspaceRes{
		CanGrantAllData: output.CanGrantAllData,
		MenuIds:         append([]string{}, output.Snapshot.MenuIds...),
		Version:         output.Snapshot.Version, CatalogVersion: output.CatalogVersion,
		// 与列表同一个转换：时间转成 UTC 的 RFC 3339（gconv 会转成不带时区的文字）。
		Role:  mapRoleItem(output.Snapshot.Role),
		Menus: []rolev1.PermissionMenu{}, Fields: []rolev1.FieldPermissionResource{},
		APIs: []systemapi.OpenAPIPermission{}, Departments: []rolev1.PermissionDept{},
	}
	if err := gconv.Scan(output.Menus, &res.Menus); err != nil {
		return nil, err
	}
	if err := gconv.Scan(output.Fields, &res.Fields); err != nil {
		return nil, err
	}
	if err := gconv.Scan(output.APIs, &res.APIs); err != nil {
		return nil, err
	}
	if err := gconv.Scan(output.Departments, &res.Departments); err != nil {
		return nil, err
	}
	return res, nil
}
