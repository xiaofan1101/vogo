package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	systemauditlog "vogo/internal/service/system/auditlog"
)

var OperLog = cOperLog{}

type cOperLog struct{}

// List 获取操作日志列表
func (c *cOperLog) List(ctx context.Context, req *v1.OperLogListReq) (res *v1.OperLogListRes, err error) {
	output, err := systemauditlog.OperLog().List(ctx, mapOperLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapOperLogListOutput(output), nil
}

// Modules 获取操作日志模块列表
func (c *cOperLog) Modules(ctx context.Context, req *v1.OperLogModulesReq) (res *v1.OperLogModulesRes, err error) {
	options := systemauditlog.OperationLogModuleOptions(ctx)
	items := make([]v1.OperLogModuleItem, 0, len(options))
	for _, option := range options {
		items = append(items, v1.OperLogModuleItem{Value: option.Value, Label: option.Label})
	}
	return &v1.OperLogModulesRes{Items: items}, nil
}

// TenantActivities 获取租户最近操作
func (c *cOperLog) TenantActivities(ctx context.Context, req *v1.OperLogTenantActivitiesReq) (res *v1.OperLogTenantActivitiesRes, err error) {
	activities, err := systemauditlog.OperLog().TenantActivities(ctx, req.TenantId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.OperLogTenantActivityItem, 0, len(activities))
	for _, item := range activities {
		items = append(items, v1.OperLogTenantActivityItem{Id: item.Id, TargetType: item.TargetType, Action: item.Action, Username: item.Username, CreatedAt: item.CreatedAt})
	}
	return &v1.OperLogTenantActivitiesRes{Items: items}, nil
}

// Delete 删除操作日志
func (c *cOperLog) Delete(ctx context.Context, req *v1.OperLogDeleteReq) (res *v1.OperLogDeleteRes, err error) {
	err = systemauditlog.OperLog().Delete(ctx, req.Ids)
	return &v1.OperLogDeleteRes{}, err
}

// Clean 清空操作日志
func (c *cOperLog) Clean(ctx context.Context, req *v1.OperLogCleanReq) (res *v1.OperLogCleanRes, err error) {
	err = systemauditlog.OperLog().Clean(ctx)
	return &v1.OperLogCleanRes{}, err
}
