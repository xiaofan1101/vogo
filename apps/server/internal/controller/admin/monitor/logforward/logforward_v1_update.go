package logforward

import (
	"context"

	"vogo/api/admin/monitor/logforward/v1"
	"vogo/internal/model"
)

// Update 保存日志外发目标
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.logForwardSvc.Update(ctx, model.LogForwardTargetUpdateInput{Id: req.Id, LogForwardTargetCreateInput: model.LogForwardTargetCreateInput{Name: req.Name, Kind: req.Kind, Enabled: req.Enabled, LogTypes: req.LogTypes, TenantScope: req.TenantScope, ScopeTenantIds: req.ScopeTenantIds, IncludeBodies: req.IncludeBodies, Settings: fromSettingsDTO(req.Settings), Secret: req.Secret, KeepSecret: req.KeepSecret}})
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Id: id}, nil
}
