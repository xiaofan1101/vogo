package alertrule

import (
	"context"

	"vogo/api/admin/monitor/alertrule/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.monitorSvc.AlertRuleUpdate(ctx, &model.MonitorAlertRuleUpdateInput{Id: req.Id, MonitorAlertRuleCreateInput: model.MonitorAlertRuleCreateInput{Name: req.Name, Metric: req.Metric, Comparator: req.Comparator, Threshold: req.Threshold, WindowMinutes: req.WindowMinutes, ConsecutiveHits: req.ConsecutiveHits, CooldownSeconds: req.CooldownSeconds, Channels: req.Channels, Receivers: req.Receivers, BotIds: req.BotIds, BotUserIds: req.BotUserIds, SilencedUntil: req.SilencedUntil, Status: req.Status, Remark: req.Remark}, KeepReceivers: req.KeepReceivers})
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Id: id}, nil
}
