package execution

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/jobcenter/execution/v1"
	"vogo/internal/consts"
	systemsession "vogo/internal/service/system/session"
)

func (c *ControllerV1) LogStream(ctx context.Context, req *v1.LogStreamReq) (*v1.LogStreamRes, error) {
	r := g.RequestFromCtx(ctx)
	sessionId := r.GetCtxVar(consts.CtxKeySessionId).String()
	sessionVersion := r.GetCtxVar(consts.CtxKeySessionVersion).Int64()
	events, unsubscribe, err := c.jobCenterSvc.SubscribeExecutionLogs(ctx, req.ExecutionId)
	if err != nil {
		return nil, err
	}
	defer unsubscribe()
	err = serveExecutionLogStream(ctx, r, events, executionLogStreamHeartbeat, func(ctx context.Context) error {
		return systemsession.ValidateAdminStreamSession(ctx, sessionId, sessionVersion)
	})
	return &v1.LogStreamRes{}, err
}
