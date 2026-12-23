package openapi

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/viewtime"
)

const (
	// callLogDefaultRange 是没给时间范围时查多久：排障一般看最近一天。
	callLogDefaultRange = 24 * time.Hour
	// usageMaxDays 是用量统计一次最多查多少天，和用量统计的保留天数一致。
	usageMaxDays = 400
)

const callLogFields = "id,app_id,token_key,api_code,method,path,client_ip,user_agent,http_status,result,reason,duration_ms,trace_id,created_at"

func parseCallLogRange(from, to string) (time.Time, time.Time, error) {
	end := time.Now()
	if strings.TrimSpace(to) != "" {
		parsed, err := time.Parse(time.RFC3339, to)
		if err != nil {
			return time.Time{}, time.Time{}, managedAPIInvalid("openapi.log_range_invalid")
		}
		end = parsed
	}
	start := end.Add(-callLogDefaultRange)
	if strings.TrimSpace(from) != "" {
		parsed, err := time.Parse(time.RFC3339, from)
		if err != nil {
			return time.Time{}, time.Time{}, managedAPIInvalid("openapi.log_range_invalid")
		}
		start = parsed
	}
	if !start.Before(end) {
		return time.Time{}, time.Time{}, managedAPIInvalid("openapi.log_range_invalid")
	}
	return start, end, nil
}

// CallLogs 分页查询本租户的调用日志，总数按大表列表规则封顶（页面要真实总数时由控制器带 WithExactListTotal）。
func (s *Service) CallLogs(ctx context.Context, in model.OpenAPICallLogListInput) (*model.OpenAPICallLogListOutput, error) {
	if bizctx.TenantID(ctx) == "" {
		return nil, managedAPIDenied()
	}
	return callLogs(ctx, bizctx.TenantID(ctx), in)
}

func callLogs(ctx context.Context, tenant string, in model.OpenAPICallLogListInput) (*model.OpenAPICallLogListOutput, error) {
	start, end, err := parseCallLogRange(in.From, in.To)
	if err != nil {
		return nil, err
	}
	out := &model.OpenAPICallLogListOutput{Items: []model.OpenAPICallLogItem{}}
	err = tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		query := dao.OpenApiCallLog.Ctx(ctx).TX(tx).Where(do.OpenApiCallLog{TenantId: tenant}).
			WhereGTE("created_at", start).WhereLT("created_at", end)
		if in.AppIds != nil {
			if len(in.AppIds) == 0 || in.AppId > 0 && !slices.Contains(in.AppIds, in.AppId) {
				return nil
			}
			query = query.WhereIn("app_id", in.AppIds)
		}
		if in.AppId > 0 {
			query = query.Where(do.OpenApiCallLog{AppId: in.AppId})
		}
		for column, value := range map[string]string{"api_code": in.ApiCode, "result": in.Result, "reason": in.Reason, "client_ip": in.ClientIP, "trace_id": in.TraceId} {
			if value = strings.TrimSpace(value); value != "" {
				query = query.Where(column, value)
			}
		}
		var err error
		if out.Total, out.TotalCapped, err = pgmodel.ListTotal(ctx, query.Clone()); err != nil {
			return err
		}
		rows := []entity.OpenApiCallLog{}
		page, err := pgmodel.LargePage(query, "id", "created_at DESC, id DESC", pgmodel.ListPage{Page: in.Page, Size: in.PageSize, Total: out.Total, TotalCapped: out.TotalCapped})
		if err != nil {
			return err
		}
		if err = page.Fields(callLogFields).Scan(&rows); err != nil {
			return err
		}
		out.Items, err = callLogItemsTx(ctx, tx, tenant, rows)
		return err
	})
	return out, err
}

func callLogItemsTx(ctx context.Context, tx gdb.TX, tenant string, rows []entity.OpenApiCallLog) ([]model.OpenAPICallLogItem, error) {
	appIDs := []int64{}
	for _, row := range rows {
		if row.AppId > 0 && !slices.Contains(appIDs, row.AppId) {
			appIDs = append(appIDs, row.AppId)
		}
	}
	names, err := namesByIDTx(ctx, dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: tenant}), appIDs)
	if err != nil {
		return nil, err
	}
	items := make([]model.OpenAPICallLogItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.OpenAPICallLogItem{
			Id: row.Id, AppId: row.AppId, AppName: names[row.AppId], TokenKey: row.TokenKey, ApiCode: row.ApiCode, Method: row.Method, Path: row.Path,
			ClientIp: row.ClientIp, UserAgent: row.UserAgent, HttpStatus: row.HttpStatus, Result: row.Result, Reason: row.Reason,
			DurationMs: row.DurationMs, TraceId: row.TraceId, CreatedAt: viewtime.Format(row.CreatedAt),
		})
	}
	return items, nil
}

// Usage 按天列出本租户的用量统计；from、to 是 UTC 日期（YYYY-MM-DD，都包含）。
func (s *Service) Usage(ctx context.Context, appID int64, from, to string) ([]model.OpenAPIUsageItem, error) {
	if bizctx.TenantID(ctx) == "" {
		return nil, managedAPIDenied()
	}
	return usage(ctx, bizctx.TenantID(ctx), appID, nil, from, to)
}

// usage 按天列出用量统计；appIDs 不为空时只查这些应用（开发者只看自己的应用）。
func usage(ctx context.Context, tenant string, appID int64, appIDs []int64, from, to string) ([]model.OpenAPIUsageItem, error) {
	start, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return nil, managedAPIInvalid("openapi.usage_range_invalid")
	}
	end, err := time.Parse(time.DateOnly, to)
	if err != nil || end.Before(start) || end.Sub(start) > usageMaxDays*24*time.Hour {
		return nil, managedAPIInvalid("openapi.usage_range_invalid")
	}
	out := []model.OpenAPIUsageItem{}
	err = tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		query := dao.OpenApiUsageDaily.Ctx(ctx).TX(tx).Where(do.OpenApiUsageDaily{TenantId: tenant}).
			WhereGTE("stat_date", from).WhereLTE("stat_date", to)
		if appIDs != nil {
			if len(appIDs) == 0 || appID > 0 && !slices.Contains(appIDs, appID) {
				return nil
			}
			query = query.WhereIn("app_id", appIDs)
		}
		if appID > 0 {
			query = query.Where(do.OpenApiUsageDaily{AppId: appID})
		}
		rows := []entity.OpenApiUsageDaily{}
		if err := query.Fields("stat_date,app_id,api_code,total,ok,denied,limited,error,duration_ms_sum").OrderAsc("stat_date").OrderAsc("api_code").Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			item := model.OpenAPIUsageItem{StatDate: row.StatDate.Format("Y-m-d"), AppId: row.AppId, ApiCode: row.ApiCode, Total: row.Total, Ok: row.Ok, Denied: row.Denied, Limited: row.Limited, Error: row.Error}
			if row.Total > 0 {
				item.AvgDurationMs = row.DurationMsSum / row.Total
			}
			out = append(out, item)
		}
		return nil
	})
	return out, err
}
