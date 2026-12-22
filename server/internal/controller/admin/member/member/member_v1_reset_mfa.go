package member

import (
	"context"

	"vogo/api/admin/member/member/v1"
	"vogo/internal/service/accountsecurity"
)

func (c *ControllerV1) ResetMfa(ctx context.Context, req *v1.ResetMfaReq) (res *v1.ResetMfaRes, err error) {
	if err = c.memberSvc.ResetMfa(ctx, req.Id, req.OperatorCode); err != nil {
		return nil, err
	}
	accountsecurity.RecordCompleted(ctx, true, "reset-mfa", req.Id)
	return &v1.ResetMfaRes{}, nil
}
