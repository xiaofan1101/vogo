package logforward

import (
	"context"

	"vogo/api/admin/monitor/logforward/v1"
	"vogo/internal/model"
)

// Create 保存日志外发目标
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.logForwardSvc.Create(ctx, model.LogForwardTargetCreateInput{
		Name: req.Name, Kind: req.Kind, Enabled: req.Enabled, LogTypes: req.LogTypes, TenantScope: req.TenantScope,
		ScopeTenantIds: req.ScopeTenantIds, IncludeBodies: req.IncludeBodies, Settings: fromSettingsDTO(req.Settings),
		Secret: req.Secret, KeepSecret: req.KeepSecret,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id}, nil
}
