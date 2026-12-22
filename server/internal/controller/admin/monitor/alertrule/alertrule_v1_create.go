package alertrule

import (
	"context"

	"vogo/api/admin/monitor/alertrule/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.monitorSvc.AlertRuleCreate(ctx, &model.MonitorAlertRuleCreateInput{Name: req.Name, Metric: req.Metric,
		Comparator: req.Comparator, Threshold: req.Threshold, WindowMinutes: req.WindowMinutes, ConsecutiveHits: req.ConsecutiveHits,
		CooldownSeconds: req.CooldownSeconds, Channels: req.Channels, Receivers: req.Receivers,
		BotIds: req.BotIds, BotUserIds: req.BotUserIds, SilencedUntil: req.SilencedUntil,
		Status: req.Status, Remark: req.Remark})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id}, nil
}
