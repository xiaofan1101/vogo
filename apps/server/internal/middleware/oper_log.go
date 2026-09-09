package middleware

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	"vogo/internal/service"
	"vogo/utility"
)

// 操作名映射表
var operTitleMap = map[string]string{
	"list":    "查询列表",
	"edit":    "新增/编辑",
	"delete":  "删除",
	"status":  "状态变更",
	"clean":   "清空",
	"upload":  "上传",
	"kick":    "踢出用户",
	"login":   "登录",
	"logout":  "登出",
	"refresh": "刷新Token",
	"preview": "恢复/永久删除预检",
	"restore": "恢复已删除数据",
	"purge":   "永久删除数据",
}

const (
	operationLogReadLimitBytes  = 64 * 1024
	operationLogStoreLimitBytes = 4096
	operationLogQueueCapacity   = 1024
	operationLogWorkerCount     = 2
)

type operationLogEntry struct {
	Id           int64
	TenantId     string
	Title        string
	Method       string
	Url          string
	Ip           string
	UserAgent    string
	RequestBody  string
	ResponseBody string
	Status       int
	Duration     int
	UserId       int64
	Username     string
	TraceId      string
}

var (
	operationLogQueue       = make(chan operationLogEntry, operationLogQueueCapacity)
	operationLogWorkersOnce sync.Once
)

// OperLog 操作日志记录中间件
func OperLog(r *ghttp.Request) {
	// 必须在 Next() 之前捕获请求数据，Next() 之后 request 可能被回收
	start := time.Now()
	method := r.Method
	path := r.URL.Path
	requestContext := bizctx.Current(r.GetCtx())
	ip := requestContext.ClientIP
	userAgent := requestContext.UserAgent
	userId := requestContext.UserID
	username := requestContext.Username
	tenantId := requestContext.TenantID

	// 获取可能修改状态的请求体，必须在 Next 前读取，并严格限制审计副本大小。
	requestBody := operationLogRequestBody(method, path, r.ContentLength, r.GetBodyString)

	r.Middleware.Next()

	// Next() 之后读取响应数据
	responseBuffer := "***"
	if r.Response.BufferLength() <= operationLogReadLimitBytes {
		responseBuffer = r.Response.BufferString()
	}

	// 提取模块名：/admin/{module}/xxx
	normalizedPath := normalizePermissionPath(path)
	parts := strings.Split(strings.TrimPrefix(normalizedPath, "/admin/"), "/")
	if len(parts) < 1 {
		return
	}
	module := parts[0]

	// 检查模块是否开启日志
	if !isOperationLogModuleEnabled(r.GetCtx(), module) {
		return
	}

	// 推断操作名
	action := ""
	if len(parts) > 1 {
		action = parts[len(parts)-1]
	}
	title := operTitleMap[action]
	if title == "" {
		title = action
	}
	title = module + " - " + title

	// 响应体处理
	responseBody := ""
	if !(method == "GET" && action == "list") {
		responseBody = operationLogStoredBody(path, responseBuffer)
	}

	// 判断状态
	status := 1
	var respMap map[string]interface{}
	if err := json.Unmarshal([]byte(responseBuffer), &respMap); err == nil {
		if code, ok := respMap["code"].(float64); ok && code != 0 {
			status = 2
		}
	}

	duration := int(time.Since(start).Milliseconds())
	id := utility.GenID()

	entry := operationLogEntry{
		Id: id, TenantId: tenantId, Title: title, Method: method, Url: path,
		Ip: ip, UserAgent: userAgent, RequestBody: requestBody, ResponseBody: responseBody,
		Status: status, Duration: duration, UserId: userId, Username: username,
		TraceId: responseTraceId(r),
	}
	enqueueOperationLog(entry)
}

func operationLogRequestBody(method, path string, contentLength int64, body func() string) string {
	switch strings.ToUpper(method) {
	case "POST", "PUT", "PATCH", "DELETE":
	default:
		return ""
	}
	if contentLength < 0 || contentLength > operationLogReadLimitBytes {
		return "***"
	}
	raw := body()
	if len(raw) > operationLogReadLimitBytes {
		return "***"
	}
	return operationLogStoredBody(path, raw)
}

func operationLogStoredBody(path, body string) string {
	if body == "" {
		return ""
	}
	if len(body) > operationLogReadLimitBytes {
		return "***"
	}
	return truncateOperationLogBody(sanitizeOperationBody(path, body), operationLogStoreLimitBytes)
}

