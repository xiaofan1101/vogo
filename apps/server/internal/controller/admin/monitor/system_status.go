package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/service"
)

var SystemStatus = cSystemStatus{}

type cSystemStatus struct{}

func (c *cSystemStatus) MigrationList(ctx context.Context, req *v1.SystemMigrationListReq) (res *v1.SystemMigrationListRes, err error) {
	output, err := service.SystemStatus().MigrationList(ctx, mapSystemMigrationListInput(req))
	if err != nil {
		return nil, err
	}
	return mapSystemMigrationListOutput(output), nil
}

func (c *cSystemStatus) Storage(ctx context.Context, req *v1.SystemStorageReq) (res *v1.SystemStorageRes, err error) {
	output, err := service.SystemStatus().Storage(ctx)
	if err != nil {
		return nil, err
	}
	return mapSystemStorageOutput(output), nil
}
