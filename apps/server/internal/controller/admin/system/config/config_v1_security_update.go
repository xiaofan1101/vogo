package config

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/system/config/v1"
	"vogo/internal/library/clientip"
	"vogo/internal/model"
)

func (c *ControllerV1) SecurityUpdate(ctx context.Context, req *v1.SecurityUpdateReq) (res *v1.SecurityUpdateRes, err error) {
	in := model.ConfigUpdateInput{Values: req.Values, Reset: req.Reset}
	if request := g.RequestFromCtx(ctx); request != nil {
		in.ResolveClientIPWithProxies = func(cidrs []string) (string, error) {
			resolver, err := clientip.New(cidrs)
			if err != nil {
				return "", err
			}
			return resolver.Resolve(request.Request), nil
		}
	}
	return &v1.SecurityUpdateRes{}, c.configSvc.SavePage(ctx, req.Section, in)
}
