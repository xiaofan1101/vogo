package health

import (
	"context"
	"net/http"

	"vogo/api/api/health/v1"
)

// Live 是存活检查：只要进程能处理请求就返回 200，不访问任何依赖，依赖故障时不会让编排工具重启进程。
func (c *ControllerV1) Live(ctx context.Context, _ *v1.LiveReq) (*v1.LiveRes, error) {
	writeRaw(ctx, http.StatusOK, v1.LiveRes{Status: statusOK})
	return nil, nil
}
