package logforward

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	forward "vogo/internal/library/logforward"
)

// jobContentLimit 是任务执行日志单条内容外发时保留的最大字节数：脚本打印大量输出时不把目标塞满。
const jobContentLimit = 16 * 1024

// reader 描述一种数据库日志怎么按进度读、怎么转成外发事件。timeColumn 是「完整」的时间：写入即完整的日志用写入时间，
// 写入后才有结果的日志（操作日志、定时任务日志、短信记录）用完成时间，完成前不外发。
type reader struct {
	timeColumn string
	model      func(ctx context.Context, tx gdb.TX) *gdb.Model
	fields     string
	convert    func(ctx context.Context, row gdb.Record, includeBodies bool) forward.Event
}

var readers = map[forward.LogType]reader{
	forward.Operation: {
		timeColumn: "finished_at",
		model:      func(ctx context.Context, tx gdb.TX) *gdb.Model { return dao.SysLog.Ctx(ctx).TX(tx) },
		fields:     "id,tenant_id,title,text_params,method,url,ip,user_agent,request_body,response_body,change_detail,target_type,target_ids,trace_id,status,duration,user_id,username,created_at,finished_at",
		convert:    operationEvent,
	},
	forward.AdminLogin: {
		timeColumn: "login_time",
		model:      func(ctx context.Context, tx gdb.TX) *gdb.Model { return dao.SysLoginLog.Ctx(ctx).TX(tx) },
		fields:     "id,tenant_id,user_id,username,ip,location,browser,os,status,msg,login_time",
		convert:    adminLoginEvent,
	},
	forward.MemberLogin: {
		timeColumn: "created_at",
		model:      func(ctx context.Context, tx gdb.TX) *gdb.Model { return dao.TenantMemberLoginLog.Ctx(ctx).TX(tx) },
		fields:     "id,tenant_id,member_id,username,ip,user_agent,success,message,location,created_at",
		convert:    memberLoginEvent,
	},
	forward.Cron: {
		timeColumn: "finished_at",
		model:      func(ctx context.Context, tx gdb.TX) *gdb.Model { return dao.SysCronLog.Ctx(ctx).TX(tx) },
		fields:     "id,tenant_id,task_id,task_name,invoke_target,status,error,text_params,duration,started_at,finished_at,trigger_kind,retry_of",
		convert:    cronEvent,
	},
	forward.SMS: {
		timeColumn: "finished_at",
		model:      func(ctx context.Context, tx gdb.TX) *gdb.Model { return dao.SmsSendLog.Ctx(ctx).TX(tx) },
		fields:     "id,tenant_id,request_id,template_code,phone_masked,provider,provider_message_id,status,error,text_params,sent_at,created_at,finished_at",
		convert:    smsEvent,
	},
	forward.Job: {
		timeColumn: "created_at",
		model:      func(ctx context.Context, tx gdb.TX) *gdb.Model { return dao.JobLogChunk.Ctx(ctx).TX(tx) },
		fields:     "id,tenant_id,execution_id,shard_id,attempt_id,seq,stream,level,content,logged_at,created_at",
		convert:    jobEvent,
	},
}

// cursorPosition 是已发到的位置：完成时间加日志编号，同一时间的日志按编号排序。
type cursorPosition struct {
	Time time.Time
	ID   int64
	// Saved 表示这是表里存着的发送进度；false 是还没有进度、从目标的生效时间开始。
	Saved bool
}

// readBatch 在租户事务里读出位置之后、upper 之前完整的日志，最多 limit 条。
func readBatch(ctx context.Context, tx gdb.TX, logType forward.LogType, tenantID string, after cursorPosition, upper time.Time, limit int, includeBodies bool) ([]forward.Event, error) {
	r := readers[logType]
	column := r.timeColumn
	rows, err := r.model(ctx, tx).Fields(r.fields).
		Where("tenant_id", tenantID).
		Where(column+" IS NOT NULL").
		Where("("+column+", id) > (?, ?)", after.Time, after.ID).
		Where(column+" <= ?", upper).
		Order(column + " ASC, id ASC").
		Limit(limit).All()
	if err != nil {
		return nil, err
	}
	// 外发的文字按平台默认语言渲染，日志系统里看到的与后台一致。
	renderCtx := bizctx.WithValues(ctx, bizctx.Values{Language: string(i18n.Default)})
	events := make([]forward.Event, 0, len(rows))
	for _, row := range rows {
		event := r.convert(renderCtx, row, includeBodies)
		event.Time = row[column].Time()
		events = append(events, event)
	}
	return events, nil
}

