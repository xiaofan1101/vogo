package job

import (
	"context"

	"vogo/api/admin/jobcenter/job/v1"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) MatchAgents(ctx context.Context, req *v1.MatchAgentsReq) (res *v1.MatchAgentsRes, err error) {
	matched, err := c.jobCenterSvc.MatchAgents(ctx, jobmodel.AgentMatchInput{EnvironmentId: req.EnvironmentId, HandlerType: req.HandlerType, AgentSelector: req.AgentSelector, Script: req.Script, ParamNames: req.ParamNames})
	if err != nil {
		return nil, err
	}
	return &v1.MatchAgentsRes{Matched: matched}, nil
}
