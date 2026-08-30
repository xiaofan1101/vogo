package health

import (
	"context"

	v1 "vogo/api/api/health/v1"
)

var Health = cHealth{}

type cHealth struct{}

func (c *cHealth) Check(_ context.Context, _ *v1.HealthReq) (*v1.HealthRes, error) {
	return &v1.HealthRes{Status: "ok"}, nil
}
