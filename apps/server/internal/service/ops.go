package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/v1"
)

type sOps struct{}

var opsService = &sOps{}

func Ops() *sOps {
	return opsService
}

func buildOpsStatus(name string, ok bool, message string) v1.OpsStatusItem {
	status := "ok"
	if !ok {
		status = "error"
	}
	return v1.OpsStatusItem{Name: name, Status: status, Message: message}
}

func (s *sOps) Overview(ctx context.Context) (*v1.OpsOverviewRes, error) {
	health, err := s.Health(ctx)
	if err != nil {
		return nil, err
	}
	logs, err := s.CronLogList(ctx, &v1.OpsCronLogListReq{Page: 1, PageSize: 5})
	if err != nil {
		return nil, err
	}
	return &v1.OpsOverviewRes{Statuses: health.Statuses, RecentCronLog: logs.Items}, nil
}

func (s *sOps) Health(ctx context.Context) (*v1.OpsHealthRes, error) {
	statuses := []v1.OpsStatusItem{}
	if _, err := g.DB().Ctx(ctx).Raw("SELECT 1").Value(); err != nil {
		statuses = append(statuses, buildOpsStatus("database", false, err.Error()))
	} else {
		statuses = append(statuses, buildOpsStatus("database", true, "connected"))
	}
	if _, err := g.Redis().Do(ctx, "PING"); err != nil {
		statuses = append(statuses, buildOpsStatus("redis", false, err.Error()))
	} else {
		statuses = append(statuses, buildOpsStatus("redis", true, "connected"))
	}
	driver := g.Cfg().MustGet(ctx, "upload.driver", "local").String()
	statuses = append(statuses, buildOpsStatus("storage", true, driver))
	return &v1.OpsHealthRes{Statuses: statuses}, nil
}

func (s *sOps) CronLogList(ctx context.Context, req *v1.OpsCronLogListReq) (*v1.OpsCronLogListRes, error) {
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
	var items []v1.OpsCronLogItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.OpsCronLogItem{}
	}
	return &v1.OpsCronLogListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sOps) MigrationList(ctx context.Context, req *v1.OpsMigrationListReq) (*v1.OpsMigrationListRes, error) {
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
	var items []v1.OpsMigrationItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.OpsMigrationItem{}
	}
	return &v1.OpsMigrationListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sOps) Storage(ctx context.Context) (*v1.OpsStorageRes, error) {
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
	return &v1.OpsStorageRes{
		Driver:       g.Cfg().MustGet(ctx, "upload.driver", "local").String(),
		FileCount:    row.FileCount,
		TotalSize:    row.TotalSize,
		PublicPrefix: g.Cfg().MustGet(ctx, "upload.publicPrefix", "/api/v1/upload").String(),
	}, nil
}
