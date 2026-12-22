package alertrule

import (
	"context"

	"vogo/api/admin/jobcenter/alertrule/v1"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.jobCenterSvc.AlertRuleUpdate(ctx, jobmodel.AlertRuleUpdateInput{Id: req.Id, AlertRuleCreateInput: jobmodel.AlertRuleCreateInput{Name: req.Name, JobId: req.JobId, EventTypes: req.EventTypes, Channel: req.Channel, Receivers: req.Receivers, AlertRuleBots: jobmodel.AlertRuleBots{BotIds: req.BotIds, BotUserIds: req.BotUserIds}, CooldownSeconds: req.CooldownSeconds, Enabled: req.Enabled}})
	return &v1.UpdateRes{Id: id}, err
}
