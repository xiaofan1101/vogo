package channels

import (
	"context"

	"vogo/api/admin/system/channels/v1"
)

func (c *ControllerV1) Simulate(ctx context.Context, req *v1.SimulateReq) (*v1.SimulateRes, error) {
	status, request, err := c.notificationCenterSvc.Simulate(ctx, req.Channel, req.Title, req.Content, req.Outcome)
	return &v1.SimulateRes{Mode: "simulation", Status: status, Request: request}, err
}
