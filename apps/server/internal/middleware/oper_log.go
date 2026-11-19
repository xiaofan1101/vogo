package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/tenancy"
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

type operationAuditKey struct{}

type operationAudit struct {
	entry    operationLogEntry
	started  time.Time
	critical bool
}

// OperLog runs after authentication and before the business transaction and
// permission guards. Mutations reserve a durable audit row before any effects.
func OperLog(r *ghttp.Request) {
	values := bizctx.Current(r.GetCtx())
	path := r.URL.Path
	parts := strings.Split(strings.TrimPrefix(normalizePermissionPath(path), "/admin/"), "/")
	action := parts[len(parts)-1]
	critical := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
	if !critical && !alwaysAuditedRead(path) && !isOperationLogModuleEnabled(r.GetCtx(), parts[0]) {
		r.Middleware.Next()
		return
	}
	title := operTitleMap[action]
	if title == "" {
		title = action
	}
	audit := &operationAudit{started: time.Now(), critical: critical, entry: operationLogEntry{
		Id: utility.GenID(), TenantId: values.TenantID, UserId: values.UserID, Username: values.Username,
		Ip: values.ClientIP, UserAgent: values.UserAgent, TraceId: responseTraceId(r),
		Title: parts[0] + " - " + title, Method: r.Method, Url: path, Status: 3,
		RequestBody: operationLogRequestBody(r.Method, path, r.ContentLength, r.GetBodyString),
	}}
	if critical {
		if err := persistOperationLog(audit.entry, false); err != nil {
			logOperationAuditError(audit.entry, err)
			r.SetError(gerror.NewCode(gcode.CodeServerBusy, "审计服务暂不可用，请稍后重试"))
			return
		}
	}
	r.SetCtx(context.WithValue(r.GetCtx(), operationAuditKey{}, audit))
	r.Middleware.Next()
}

// Called after ResponseHandler has observed the final transaction outcome and
// assembled the final response. Never infer success from a partial JSON buffer.
func finishOperationLog(r *ghttp.Request) {
	audit, ok := r.GetCtx().Value(operationAuditKey{}).(*operationAudit)
	if !ok {
		return
	}
	entry := audit.entry
	entry.Status = 1
	if r.GetError() != nil || r.Response.Status >= http.StatusBadRequest {
		entry.Status = 2
	}
	entry.Duration = int(time.Since(audit.started).Milliseconds())
	// 读取请求的响应只给有权查看的人（他人收件箱、个人资料等），看日志的人不一定有对应模块和字段权限，只记状态和耗时。
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		entry.ResponseBody = "***"
		if r.Response.BufferLength() <= operationLogReadLimitBytes {
			entry.ResponseBody = operationLogStoredBody(entry.Url, r.Response.BufferString())
		}
	}
	if audit.critical {
		// Failure leaves the durable row pending. Do not turn a committed business
		// result into a retryable failure or claim that the business rolled back.
		if err := persistOperationLog(entry, true); err != nil {
			logOperationAuditError(entry, err)
		}
	} else {
		enqueueOperationLog(entry)
	}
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
				if err := persistOperationLog(entry, false); err != nil {
					logOperationAuditError(entry, err)
				}
			}
		}()
	}
}

func persistOperationLog(entry operationLogEntry, finalize bool) error {
	asyncCtx, cancel := context.WithTimeout(bizctx.WithValues(gctx.New(), bizctx.Values{
		TenantID:  entry.TenantId,
		UserID:    entry.UserId,
		Username:  entry.Username,
		TraceID:   entry.TraceId,
		ClientIP:  entry.Ip,
		UserAgent: entry.UserAgent,
	}), 5*time.Second)
	defer cancel()
	return tenancy.Service().WithTenantContext(asyncCtx, entry.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if finalize {
			result, err := dao.SysLog.Ctx(ctx).TX(tx).Where(do.SysLog{Id: entry.Id, TenantId: entry.TenantId, Status: 3}).Data(do.SysLog{Status: entry.Status, ResponseBody: entry.ResponseBody, Duration: entry.Duration}).Update()
			if err != nil {
				return err
			}
			count, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if count != 1 {
				return fmt.Errorf("audit finalization affected %d rows", count)
			}
			return nil
		}
		_, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{
			Id: entry.Id, TenantId: entry.TenantId, Title: entry.Title, Method: entry.Method,
			Url: entry.Url, Ip: entry.Ip, UserAgent: entry.UserAgent,
			RequestBody: entry.RequestBody, ResponseBody: entry.ResponseBody,
			Status: entry.Status, Duration: entry.Duration, UserId: entry.UserId, Username: entry.Username,
		}).Insert()
		return err
	})
}