// countBacklog 数位置之后还没发出的日志，最多数到 limit 条：只取编号再数，积压很多时不扫全表。
func countBacklog(ctx context.Context, tx gdb.TX, logType forward.LogType, tenantID string, after cursorPosition, limit int) (int, error) {
	r := readers[logType]
	column := r.timeColumn
	ids, err := r.model(ctx, tx).Fields("id").
		Where("tenant_id", tenantID).
		Where(column+" IS NOT NULL").
		Where("("+column+", id) > (?, ?)", after.Time, after.ID).
		Limit(limit).Array()
	return len(ids), err
}

// eventID 是外发事件的编号「日志种类:租户号:日志编号」。租户表的主键是（租户号、编号），只用编号的话两个租户的日志
// 可能撞号，ES 按编号写文档时后写的会把先写的覆盖掉。
func eventID(logType forward.LogType, row gdb.Record) string {
	return string(logType) + ":" + row["tenant_id"].String() + ":" + row["id"].String()
}

// eventRowID 从事件编号里取出日志编号（最后一段）。
func eventRowID(id string) int64 {
	value, _ := strconv.ParseInt(id[strings.LastIndex(id, ":")+1:], 10, 64)
	return value
}

func operationEvent(ctx context.Context, row gdb.Record, includeBodies bool) forward.Event {
	module, action := routeParts(row["url"].String())
	status := map[int]string{1: "success", 2: "failed"}[row["status"].Int()]
	fields := map[string]any{
		"title":      i18n.Stored(ctx, row["title"].String(), row["text_params"].String()),
		"module":     module,
		"action":     action,
		"method":     row["method"].String(),
		"url":        row["url"].String(),
		"ip":         row["ip"].String(),
		"userAgent":  row["user_agent"].String(),
		"user":       map[string]any{"id": row["user_id"].String(), "name": row["username"].String()},
		"status":     status,
		"durationMs": row["duration"].Int(),
		"traceId":    row["trace_id"].String(),
		"startedAt":  row["created_at"].Time().Format(time.RFC3339Nano),
	}
	if ids := gjson.New(row["target_ids"].String()).Var().Strings(); len(ids) > 0 {
		fields["target"] = map[string]any{"type": row["target_type"].String(), "ids": ids}
	}
	if includeBodies {
		fields["request"] = jsonOrText(row["request_body"].String())
		fields["response"] = jsonOrText(row["response_body"].String())
		if changes := row["change_detail"].String(); changes != "" && changes != "[]" {
			fields["changes"] = gjson.New(changes).Var().Val()
		}
	}
	return forward.Event{ID: eventID(forward.Operation, row), Type: forward.Operation, TenantID: row["tenant_id"].String(), Fields: fields}
}

// routeParts 从接口地址取出模块（/admin/ 后第一段）和动作（最后一段），与操作日志标题的取法一致。
func routeParts(url string) (string, string) {
	_, route, ok := strings.Cut(url, "/admin/")
	if !ok {
		return "", ""
	}
	parts := strings.Split(strings.Trim(route, "/"), "/")
	return parts[0], parts[len(parts)-1]
}

func jsonOrText(text string) any {
	if text == "" {
		return nil
	}
	if parsed := gjson.New(text); parsed != nil && (strings.HasPrefix(strings.TrimSpace(text), "{") || strings.HasPrefix(strings.TrimSpace(text), "[")) {
		return parsed.Var().Val()
	}
	return text
}

