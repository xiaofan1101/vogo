package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/logforward"
	"vogo/internal/library/operlog"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
)

const (
	operationLogReadLimitBytes  = 64 * 1024
	operationLogStoreLimitBytes = 4096
	// operationLogValueLimitBytes 是记录请求参数时单个字符串值保留的字节数，operationLogArrayLimit 是单个数组保留的元素数
	// （与批量操作 100 项的上限一致）。逐值截断后各参数都能留在 4KiB 的记录里，超长的值不会把其他参数挤出去。
	operationLogValueLimitBytes = 512
	operationLogArrayLimit      = 100
	operationLogQueueCapacity   = 1024
	operationLogWorkerCount     = 2
)

type operationLogEntry struct {
	Id           int64
	TenantId     string
	Title        string
	TextParams   i18n.Params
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
	// Module、RouteAction 是标题里的模块和路由动作；业务交来的动作有翻译时，标题改用业务的动作。
	Module      string
	RouteAction string
	// Changes 是业务交给本次请求的变更，只在请求成功时写入。
	Changes []operlog.Change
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
	recorder *operlog.Recorder
}

// OperLog runs after authentication and before the business transaction and
// permission guards. Mutations and downloads reserve a durable audit row before any effects.
// 操作日志只由这里写：业务通过 operlog.Record 交来改了哪些对象，请求成功结束时与结果一起写进这一行。
func OperLog(r *ghttp.Request) {
	values := bizctx.Current(r.GetCtx())
	path := r.URL.Path
	parts := strings.Split(strings.TrimPrefix(normalizePermissionPath(path), "/admin/"), "/")
	action := parts[len(parts)-1]
	write := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
	// 下载可能带走业务数据，与修改一样先占位：记不下来就不执行。
	critical := write || alwaysAuditedRead(path)
	if skipsOperationLog(r.GetCtx(), critical, path, parts[0]) {
		r.Middleware.Next()
		return
	}
	title, titleParams := systemauditlog.OperationLogTitle(parts[0], action)
	// 修改和下载在执行前写下日志，业务能拿到这条日志的编号（结果延后写入时要用）；查看在结束时才写，没有编号。
	id, reservedID := snowflake.GenID(), int64(0)
	if critical {
		reservedID = id
	}
	ctx, recorder := operlog.WithRecorder(r.GetCtx(), reservedID)
	audit := &operationAudit{started: time.Now(), critical: critical, recorder: recorder, entry: operationLogEntry{
		Id: id, TenantId: values.TenantID, UserId: values.UserID, Username: values.Username,
		Ip: values.ClientIP, UserAgent: values.UserAgent, TraceId: responseTraceId(r),
		Title: title, TextParams: titleParams, Method: r.Method, Url: path, Status: 3,
		RequestBody: operationLogRequestBody(r, path), Module: parts[0], RouteAction: action,
	}}
	if critical {
		if err := persistOperationLog(audit.entry, false); err != nil {
			logOperationAuditError(audit.entry, err)
			r.SetError(inputerror.New(gcode.CodeServerBusy.Code(), "access.audit_unavailable"))
			return
		}
	}
	r.SetCtx(context.WithValue(ctx, operationAuditKey{}, audit))
	r.Middleware.Next()
}

// withAction 在业务交来的动作有翻译时把标题改成它（例如开始上传其实是继续上传）；只改标题，不算变更。
func (entry operationLogEntry) withAction(action string) operationLogEntry {
	if action == "" || systemauditlog.OperationLogReportedAction(entry.RouteAction, action) == entry.RouteAction {
		return entry
	}
	entry.Title, entry.TextParams = systemauditlog.OperationLogTitle(entry.Module, action)
	return entry
}