func logOperationAuditError(entry operationLogEntry, err error) {
	ctx := bizctx.WithValues(gctx.New(), bizctx.Values{TraceID: entry.TraceId, TenantID: entry.TenantId})
	g.Log().Errorf(ctx, "操作审计持久化失败 auditId=%d error=%s", entry.Id, safelog.DiagnosticError(err))
}

// alwaysAuditedRead 下载文件可能带走业务数据，不受操作日志模块配置影响。
func alwaysAuditedRead(path string) bool {
	return strings.HasSuffix(normalizePermissionPath(path), "/download")
}

func isOperationLogModuleEnabled(ctx context.Context, module string) bool {
	// Recovery changes effective permissions and purge is irreversible. These
	// lifecycle operations and notification channel changes retain an audit trail
	// regardless of optional modules.
	if module == "deleted-data" || module == "notification-center" {
		return true
	}
	def, _ := systemconfig.DefinitionFor("sys.log.module")
	value := systemconfig.Config().RuntimeString(ctx, "sys.log.module", def.Default)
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
			if genericSensitive || configSensitive || jobCenterSensitive || agentManagerSensitive || isSignedURLValue(item) {
				data[key] = "***"
				continue
			}
			redactOperationValue(item, configCenter, jobCenter, agentManager)
		}
	case []any:
		for index, item := range data {
			if isSignedURLValue(item) {
				data[index] = "***"
				continue
			}
			redactOperationValue(item, configCenter, jobCenter, agentManager)
		}
	}
}

// isSignedURLValue 识别带签名或令牌参数的链接；这类链接在有效期内可免登录访问文件。
func isSignedURLValue(value any) bool {
	text, ok := value.(string)
	if !ok || !strings.Contains(text, "?") {
		return false
	}
	parsed, err := url.Parse(text)
	if err != nil {
		return false
	}
	for key := range parsed.Query() {
		normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
		if strings.Contains(normalized, "token") || strings.Contains(normalized, "signature") ||
			strings.Contains(normalized, "credential") || strings.Contains(normalized, "secret") || normalized == "sig" {
			return true
		}
	}
	return false
}

func isGenericOperationSensitiveKey(normalizedKey string) bool {
	privateKey := (normalizedKey == "privatekeypem" || strings.HasSuffix(normalizedKey, "privatekey")) &&
		!strings.HasSuffix(normalizedKey, "configured")
	return strings.Contains(normalizedKey, "password") ||
		strings.Contains(normalizedKey, "token") ||
		(strings.Contains(normalizedKey, "secret") && normalizedKey != "issecret") ||
		privateKey ||
		isAlertReceiverKey(normalizedKey) ||
		normalizedKey == "apiv3key" || normalizedKey == "samlresponse" || normalizedKey == "relaystate"
}

// isAlertReceiverKey 告警接收人可能是自带凭据的 Webhook 地址（监控告警、任务中心告警都用 receiver/receivers），
// 业务侧加密保存，操作日志在任何路径都不保留。
func isAlertReceiverKey(normalizedKey string) bool {
	return normalizedKey == "receiver" || normalizedKey == "receivers" || strings.Contains(normalizedKey, "webhook")
}

func isJobCenterOperationSensitiveKey(normalizedKey string) bool {
	switch normalizedKey {
	case "handlerparams", "definitionsnapshot", "triggerparams", "params", "payload", "result",
		"output", "error", "errormessage", "content":
		return true
	default:
		return false
	}
}
