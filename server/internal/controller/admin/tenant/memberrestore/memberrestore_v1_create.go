package memberrestore

import (
	"context"

	"vogo/api/admin/tenant/memberrestore/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	output, err := c.tenantBackupSvc.CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{
		BackupId: req.BackupId, Scope: req.Scope, MemberIds: req.MemberIds,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: output.Id}, nil
}
