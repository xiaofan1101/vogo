package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/v1"
)

type sSystemStatus struct{}

var systemStatusService = &sSystemStatus{}

func SystemStatus() *sSystemStatus {
	return systemStatusService
}

func (s *sSystemStatus) CronLogList(ctx context.Context, req *v1.SystemCronLogListReq) (*v1.SystemCronLogListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Status > 0 {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.TaskName != "" {
		where += fmt.Sprintf(" AND task_name ILIKE $%d", argIdx)
		args = append(args, "%"+strings.TrimSpace(req.TaskName)+"%")
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_cron_log WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, tenant_id, task_name, invoke_target, status, error, duration, started_at, finished_at
		  FROM sys_cron_log
		 WHERE %s
		 ORDER BY started_at DESC, id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.SystemCronLogItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.SystemCronLogItem{}
	}
	return &v1.SystemCronLogListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sSystemStatus) MigrationList(ctx context.Context, req *v1.SystemMigrationListReq) (*v1.SystemMigrationListRes, error) {
	currentTenantId := tenantIdFromContext(ctx)
	where := "1=1"
	args := []interface{}{}
	argIdx := 1
	if currentTenantId != "default" {
		where += fmt.Sprintf(" AND tenant_id = $%d", argIdx)
		args = append(args, currentTenantId)
		argIdx++
	}
	if req.Status != "" {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.TenantId != "" && currentTenantId == "default" {
		where += fmt.Sprintf(" AND tenant_id = $%d", argIdx)
		args = append(args, req.TenantId)
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM public.tenant_schema_version WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT tenant_id, schema_name, version, status, error, applied_at, updated_at
		  FROM public.tenant_schema_version
		 WHERE %s
		 ORDER BY updated_at DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.SystemMigrationItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.SystemMigrationItem{}
	}
	return &v1.SystemMigrationListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sSystemStatus) Storage(ctx context.Context) (*v1.SystemStorageRes, error) {
	tenantId := tenantIdFromContext(ctx)
	var row struct {
		FileCount int64 `json:"file_count"`
		TotalSize int64 `json:"total_size"`
	}
	_ = g.DB().Ctx(ctx).Raw(
		`SELECT COUNT(*) AS file_count, COALESCE(SUM(size), 0) AS total_size
		   FROM sys_attachment
		  WHERE tenant_id=$1 AND deleted_at IS NULL`,
		tenantId,
	).Scan(&row)
	return &v1.SystemStorageRes{
		Driver:       Config().RuntimeString(ctx, "upload.driver", "upload.driver", "local"),
		FileCount:    row.FileCount,
		TotalSize:    row.TotalSize,
		PublicPrefix: Config().RuntimeString(ctx, "upload.publicPrefix", "upload.publicPrefix", "/api/v1/upload"),
	}, nil
}
