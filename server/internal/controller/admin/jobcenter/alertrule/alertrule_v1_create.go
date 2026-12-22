package alertrule

import (
	"context"

	"vogo/api/admin/jobcenter/alertrule/v1"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.jobCenterSvc.AlertRuleCreate(ctx, jobmodel.AlertRuleCreateInput{Name: req.Name, JobId: req.JobId,
		EventTypes: req.EventTypes, Channel: req.Channel, Receivers: req.Receivers,
		AlertRuleBots: jobmodel.AlertRuleBots{BotIds: req.BotIds, BotUserIds: req.BotUserIds}, CooldownSeconds: req.CooldownSeconds, Enabled: req.Enabled})
	return &v1.CreateRes{Id: id}, err
}
