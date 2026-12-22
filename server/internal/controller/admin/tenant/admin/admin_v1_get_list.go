package admin

import (
	"context"

	"vogo/api/admin/tenant/admin/v1"
)

// GetList 列出可重置密码的租户管理员。
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	output, err := c.tenantSvc.AdminCandidates(ctx, req.TenantId)
	if err != nil {
		return nil, err
	}
	res = &v1.GetListRes{Items: make([]v1.Item, 0, len(output.Items)), FallbackAll: output.FallbackAll}
	for _, item := range output.Items {
		res.Items = append(res.Items, v1.Item{UserId: item.UserID, Username: item.Username, RealName: item.RealName,
			Status: item.Status, IsTenantAdmin: item.IsTenantAdmin})
	}
	return res, nil
}