func truncateOperationLogBody(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	value = value[:limit]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

func enqueueOperationLog(entry operationLogEntry) {
	operationLogWorkersOnce.Do(startOperationLogWorkers)
	if !tryQueueOperationLog(operationLogQueue, entry) {
		ctx := bizctx.WithValues(gctx.New(), bizctx.Values{TraceID: entry.TraceId})
		g.Log().Warningf(ctx, "操作日志队列已满，丢弃日志 traceId=%s url=%s", entry.TraceId, entry.Url)
	}
}

func tryQueueOperationLog(queue chan operationLogEntry, entry operationLogEntry) bool {
	select {
	case queue <- entry:
		return true
	default:
		return false
	}
}

func startOperationLogWorkers() {
	for i := 0; i < operationLogWorkerCount; i++ {
		go func() {
			for entry := range operationLogQueue {
				persistOperationLog(entry)
			}
		}()
	}
}

func persistOperationLog(entry operationLogEntry) {
	asyncCtx := bizctx.WithValues(gctx.New(), bizctx.Values{
		TenantID:  entry.TenantId,
		UserID:    entry.UserId,
		Username:  entry.Username,
		TraceID:   entry.TraceId,
		ClientIP:  entry.Ip,
		UserAgent: entry.UserAgent,
	})
	err := service.Tenant().WithTenantContext(asyncCtx, entry.TenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{
			Id: entry.Id, TenantId: entry.TenantId, Title: entry.Title, Method: entry.Method,
			Url: entry.Url, Ip: entry.Ip, UserAgent: entry.UserAgent,
			RequestBody: entry.RequestBody, ResponseBody: entry.ResponseBody,
			Status: entry.Status, Duration: entry.Duration, UserId: entry.UserId, Username: entry.Username,
		}).Insert()
		return err
	})
	if err != nil {
		g.Log().Errorf(asyncCtx, "写入操作日志失败 error=%s", safelog.DiagnosticError(err))
	}
}

func isOperationLogModuleEnabled(ctx context.Context, module string) bool {
	// Recovery changes effective permissions and purge is irreversible. These
	// lifecycle operations and notification channel changes retain an audit trail
	// regardless of optional modules.
	if module == "deleted-data" || module == "notification-center" {
		return true
	}
	value := service.Config().RuntimeString(ctx, "sys.log.module", "", "auth,user,role,menu,dept,post,dict,config,config-center,job-center,agent-manager,attachment,cron,notice,member,cms")
	for _, item := range strings.Split(value, ",") {
		if strings.TrimSpace(item) == module {
			return true
		}
	}
	return false
}

// sanitizeBody 脱敏请求体中的敏感字段
func sanitizeBody(body string) string {
	return sanitizeOperationBody("", body)
}

func sanitizeOperationBody(path, body string) string {
	normalizedPath := normalizePermissionPath(path)
	agentManager := strings.HasPrefix(normalizedPath, "/admin/agent-manager") ||
		strings.HasPrefix(normalizedPath, "/admin/platform/agent-manager")
	var data any
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		return "***"
	}
	// Custom bot URLs embed the credential in a path or query, not a secret key.
	if normalizedPath == "/admin/notification-center/channels/save" {
		if fields, ok := data.(map[string]any); ok {
			for key := range fields {
				normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
				if normalized == "endpoint" {
					fields[key] = "***"
				}
			}
		}
	}
	redactOperationValue(
		data,
		strings.HasPrefix(normalizedPath, "/admin/config-center"),
		strings.HasPrefix(normalizedPath, "/admin/job-center"),
		agentManager,
	)

	result, err := json.Marshal(data)
	if err != nil {
		return "***"
	}
	return string(result)
}

func redactOperationValue(value any, configCenter, jobCenter, agentManager bool) {
	switch data := value.(type) {
	case map[string]any:
		for key, item := range data {
			lower := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
			genericSensitive := isGenericOperationSensitiveKey(lower)
			configSensitive := configCenter && (lower == "value" || lower == "oldvalue" || lower == "newvalue" || lower == "configurations" || lower == "snapshot")
			jobCenterSensitive := jobCenter && isJobCenterOperationSensitiveKey(lower)
			agentManagerSensitive := agentManager && (lower == "privatekeypem" || lower == "settings")
			if genericSensitive || configSensitive || jobCenterSensitive || agentManagerSensitive {
				data[key] = "***"
				continue
			}
			redactOperationValue(item, configCenter, jobCenter, agentManager)
		}
	case []any:
		for _, item := range data {
			redactOperationValue(item, configCenter, jobCenter, agentManager)
		}
	}
}

func isGenericOperationSensitiveKey(normalizedKey string) bool {
	privateKey := (normalizedKey == "privatekeypem" || strings.HasSuffix(normalizedKey, "privatekey")) &&
		!strings.HasSuffix(normalizedKey, "configured")
	return strings.Contains(normalizedKey, "password") ||
		strings.Contains(normalizedKey, "token") ||
		(strings.Contains(normalizedKey, "secret") && normalizedKey != "issecret") ||
		privateKey ||
		normalizedKey == "apiv3key" || normalizedKey == "samlresponse" || normalizedKey == "relaystate"
}

func isJobCenterOperationSensitiveKey(normalizedKey string) bool {
	switch normalizedKey {
	case "handlerparams", "definitionsnapshot", "triggerparams", "params", "payload", "result",
		"output", "error", "errormessage", "content", "receiver", "receivers":
		return true
	default:
		return false
	}
}
