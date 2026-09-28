package monitor

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
)

type sSystemStatus struct{}

var systemStatusService = &sSystemStatus{}

func SystemStatus() *sSystemStatus {
	return systemStatusService
}

func (s *sSystemStatus) MigrationList(ctx context.Context, req *model.SystemMigrationListInput) (*model.SystemMigrationListOutput, error) {
	currentTenantId := bizctx.TenantIDOrDefault(ctx)

	buildModel := func() *gdb.Model {
		model := dao.TenantSchemaVersion.Ctx(ctx)
		if currentTenantId != "default" {
			model = model.Where("tenant_id", currentTenantId)
		}
		if req.Status != "" {
			model = model.Where("status", req.Status)
		}
		if req.TenantId != "" && currentTenantId == "default" {
			model = model.Where("tenant_id", req.TenantId)
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.SystemMigrationItem
	if err := buildModel().
		Fields("tenant_id, schema_name, version, status, error, applied_at, updated_at").
		Order("updated_at DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.SystemMigrationItem{}
	}
	return &model.SystemMigrationListOutput{Items: items, Total: total}, nil
}

func (s *sSystemStatus) Storage(ctx context.Context) (*model.SystemStorageOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var row struct {
		FileCount int64 `json:"file_count"`
		TotalSize int64 `json:"total_size"`
	}
	_ = dao.SysAttachment.Ctx(ctx).
		Fields("COUNT(*) AS file_count, COALESCE(SUM(size), 0) AS total_size").
		Where(do.SysAttachment{TenantId: tenantId}).
		Scan(&row)
	return &model.SystemStorageOutput{
		Driver:    systemconfig.Config().RuntimeString(ctx, "upload.driver", "local"),
		FileCount: row.FileCount,
		TotalSize: row.TotalSize,
	}, nil
}
