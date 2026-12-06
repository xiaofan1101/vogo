package system

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/fieldpolicy"
	"vogo/internal/i18n"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	"vogo/utility"
)

type sAudit struct{}

var auditService = &sAudit{}

func Audit() *sAudit {
	return auditService
}

// auditPayloadJSON 把审计快照编码成 JSON，脱敏规则与操作日志相同（递归处理嵌套对象和数组）；
// encoding/json 按键名排序输出，同一快照得到同一文本。
func auditPayloadJSON(payload any) string {
	if payload == nil {
		return "{}"
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "{}"
	}
	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		return "{}"
	}
	result, err := json.Marshal(safelog.RedactPayload(data, nil))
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
	_, err := dbmodel.Public(ctx, dao.PlatformAuditLog).Data(do.PlatformAuditLog{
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
		model := dbmodel.Public(ctx, dao.PlatformAuditLog)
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
	for index := range items {
		items[index].BeforeData = localizeAuditPayload(ctx, items[index].BeforeData)
		items[index].AfterData = localizeAuditPayload(ctx, items[index].AfterData)
	}
	return &model.PlatformAuditListOutput{Items: items, Total: total}, nil
}

// tenantActivityModules 是以租户编号为审计目标的模块：租户本身的维护和租户备份。
// 订单、合同等记录的目标是单据编号，不在租户的「最近操作」里。
var tenantActivityModules = []string{"tenant", "tenant_backup"}

// tenantActivityLimit 是租户详情里「最近操作」的条数，完整记录在平台审计页查看。
const tenantActivityLimit = 10

// TenantActivities 返回平台对这个租户最近做过的操作，最新的在前。目标编号精确匹配。
func (s *sAudit) TenantActivities(ctx context.Context, tenantId string) ([]model.PlatformAuditActivityItem, error) {
	columns := dao.PlatformAuditLog.Columns()
	items := make([]model.PlatformAuditActivityItem, 0, tenantActivityLimit)
	err := dbmodel.Public(ctx, dao.PlatformAuditLog).
		Fields(columns.Id, columns.Module, columns.Action, columns.ActorName, columns.CreatedAt).
		Where(do.PlatformAuditLog{TargetId: tenantId}).
		WhereIn(columns.Module, tenantActivityModules).
		OrderDesc(columns.CreatedAt).
		OrderDesc(columns.Id).
		Limit(tenantActivityLimit).
		Scan(&items)
	if err != nil && !dbmodel.IsNoRows(err) {
		return nil, err
	}
	return items, nil
}

func (s *sAudit) CleanBefore(ctx context.Context, before time.Time) error {
	columns := dao.PlatformAuditLog.Columns()
	for range DatabaseMaintenanceMaxBatches {
		var rows []struct {
			Id string `json:"id"`
		}
		if err := dbmodel.Public(ctx, dao.PlatformAuditLog).
			Fields(columns.Id).
			WhereLT(columns.CreatedAt, before).
			OrderAsc(columns.CreatedAt).
			Limit(DatabaseMaintenanceBatchSize).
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
		if _, err := dbmodel.Public(ctx, dao.PlatformAuditLog).WhereIn(columns.Id, ids).Delete(); err != nil {
			return err
		}
		if len(rows) < DatabaseMaintenanceBatchSize {
			return nil
		}
	}
	return nil
}

// localizeAuditPayload 把审计快照里存成编码的失败原因（"error": {"key": 编码, "params": 参数}）按查看人的语言渲染成文字，
// 其余内容原样返回；快照不是 JSON 对象或没有这样的失败原因时不改动。
func localizeAuditPayload(ctx context.Context, raw string) string {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var data map[string]any
	if err := decoder.Decode(&data); err != nil {
		return raw
	}
	reason, ok := data["error"].(map[string]any)
	if !ok {
		return raw
	}
	key, ok := reason["key"].(string)
	if !ok || !i18n.Has(key) {
		return raw
	}
	params, err := json.Marshal(reason["params"])
	if err != nil {
		return raw
	}
	data["error"] = i18n.Stored(ctx, key, string(params))
	localized, err := json.Marshal(data)
	if err != nil {
		return raw
	}
	return string(localized)
}
