package monitor

import (
	"context"
	"vogo/internal/library/pgmodel"

	v1 "vogo/api/admin/monitor"
	systemauditlog "vogo/internal/service/system/auditlog"
)

var LoginLog = cLoginLog{}

type cLoginLog struct{}

// List 获取登录日志列表
func (c *cLoginLog) List(ctx context.Context, req *v1.LoginLogListReq) (res *v1.LoginLogListRes, err error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := systemauditlog.LoginLog().List(ctx, mapLoginLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapLoginLogListOutput(output), nil
}
