package alertincident

import (
	"context"

	"vogo/api/admin/monitor/alertincident/v1"
)

func (c *ControllerV1) Acknowledge(ctx context.Context, req *v1.AcknowledgeReq) (*v1.AcknowledgeRes, error) {
	return &v1.AcknowledgeRes{}, c.monitorSvc.BatchAlertIncidentAcknowledge(ctx, req.Ids)
}