// withChanges 把业务交来的变更放进日志：只在请求成功时调用，失败的请求没有生效的变更。
// 业务交来的动作有翻译时，标题改用它（同一个接口既能新建又能修改时，写成实际做的那个）。
func (entry operationLogEntry) withChanges(changes []operlog.Change) operationLogEntry {
	if len(changes) == 0 {
		return entry
	}
	entry.Changes = changes
	if action := systemauditlog.OperationLogReportedAction(entry.RouteAction, changes[0].Action); action != entry.RouteAction {
		entry.Title, entry.TextParams = systemauditlog.OperationLogTitle(entry.Module, action)
	}
	return entry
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
	// 结果延后的操作（大文件上传）请求成功时日志保持「结果待确认」，由业务在操作结束时写入最终结果。
	if entry.Status == 1 && audit.recorder.Deferred() {
		return
	}
	entry.Duration = int(time.Since(audit.started).Milliseconds())
	if entry.Status == 1 {
		entry = entry.withAction(audit.recorder.Action()).withChanges(audit.recorder.Changes())
	}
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

// operationLogRequestBody 记录写请求中业务绑定实际用到的参数：查询串、表单、JSON 请求体和上传文件名合并后
// （与参数绑定同一个来源 GetRequestMap），只保留接口请求结构体声明的字段，再脱敏、逐值截断。
// 只看原始 JSON 请求体时，参数放进查询串、改用表单提交或塞入超长填充都能让操作对象不进日志。
func operationLogRequestBody(r *ghttp.Request, path string) string {
	switch strings.ToUpper(r.Method) {
	case "POST", "PUT", "PATCH", "DELETE":
	default:
		return ""
	}
	return operationLogParamsBody(path, declaredRequestParams(r, r.GetRequestMap()))
}

// declaredRequestParams 只保留接口请求结构体声明的参数，按 GoFrame 绑定时的规范键名匹配字段名和标签名。
// 未声明的参数不会被业务使用，留在记录里只会占用长度。没有请求结构体的处理函数保留全部参数。
func declaredRequestParams(r *ghttp.Request, params map[string]any) map[string]any {
	handler := r.GetServeHandler()
	if handler == nil || handler.Handler == nil || len(handler.Handler.Info.ReqStructFields) == 0 {
		return params
	}
	declared := map[string]struct{}{}
	for index := range handler.Handler.Info.ReqStructFields {
		field := &handler.Handler.Info.ReqStructFields[index]
		declared[fieldpolicy.CanonicalParamKey(field.Name())] = struct{}{}
		for _, tag := range []string{"gconv", "param", "c", "p", "json"} {
			if name, _, _ := strings.Cut(field.Tag(tag), ","); name != "" && name != "-" {
				declared[fieldpolicy.CanonicalParamKey(name)] = struct{}{}
			}
		}
	}
	filtered := make(map[string]any, len(params))
	for key, value := range params {
		if _, ok := declared[fieldpolicy.CanonicalParamKey(key)]; ok {
			filtered[key] = value
		}
	}
	return filtered
}

// operationLogParamsBody 把参数脱敏后逐值截断，再整体截断到 operationLogStoreLimitBytes。
func operationLogParamsBody(path string, params map[string]any) string {
	if len(params) == 0 {
		return ""
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return safelog.RedactedPayloadValue
	}
	sanitized := sanitizeOperationBody(path, string(encoded))
	var value any
	if err = json.Unmarshal([]byte(sanitized), &value); err != nil {
		return truncateOperationLogBody(sanitized, operationLogStoreLimitBytes)
	}
	if encoded, err = json.Marshal(shortenOperationLogValue(value)); err != nil {
		return safelog.RedactedPayloadValue
	}
	return truncateOperationLogBody(string(encoded), operationLogStoreLimitBytes)
}

// shortenOperationLogValue 逐值截断请求参数。请求参数是原样记录的数据，不按查看人语言翻译，截断标记用不分语言的写法：
// 字符串截断后接「…[总字节数 B]」，数组截断后在末尾追加一项「…[总项数]」。
func shortenOperationLogValue(value any) any {
	switch typed := value.(type) {
	case string:
		if len(typed) <= operationLogValueLimitBytes {
			return typed
		}
		return fmt.Sprintf("%s…[%d B]", truncateOperationLogBody(typed, operationLogValueLimitBytes), len(typed))
	case []any:
		items := typed
		if len(items) > operationLogArrayLimit {
			items = items[:operationLogArrayLimit]
		}
		shortened := make([]any, 0, len(items)+1)
		for _, item := range items {
			shortened = append(shortened, shortenOperationLogValue(item))
		}
		if len(typed) > operationLogArrayLimit {
			shortened = append(shortened, fmt.Sprintf("…[%d]", len(typed)))
		}
		return shortened
	case map[string]any:
		shortened := make(map[string]any, len(typed))
		for key, item := range typed {
			shortened[key] = shortenOperationLogValue(item)
		}
		return shortened
	default:
		return value
	}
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
	return tenancy.WithTenantContext(asyncCtx, entry.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if finalize {
			// 标题参数照写：业务交来实际做的动作（或变更里的动作）时，标题在结束时才定。
			data := do.SysLog{
				Status: entry.Status, ResponseBody: entry.ResponseBody, Duration: entry.Duration, FinishedAt: gtime.Now(),
				TextParams: gjson.New(i18n.EncodeParams(entry.TextParams)),
			}
			if len(entry.Changes) > 0 {
				data.ChangeDetail, data.TargetType, data.TargetIds = operationLogChangeColumns(entry.Changes)
			}
			result, err := dao.SysLog.Ctx(ctx).TX(tx).Where(do.SysLog{Id: entry.Id, TenantId: entry.TenantId, Status: 3}).Data(data).Update()
			if err != nil {
				return err
			}
			count, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if count != 1 {
				return gerror.Newf("audit finalization affected %d rows", count)
			}
			logforward.MarkNew(ctx, entry.TenantId, logforward.Operation)
			return nil
		}
		data := do.SysLog{
			Id: entry.Id, TenantId: entry.TenantId, Title: entry.Title, TextParams: gjson.New(i18n.EncodeParams(entry.TextParams)), Method: entry.Method,
			Url: entry.Url, Ip: entry.Ip, UserAgent: entry.UserAgent, TraceId: entry.TraceId,
			RequestBody: entry.RequestBody, ResponseBody: entry.ResponseBody,
			Status: entry.Status, Duration: entry.Duration, UserId: entry.UserId, Username: entry.Username,
		}
		if len(entry.Changes) > 0 {
			data.ChangeDetail, data.TargetType, data.TargetIds = operationLogChangeColumns(entry.Changes)
		}
		// 先占位的修改请求此时还没有结果；读取请求在结束时才写，写入即完整。
		if entry.Status != 3 {
			data.FinishedAt = gtime.Now()
		}
		if _, err := dao.SysLog.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
			return err
		}
		if entry.Status != 3 {
			logforward.MarkNew(ctx, entry.TenantId, logforward.Operation)
		}
		return nil
	})
}

