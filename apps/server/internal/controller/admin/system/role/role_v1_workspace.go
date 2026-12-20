package role

import (
	"context"

	"vogo/api/admin/system/role/v1"
)

func (c *ControllerV1) Workspace(ctx context.Context, req *v1.WorkspaceReq) (*v1.WorkspaceRes, error) {
	output, err := c.roleSvc.PermissionWorkspace(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return RoleWorkspaceResponse(output)
}