func adminLoginEvent(ctx context.Context, row gdb.Record, _ bool) forward.Event {
	fields := map[string]any{
		"user":     map[string]any{"id": row["user_id"].String(), "name": row["username"].String()},
		"ip":       row["ip"].String(),
		"location": row["location"].String(),
		"browser":  row["browser"].String(),
		"os":       row["os"].String(),
		"status":   map[int]string{1: "success", 2: "failed"}[row["status"].Int()],
		"message":  i18n.Stored(ctx, row["msg"].String(), ""),
	}
	return forward.Event{ID: eventID(forward.AdminLogin, row), Type: forward.AdminLogin, TenantID: row["tenant_id"].String(), Fields: fields}
}

func memberLoginEvent(ctx context.Context, row gdb.Record, _ bool) forward.Event {
	status := "failed"
	if row["success"].Bool() {
		status = "success"
	}
	fields := map[string]any{
		"member":    map[string]any{"id": row["member_id"].String(), "name": row["username"].String()},
		"ip":        row["ip"].String(),
		"userAgent": row["user_agent"].String(),
		"location":  row["location"].String(),
		"status":    status,
		"message":   i18n.Stored(ctx, row["message"].String(), ""),
	}
	return forward.Event{ID: eventID(forward.MemberLogin, row), Type: forward.MemberLogin, TenantID: row["tenant_id"].String(), Fields: fields}
}

// cronStatuses 是定时任务日志的状态码对应的英文状态。
var cronStatuses = map[int]string{1: "success", 2: "failed", 4: "skipped", 5: "unknown"}

func cronEvent(ctx context.Context, row gdb.Record, _ bool) forward.Event {
	fields := map[string]any{
		"task":        map[string]any{"id": row["task_id"].String(), "name": row["task_name"].String(), "invokeTarget": row["invoke_target"].String()},
		"status":      cronStatuses[row["status"].Int()],
		"error":       i18n.Stored(ctx, row["error"].String(), row["text_params"].String()),
		"durationMs":  row["duration"].Int(),
		"triggerKind": row["trigger_kind"].String(),
		"retryOf":     row["retry_of"].String(),
		"startedAt":   timeText(row["started_at"]),
		"finishedAt":  timeText(row["finished_at"]),
	}
	return forward.Event{ID: eventID(forward.Cron, row), Type: forward.Cron, TenantID: row["tenant_id"].String(), Fields: fields}
}

func smsEvent(ctx context.Context, row gdb.Record, _ bool) forward.Event {
	fields := map[string]any{
		"requestId":         row["request_id"].String(),
		"templateCode":      row["template_code"].String(),
		"phone":             row["phone_masked"].String(),
		"provider":          row["provider"].String(),
		"providerMessageId": row["provider_message_id"].String(),
		"status":            row["status"].String(),
		"error":             i18n.Stored(ctx, row["error"].String(), row["text_params"].String()),
		"sentAt":            timeText(row["sent_at"]),
	}
	return forward.Event{ID: eventID(forward.SMS, row), Type: forward.SMS, TenantID: row["tenant_id"].String(), Fields: fields}
}

func jobEvent(_ context.Context, row gdb.Record, _ bool) forward.Event {
	content := row["content"].String()
	truncated := false
	if len(content) > jobContentLimit {
		content, truncated = truncateUTF8(content, jobContentLimit), true
	}
	fields := map[string]any{
		"executionId": row["execution_id"].String(),
		"shardId":     row["shard_id"].String(),
		"attemptId":   row["attempt_id"].String(),
		"seq":         row["seq"].Int64(),
		"stream":      row["stream"].String(),
		"level":       row["level"].String(),
		"content":     content,
		"truncated":   truncated,
		"loggedAt":    timeText(row["logged_at"]),
	}
	return forward.Event{ID: eventID(forward.Job, row), Type: forward.Job, TenantID: row["tenant_id"].String(), Fields: fields}
}

func timeText(value *gvar.Var) string {
	if value.IsNil() {
		return ""
	}
	return value.Time().Format(time.RFC3339Nano)
}

// truncateUTF8 截到不超过 limit 字节，不切断多字节字符。
func truncateUTF8(text string, limit int) string {
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}
