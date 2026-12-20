package health

import (
	"context"
	"net/http"

	"vogo/api/api/health/v1"
)

// Health 检查数据库、Redis 和主密钥就绪状态。本机主密钥尚未确认可用且有健康节点可接管时，返回 503。
func (c *ControllerV1) Health(ctx context.Context, _ *v1.HealthReq) (*v1.HealthRes, error) {
	result := c.readiness.check(ctx)
	status := http.StatusOK
	if result.Status != statusOK {
		status = http.StatusServiceUnavailable
	}
	writeRaw(ctx, status, result)
	return nil, nil
}
