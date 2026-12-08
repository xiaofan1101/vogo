package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	systemauditlog "vogo/internal/service/system/auditlog"
)

var LoginLog = cLoginLog{}

type cLoginLog struct{}

// List 获取登录日志列表
func (c *cLoginLog) List(ctx context.Context, req *v1.LoginLogListReq) (res *v1.LoginLogListRes, err error) {
	output, err := systemauditlog.LoginLog().List(ctx, mapLoginLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapLoginLogListOutput(output), nil
}

// Delete 删除登录日志
func (c *cLoginLog) Delete(ctx context.Context, req *v1.LoginLogDeleteReq) (res *v1.LoginLogDeleteRes, err error) {
	output, err := systemauditlog.LoginLog().Delete(ctx, req.Ids)
	if err != nil {
		return nil, err
	}
	return &v1.LoginLogDeleteRes{LoginLogDeleteResult: mapLoginLogDeleteResult(output)}, nil
}

// Clean 清空登录日志
func (c *cLoginLog) Clean(ctx context.Context, req *v1.LoginLogCleanReq) (res *v1.LoginLogCleanRes, err error) {
	output, err := systemauditlog.LoginLog().Clean(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.LoginLogCleanRes{LoginLogDeleteResult: mapLoginLogDeleteResult(output)}, nil
}
