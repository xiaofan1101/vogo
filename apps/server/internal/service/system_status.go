package service

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/dao"
	"vogo/internal/model/do"
)

type sSystemStatus struct{}

var systemStatusService = &sSystemStatus{}

func SystemStatus() *sSystemStatus {
	return systemStatusService
}

func (s *sSystemStatus) CronLogList(ctx context.Context, req *v1.SystemCronLogListReq) (*v1.SystemCronLogListRes, error) {
	tenantId := tenantIdFromContext(ctx)

	buildModel := func() *gdb.Model {
		model := dao.SysCronLog.Ctx(ctx).Where(do.SysCronLog{TenantId: tenantId})
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		if req.TaskName != "" {
			model = model.Where("task_name ILIKE ?", "%"+strings.TrimSpace(req.TaskName)+"%")
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []v1.SystemCronLogItem
	if err := buildModel().
		Fields("id, tenant_id, task_name, invoke_target, status, error, duration, started_at, finished_at").
		Order("started_at DESC, id DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.SystemCronLogItem{}
	}
	return &v1.SystemCronLogListRes{Items: items, Total: total}, nil
}

func (s *sSystemStatus) MigrationList(ctx context.Context, req *v1.SystemMigrationListReq) (*v1.SystemMigrationListRes, error) {
	currentTenantId := tenantIdFromContext(ctx)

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
	var items []v1.SystemMigrationItem
	if err := buildModel().
		Fields("tenant_id, schema_name, version, status, error, applied_at, updated_at").
		Order("updated_at DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.SystemMigrationItem{}
	}
	return &v1.SystemMigrationListRes{Items: items, Total: total}, nil
}

func (s *sSystemStatus) Storage(ctx context.Context) (*v1.SystemStorageRes, error) {
	tenantId := tenantIdFromContext(ctx)
	var row struct {
		FileCount int64 `json:"file_count"`
		TotalSize int64 `json:"total_size"`
	}
	_ = dao.SysAttachment.Ctx(ctx).
		Fields("COUNT(*) AS file_count, COALESCE(SUM(size), 0) AS total_size").
		Where(do.SysAttachment{TenantId: tenantId}).
		Scan(&row)
	return &v1.SystemStorageRes{
		Driver:       Config().RuntimeString(ctx, "upload.driver", "upload.driver", "local"),
		FileCount:    row.FileCount,
		TotalSize:    row.TotalSize,
		PublicPrefix: Config().RuntimeString(ctx, "upload.publicPrefix", "upload.publicPrefix", "/api/v1/upload"),
	}, nil
}
