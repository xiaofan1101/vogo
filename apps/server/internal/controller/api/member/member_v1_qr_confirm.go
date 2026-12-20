package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) QRConfirm(ctx context.Context, req *v1.QRConfirmReq) (*v1.QRConfirmRes, error) {
	if _, _, err := c.memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	qr, err := c.memberAuthSvc.QRConfirmation(ctx, req.Ticket, memberBrowser(ctx), "", false)
	if !memberPageError(ctx, err) {
		memberRender(ctx, memberPageData{Mode: "confirm", Ticket: req.Ticket, Origin: qr.Origin, Device: qr.DeviceHint, DisplayCode: qr.DisplayCode})
	}
	return nil, nil
}