// operationLogChangeColumns 返回变更前后、操作对象类型（第一条变更的类型）和操作对象编号三列的值。
func operationLogChangeColumns(changes []operlog.Change) (*gjson.Json, string, *gjson.Json) {
	return gjson.New(changes), changes[0].Type, gjson.New(operlog.TargetIds(changes))
}

func logOperationAuditError(entry operationLogEntry, err error) {
	ctx := bizctx.WithValues(gctx.New(), bizctx.Values{TraceID: entry.TraceId, TenantID: entry.TenantId})
	g.Log().Errorf(ctx, "操作审计持久化失败 auditId=%d error=%s", entry.Id, safelog.DiagnosticError(err))
}

// skipsOperationLog 判断这次请求不记操作日志：修改和下载一律记（大文件上传的自动步骤除外）；查看只在模块勾选时记，
// 本人收件箱的查看不记。
func skipsOperationLog(ctx context.Context, critical bool, path, module string) bool {
	if isChunkUploadStep(path) {
		return true
	}
	if critical {
		return false
	}
	if isPersonalInboxRead(path) {
		return true
	}
	return !isOperationLogModuleEnabled(ctx, module)
}

// personalInboxReads 是本人收件箱的查看：页面每 30 秒自动刷新、实时订阅断线也会重连，只读本人的消息，
// 记下来全是无用记录。收件箱里的已读、移除、清空等修改照常记录。
var personalInboxReads = map[string]bool{
	"/admin/notice/inbox":        true,
	"/admin/notice/inbox/detail": true,
	"/admin/notice/inbox/stream": true,
}

func isPersonalInboxRead(path string) bool {
	return personalInboxReads[normalizePermissionPath(path)]
}

// chunkUploadSteps 是大文件上传里浏览器自动发出的步骤：传分片、合并、查询进度。用户只做了一次上传，
// 只记「开始上传」那一条日志，结果在上传结束时写进那一条。这些步骤只能作用于本人已开始的上传，
// 而开始上传与其他修改一样先写下日志才执行，所以每次上传都有记录。
var chunkUploadSteps = map[string]bool{
	"/admin/attachment/chunk/upload":   true,
	"/admin/attachment/chunk/merge":    true,
	"/admin/attachment/chunk/progress": true,
}

