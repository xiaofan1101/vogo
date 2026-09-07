package service

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
	"vogo/internal/fieldpolicy"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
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
	requestContext := bizctx.Current(ctx)
	actorId := requestContext.UserID
	actorName := requestContext.Username
	traceId := requestContext.TraceID
	_, err := dao.PlatformAuditLog.Ctx(ctx).Data(do.PlatformAuditLog{
		Id:         strconv.FormatInt(utility.GenID(), 10),
		Module:     module,
		Action:     action,
		TargetId:   targetId,
		ActorId:    actorId,
		ActorName:  actorName,
		TraceId:    traceId,
		BeforeData: gjson.New(auditPayloadJSON(beforeData)),
		AfterData:  gjson.New(auditPayloadJSON(afterData)),
	}).Insert()
	return err
}

func (s *sAudit) List(ctx context.Context, req *model.PlatformAuditListInput) (*model.PlatformAuditListOutput, error) {
	buildModel := func() *gdb.Model {
		model := dao.PlatformAuditLog.Ctx(ctx)
		if req.Module != "" {
			model = model.Where("module", req.Module)
		}
		if req.Action != "" {
			model = model.Where("action", req.Action)
		}
		if req.TargetId != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "target_id ILIKE ?"), "%"+req.TargetId+"%")
		}
		if req.TraceId != "" {
			model = model.Where("trace_id", req.TraceId)
		}
		if req.BeginTime != "" {
			model = model.Where("created_at >= ?", req.BeginTime)
		}
		if req.EndTime != "" {
			model = model.Where("created_at <= ?", req.EndTime)
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var items []model.PlatformAuditItem
	if err := buildModel().
		Fields("id, module, action, target_id, actor_id, actor_name, trace_id, before_data::text AS before_data, after_data::text AS after_data, created_at").
		Order("created_at DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.PlatformAuditItem{}
	}
	return &model.PlatformAuditListOutput{Items: items, Total: total}, nil
}

func (s *sAudit) CleanBefore(ctx context.Context, before time.Time) error {
	columns := dao.PlatformAuditLog.Columns()
	for range databaseMaintenanceMaxBatches {
		var rows []struct {
			Id string `json:"id"`
		}
		if err := dao.PlatformAuditLog.Ctx(ctx).
			Fields(columns.Id).
			WhereLT(columns.CreatedAt, before).
			OrderAsc(columns.CreatedAt).
			Limit(databaseMaintenanceBatchSize).
			Scan(&rows); err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.Id)
		}
		if _, err := dao.PlatformAuditLog.Ctx(ctx).WhereIn(columns.Id, ids).Delete(); err != nil {
			return err
		}
		if len(rows) < databaseMaintenanceBatchSize {
			return nil
		}
	}
	return nil
}
