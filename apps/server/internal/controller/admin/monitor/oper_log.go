package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	systemauditlog "vogo/internal/service/system/auditlog"
)

var OperLog = cOperLog{}

type cOperLog struct{}

// List 获取操作日志列表
func (c *cOperLog) List(ctx context.Context, req *v1.OperLogListReq) (res *v1.OperLogListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "operLog", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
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
