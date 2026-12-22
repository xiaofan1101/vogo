package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) QRScan(ctx context.Context, req *v1.QRScanReq) (*v1.QRScanRes, error) {
	if _, _, err := c.memberBoundary(ctx, true, false, false); memberPageError(ctx, err) {
		return nil, nil
	}
	qr, err := c.memberAuthSvc.QRScan(ctx, req.Ticket)
	if !memberPageError(ctx, err) {
		memberRender(ctx, memberPageData{Mode: "scan", Ticket: req.Ticket, Origin: qr.Origin, Device: qr.DeviceHint, DisplayCode: qr.DisplayCode})
	}
	return nil, nil
}
