package config

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/config/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
)

func (c *ControllerV1) Config(ctx context.Context, req *v1.ConfigReq) (*v1.ConfigRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	identity, err := c.configCenterSvc.ManagedClient(ctx)
	if err != nil {
		return nil, err
	}
	labels, err := parseClientLabels(req.Labels)
	if err != nil {
		return nil, err
	}
	data, err := c.configCenterSvc.ClientConfig(ctx, identity, model.ConfigCenterClientConfigInput{
		AppCode: req.AppId, Cluster: req.Cluster, Namespace: req.Namespace,
		DataCenter: req.DataCenter, ClientIp: bizctx.ClientIP(ctx), Labels: labels,
		ReleaseKey: req.ReleaseKey, IfNoneMatch: parseIfNoneMatch(r.GetHeader("If-None-Match")),
	})
	if err != nil {
		return nil, err
	}
	writeClientConfig(r, data)
	return nil, nil
}
