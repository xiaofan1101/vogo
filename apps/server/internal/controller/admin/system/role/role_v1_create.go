package role

import (
	"context"

	"vogo/api/admin/system/role/v1"
	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/service/system/protection"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	if req.MenuIds == nil || req.DeptIds == nil || req.FieldPermissions == nil || req.APIPermissions == nil {
		return nil, inputerror.New(consts.CodeParamMissing, "validation.role_permissions_incomplete")
	}
	if req.CatalogVersion == "" {
		return nil, inputerror.New(consts.CodeParamMissing, "validation.role_versions_required")
	}
	if err := c.roleSvc.Create(ctx, mapRoleCreateInput(req)); err != nil {
		return nil, err
	}
	return &v1.CreateRes{}, nil
}
