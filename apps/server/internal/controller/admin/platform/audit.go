package platform

import (
	"context"

	v1 "vogo/api/admin/platform"
	"vogo/internal/model"
	systemservice "vogo/internal/service/system"
)

var PlatformAudit = cPlatformAudit{}

type cPlatformAudit struct{}

// List 获取平台审计日志
func (c *cPlatformAudit) List(ctx context.Context, req *v1.PlatformAuditListReq) (res *v1.PlatformAuditListRes, err error) {
	output, err := systemservice.Audit().List(ctx, &model.PlatformAuditListInput{
		Page: req.Page, PageSize: req.PageSize, Module: req.Module, Action: req.Action,
		TargetId: req.TargetId, TraceId: req.TraceId, BeginTime: req.BeginTime, EndTime: req.EndTime,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.PlatformAuditItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.PlatformAuditItem{Id: item.Id, Module: item.Module, Action: item.Action, TargetId: item.TargetId, ActorId: item.ActorId, ActorName: item.ActorName, TraceId: item.TraceId, BeforeData: item.BeforeData, AfterData: item.AfterData, CreatedAt: item.CreatedAt})
	}
	return &v1.PlatformAuditListRes{Items: items, Total: output.Total}, nil
}

// TenantActivities 获取租户最近操作
func (c *cPlatformAudit) TenantActivities(ctx context.Context, req *v1.PlatformAuditTenantActivitiesReq) (res *v1.PlatformAuditTenantActivitiesRes, err error) {
	output, err := systemservice.Audit().TenantActivities(ctx, req.TenantId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.PlatformAuditActivityItem, 0, len(output))
	for _, item := range output {
		items = append(items, v1.PlatformAuditActivityItem{Id: item.Id, Module: item.Module, Action: item.Action, ActorName: item.ActorName, CreatedAt: item.CreatedAt})
	}
	return &v1.PlatformAuditTenantActivitiesRes{Items: items}, nil
}
