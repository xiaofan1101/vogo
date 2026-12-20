package config

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/system/config/v1"
	"vogo/internal/library/clientip"
	"vogo/internal/model"
)

// Update 保存系统配置
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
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
	err = c.configSvc.UpdateSettings(ctx, in)
	return &v1.UpdateRes{}, err
}