func isChunkUploadStep(path string) bool {
	return chunkUploadSteps[normalizePermissionPath(path)]
}

// alwaysAuditedRead 下载文件可能带走业务数据，不受操作日志模块配置影响。
func alwaysAuditedRead(path string) bool {
	return strings.HasSuffix(normalizePermissionPath(path), "/download")
}

// alwaysAuditedModule 判断模块的所有操作（含查看）是否都记录：这类模块不受操作日志模块配置影响，也不在配置页的可选列表里。
func alwaysAuditedModule(module string) bool {
	return slices.Contains(systemconfig.AlwaysAuditedOperationLogModules, module)
}

func isOperationLogModuleEnabled(ctx context.Context, module string) bool {
	if alwaysAuditedModule(module) {
		return true
	}
	def, _ := systemconfig.DefinitionFor("sys.log.module")
	value := configSvc.RuntimeString(ctx, "sys.log.module", def.Default)
	for _, item := range strings.Split(value, ",") {
		if strings.TrimSpace(item) == module {
			return true
		}
	}
	return false
}

func sanitizeOperationBody(path, body string) string {
	normalizedPath := normalizePermissionPath(path)
	var data any
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		return safelog.RedactedPayloadValue
	}
	// Custom bot URLs embed the credential in a path or query, not a secret key.
	if normalizedPath == "/admin/notification-center/channels/update" {
		if fields, ok := data.(map[string]any); ok {
			for key := range fields {
				if safelog.NormalizeKey(key) == "endpoint" {
					fields[key] = safelog.RedactedPayloadValue
				}
			}
		}
	}
	result, err := json.Marshal(safelog.RedactPayload(data, operationModuleSensitiveKey(normalizedPath)))
	if err != nil {
		return safelog.RedactedPayloadValue
	}
	return string(result)
}

// operationModuleSensitiveKey 返回按接口所属模块额外脱敏的键：配置中心的配置值、任务中心的参数与输出、Agent 管理的私钥与设置，
// 登录和二次验证接口的动态码、恢复码、绑定链接、票据和图形验证码答案。
func operationModuleSensitiveKey(normalizedPath string) func(normalizedKey string) bool {
	// 导出筛选中的异常原因只对具备独立权限的用户可见。
	if normalizedPath == "/admin/export-task/create" || normalizedPath == "/admin/export-task/preview" {
		return func(key string) bool { return key == "alertreason" }
	}
	// 安全配置的具体值只在对应分组的变更记录中展示，操作日志保留分组和结果。
	if normalizedPath == "/admin/config/security/settings" {
		return func(key string) bool { return key == "values" || key == "reset" }
	}
	accountSecurity := strings.HasPrefix(normalizedPath, "/admin/auth/") || strings.HasPrefix(normalizedPath, "/admin/user/mfa") || normalizedPath == "/admin/user/verify-contact"
	configCenter := strings.HasPrefix(normalizedPath, "/admin/config-center")
	jobCenter := strings.HasPrefix(normalizedPath, "/admin/job-center")
	agentManager := strings.HasPrefix(normalizedPath, "/admin/agent-manager") ||
		strings.HasPrefix(normalizedPath, "/admin/platform/agent-manager")
	return func(lower string) bool {
		configSensitive := configCenter && (lower == "value" || lower == "oldvalue" || lower == "newvalue" || lower == "configurations" || lower == "snapshot")
		jobCenterSensitive := jobCenter && isJobCenterOperationSensitiveKey(lower)
		agentManagerSensitive := agentManager && (lower == "privatekeypem" || lower == "settings")
		return lower == "operatorcode" || configSensitive || jobCenterSensitive || agentManagerSensitive || accountSecurity && isAccountSecurityOperationSensitiveKey(lower)
	}
}

// isAccountSecurityOperationSensitiveKey 是登录和二次验证接口里不能记录原值的键（密码、密钥、令牌另由通用规则脱敏）。
func isAccountSecurityOperationSensitiveKey(normalizedKey string) bool {
	switch normalizedKey {
	case "code", "recoverycodes", "otpauthuri", "ticket", "mfaticket", "captchaanswer":
		return true
	default:
		return false
	}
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
