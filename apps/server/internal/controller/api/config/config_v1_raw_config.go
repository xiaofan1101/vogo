package config

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/config/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemopenapi "vogo/internal/service/system/openapi"
)

func (c *ControllerV1) RawConfig(ctx context.Context, req *v1.RawConfigReq) (*v1.RawConfigRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	// 原始配置内容由租户编写，所有响应都禁止浏览器按内容猜测类型。
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	identity, err := c.configCenterSvc.ManagedClient(ctx)
	if err != nil {
		return nil, err
	}
	labels, err := parseClientLabels(req.Labels)
	if err != nil {
		return nil, err
	}
	data, err := c.configCenterSvc.ClientConfig(ctx, identity, model.ConfigCenterClientConfigInput{
		PermissionCode: systemopenapi.OpenAPIConfigRaw, AppCode: req.AppId, Cluster: req.Cluster, Namespace: req.Namespace,
		DataCenter: req.DataCenter, ClientIp: bizctx.ClientIP(ctx), Labels: labels,
		ReleaseKey: req.ReleaseKey, IfNoneMatch: parseIfNoneMatch(r.GetHeader("If-None-Match")),
	})
	if err != nil {
		return nil, err
	}
	return nil, writeClientRawConfig(r, data, req.Format)
}
