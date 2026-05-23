package agent

import (
	"context"

	v1 "vogo/api/admin/agent"
	"vogo/internal/model"
	agentService "vogo/internal/service/agent"
)

var Agent = cAgent{}

type cAgent struct{}

func (c *cAgent) List(ctx context.Context, req *v1.AgentListReq) (res *v1.AgentListRes, err error) {
	data, err := agentService.Agent().List(ctx, model.AgentListInput{
		AgentId:        req.AgentId,
		RegisterStatus: req.RegisterStatus,
		DispatchStatus: req.DispatchStatus,
		OnlineStatus:   req.OnlineStatus,
		Capability:     req.Capability,
	})
	if err != nil {
		return nil, err
	}
	return &v1.AgentListRes{Items: toApiAgentItems(data.Items), Total: data.Total}, nil
}

func (c *cAgent) Approve(ctx context.Context, req *v1.AgentApproveReq) (res *v1.AgentApproveRes, err error) {
	err = agentService.Agent().Approve(ctx, model.AgentStatusInput{
		AgentId: req.AgentId,
		Remark:  req.Remark,
	})
	return &v1.AgentApproveRes{}, err
}

func (c *cAgent) Dispatch(ctx context.Context, req *v1.AgentDispatchReq) (res *v1.AgentDispatchRes, err error) {
	err = agentService.Agent().Dispatch(ctx, model.AgentDispatchInput{
		AgentId:        req.AgentId,
		DispatchStatus: req.DispatchStatus,
		Remark:         req.Remark,
	})
	return &v1.AgentDispatchRes{}, err
}

func (c *cAgent) Reject(ctx context.Context, req *v1.AgentRejectReq) (res *v1.AgentRejectRes, err error) {
	err = agentService.Agent().Reject(ctx, model.AgentRejectInput{
		AgentId:        req.AgentId,
		RegisterStatus: req.RegisterStatus,
		Remark:         req.Remark,
	})
	return &v1.AgentRejectRes{}, err
}

func (c *cAgent) FieldList(ctx context.Context, req *v1.AgentFieldListReq) (res *v1.AgentFieldListRes, err error) {
	data, err := agentService.Agent().FieldList(ctx, model.AgentFieldListInput{TaskId: req.TaskId})
	if err != nil {
		return nil, err
	}
	return &v1.AgentFieldListRes{Items: toApiAgentFieldItems(data.Items), Total: data.Total}, nil
}

func (c *cAgent) TaskList(ctx context.Context, req *v1.AgentTaskListReq) (res *v1.AgentTaskListRes, err error) {
	data, err := agentService.Agent().TaskList(ctx, model.AgentTaskListInput{
		AgentId: req.AgentId,
		TaskId:  req.TaskId,
	})
	if err != nil {
		return nil, err
	}
	return &v1.AgentTaskListRes{Items: toApiAgentTaskItems(data.Items), Total: data.Total}, nil
}

func (c *cAgent) ShardList(ctx context.Context, req *v1.AgentShardListReq) (res *v1.AgentShardListRes, err error) {
	data, err := agentService.Agent().ShardList(ctx, model.AgentShardListInput{
		AgentId: req.AgentId,
		TaskId:  req.TaskId,
	})
	if err != nil {
		return nil, err
	}
	return &v1.AgentShardListRes{Items: toApiAgentShardItems(data.Items), Total: data.Total}, nil
}

func toApiAgentItems(items []model.AgentItem) []v1.DataIntegrationAgentItem {
	result := make([]v1.DataIntegrationAgentItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.DataIntegrationAgentItem{
			AgentId:                item.AgentId,
			Hostname:               item.Hostname,
			Version:                item.Version,
			Capabilities:           item.Capabilities,
			CertificateFingerprint: item.CertificateFingerprint,
			RegisterStatus:         item.RegisterStatus,
			DispatchStatus:         item.DispatchStatus,
			DispatchAllowed:        item.DispatchAllowed,
			OnlineStatus:           item.OnlineStatus,
			Online:                 item.Online,
			TotalSlots:             item.TotalSlots,
			AvailableSlots:         item.AvailableSlots,
			LastSeenAt:             item.LastSeenAt,
			RegisteredAt:           item.RegisteredAt,
			ApprovedAt:             item.ApprovedAt,
			Remark:                 item.Remark,
		})
	}
	return result
}

func toApiAgentFieldItems(items []model.AgentFieldItem) []v1.DataIntegrationAgentFieldItem {
	result := make([]v1.DataIntegrationAgentFieldItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.DataIntegrationAgentFieldItem{
			TaskId:       item.TaskId,
			FieldPath:    item.FieldPath,
			FieldType:    item.FieldType,
			TypeStats:    item.TypeStats,
			SampleValues: item.SampleValues,
			Count:        item.Count,
			NullCount:    item.NullCount,
			AgentIds:     item.AgentIds,
			FirstSeenAt:  item.FirstSeenAt,
			LastSeenAt:   item.LastSeenAt,
		})
	}
	return result
}

func toApiAgentTaskItems(items []model.AgentTaskItem) []v1.DataIntegrationAgentTaskItem {
	result := make([]v1.DataIntegrationAgentTaskItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.DataIntegrationAgentTaskItem{
			TenantId:      item.TenantId,
			AgentId:       item.AgentId,
			TaskId:        item.TaskId,
			TaskCode:      item.TaskCode,
			SourceType:    item.SourceType,
			Status:        item.Status,
			ShardCount:    item.ShardCount,
			ConfigVersion: item.ConfigVersion,
			ReadTps:       item.ReadTps,
			CleanTps:      item.CleanTps,
			OutputTps:     item.OutputTps,
			LastSeenAt:    item.LastSeenAt,
		})
	}
	return result
}

func toApiAgentShardItems(items []model.AgentShardItem) []v1.DataIntegrationAgentShardItem {
	result := make([]v1.DataIntegrationAgentShardItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.DataIntegrationAgentShardItem{
			TenantId:      item.TenantId,
			AgentId:       item.AgentId,
			TaskId:        item.TaskId,
			ShardKey:      item.ShardKey,
			Status:        item.Status,
			ConfigVersion: item.ConfigVersion,
			Checkpoint:    item.Checkpoint,
			LastSeenAt:    item.LastSeenAt,
		})
	}
	return result
}
