package memberrestore

import (
	"context"

	"vogo/api/admin/tenant/memberrestore/v1"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (res *v1.GetOneRes, err error) {
	output, err := c.tenantBackupSvc.MemberRestoreDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	skips := make([]v1.Skip, len(output.Skips))
	for i, skip := range output.Skips {
		skips[i] = v1.Skip{MemberId: skip.MemberId, Column: skip.Column, Reason: skip.Reason}
	}
	return &v1.GetOneRes{Item: tenantMemberRestoreItem(output.TenantMemberRestoreItem), MemberIds: output.MemberIds, Skips: skips}, nil
}
