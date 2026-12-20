package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/internal/library/inputerror"
)

func (c *ControllerV1) QRApprove(ctx context.Context, req *v1.QRApproveReq) (*v1.QRApproveRes, error) {
	if _, _, err := c.memberBoundary(ctx, true, true, false); err != nil {
		return nil, err
	}
	if !req.Confirm {
		return nil, inputerror.Invalid("member_auth.qr_confirmation_required")
	}
	return mapQR(c.memberAuthSvc.QRConfirmation(ctx, req.Ticket, memberBrowser(ctx), req.Verifier, true))
}
