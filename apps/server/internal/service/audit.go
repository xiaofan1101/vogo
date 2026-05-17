package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sAudit struct{}

var auditService = &sAudit{}

func Audit() *sAudit {
	return auditService
}

func auditPayloadJSON(payload interface{}) string {
	if payload == nil {
		return "{}"
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "{}"
	}

	var data map[string]interface{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return string(raw)
	}
	for key := range data {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "token") {
			data[key] = "***"
		}
	}

	keys := make([]string, 0, len(data))
	for key := range data {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	ordered := make(map[string]interface{}, len(data))
	for _, key := range keys {
		ordered[key] = data[key]
	}
	result, err := json.Marshal(ordered)
	if err != nil {
		return "{}"
	}
	return string(result)
}

func (s *sAudit) RecordPlatform(ctx context.Context, module, action, targetId string, beforeData, afterData interface{}) error {
	r := ghttp.RequestFromCtx(ctx)
	var (
		actorId   int64
		actorName string
		traceId   string
	)
	if r != nil {
		actorId = r.GetCtxVar(consts.CtxKeyUserId).Int64()
		actorName = r.GetCtxVar(consts.CtxKeyUsername).String()
		traceId = r.GetCtxVar(consts.CtxKeyTraceId).String()
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO public.platform_audit_log
			(id, module, action, target_id, actor_id, actor_name, trace_id, before_data, after_data, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9::jsonb, $10)`,
		fmt.Sprintf("%d", utility.GenID()), module, action, targetId, actorId, actorName, traceId,
		auditPayloadJSON(beforeData), auditPayloadJSON(afterData), time.Now(),
	)
	return err
}

func (s *sAudit) List(ctx context.Context, req *v1.PlatformAuditListReq) (*v1.PlatformAuditListRes, error) {
	where := "1=1"
	args := []interface{}{}
	argIdx := 1

	if req.Module != "" {
		where += fmt.Sprintf(" AND module = $%d", argIdx)
		args = append(args, req.Module)
		argIdx++
	}
	if req.Action != "" {
		where += fmt.Sprintf(" AND action = $%d", argIdx)
		args = append(args, req.Action)
		argIdx++
	}
	if req.TargetId != "" {
		where += fmt.Sprintf(" AND target_id ILIKE $%d", argIdx)
		args = append(args, "%"+req.TargetId+"%")
		argIdx++
	}
	if req.TraceId != "" {
		where += fmt.Sprintf(" AND trace_id = $%d", argIdx)
		args = append(args, req.TraceId)
		argIdx++
	}
	if req.BeginTime != "" {
		where += fmt.Sprintf(" AND created_at >= $%d", argIdx)
		args = append(args, req.BeginTime)
		argIdx++
	}
	if req.EndTime != "" {
		where += fmt.Sprintf(" AND created_at <= $%d", argIdx)
		args = append(args, req.EndTime)
		argIdx++
	}

	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM public.platform_audit_log WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, module, action, target_id, actor_id, actor_name, trace_id,
		       before_data::text AS before_data, after_data::text AS after_data, created_at
		  FROM public.platform_audit_log
		 WHERE %s
		 ORDER BY created_at DESC
		 LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []v1.PlatformAuditItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.PlatformAuditItem{}
	}
	return &v1.PlatformAuditListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sAudit) CleanBefore(ctx context.Context, before time.Time) error {
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`DELETE FROM public.platform_audit_log WHERE created_at < $1`,
		before,
	)
	return err
}
