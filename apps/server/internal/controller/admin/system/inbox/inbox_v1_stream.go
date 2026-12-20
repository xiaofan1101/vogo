package inbox

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/system/inbox/v1"
	"vogo/internal/consts"
)

func (c *ControllerV1) Stream(ctx context.Context, req *v1.StreamReq) (*v1.StreamRes, error) {
	r := g.RequestFromCtx(ctx)
	sessionId := r.GetCtxVar(consts.CtxKeySessionId).String()
	sessionVersion := r.GetCtxVar(consts.CtxKeySessionVersion).Int64()
	events, unsubscribe, err := c.noticeSvc.SubscribeInbox(ctx)
	if err != nil {
		return nil, err
	}
	defer unsubscribe()
	err = serveInboxStream(ctx, r, events, inboxStreamHeartbeat, func(ctx context.Context) error {
		return c.noticeSvc.ValidateInboxStream(ctx, sessionId, sessionVersion)
	})
	return &v1.StreamRes{}, err
}
