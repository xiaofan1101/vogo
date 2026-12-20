package logforward

import (
	"context"

	"vogo/api/admin/monitor/logforward/v1"
)

// GetList 获取日志外发目标列表
func (c *ControllerV1) GetList(ctx context.Context, _ *v1.GetListReq) (*v1.GetListRes, error) {
	targets, err := c.logForwardSvc.List(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.TargetItem, 0, len(targets))
	for _, target := range targets {
		items = append(items, v1.TargetItem{
			Id: target.Id, Name: target.Name, Kind: target.Kind, Enabled: target.Enabled, LogTypes: target.LogTypes,
			TenantScope: target.TenantScope, ScopeTenantIds: target.ScopeTenantIds, IncludeBodies: target.IncludeBodies,
			Settings: toSettingsDTO(target.Settings), SecretSet: target.SecretSet, Revision: target.Revision,
			EffectiveFrom: target.EffectiveFrom, LastSuccessAt: target.LastSuccessAt, LastError: target.LastError,
			LastErrorAt: target.LastErrorAt, RuntimeDropped: target.RuntimeDropped, CreatedAt: target.CreatedAt, UpdatedAt: target.UpdatedAt,
		})
	}
	return &v1.GetListRes{Items: items}, nil
}
