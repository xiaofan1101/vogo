package alertincident

import (
	"context"

	"vogo/api/admin/monitor/alertincident/v1"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	item, err := c.monitorSvc.AlertIncidentDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetOneRes{Item: mapMonitorAlertIncident(*item)}, nil
}
