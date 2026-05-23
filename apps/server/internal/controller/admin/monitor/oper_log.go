package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/service"
)

var OperLog = cOperLog{}

type cOperLog struct{}

// List 获取操作日志列表
func (c *cOperLog) List(ctx context.Context, req *v1.OperLogListReq) (res *v1.OperLogListRes, err error) {
	return service.OperLog().List(ctx, req)
}

// Delete 删除操作日志
func (c *cOperLog) Delete(ctx context.Context, req *v1.OperLogDeleteReq) (res *v1.OperLogDeleteRes, err error) {
	err = service.OperLog().Delete(ctx, req.Ids)
	return &v1.OperLogDeleteRes{}, err
}

// Clean 清空操作日志
func (c *cOperLog) Clean(ctx context.Context, req *v1.OperLogCleanReq) (res *v1.OperLogCleanRes, err error) {
	err = service.OperLog().Clean(ctx)
	return &v1.OperLogCleanRes{}, err
}
