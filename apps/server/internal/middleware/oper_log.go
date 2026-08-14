package middleware

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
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
}

// OperLog 操作日志记录中间件
func OperLog(r *ghttp.Request) {
	// 必须在 Next() 之前捕获请求数据，Next() 之后 request 可能被回收
	start := time.Now()
	method := r.Method
	path := r.URL.Path
	ip := r.GetClientIp()
	userAgent := r.UserAgent()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	username := r.GetCtxVar(consts.CtxKeyUsername).String()
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()

	// 获取请求体（仅 POST，必须在 Next 前读取）
	requestBody := ""
	if method == "POST" {
		requestBody = r.GetBodyString()
		requestBody = sanitizeOperationBody(path, requestBody)
		if len(requestBody) > 4096 {
			requestBody = requestBody[:4096]
		}
	}

	r.Middleware.Next()

	// Next() 之后读取响应数据
	responseBuffer := r.Response.BufferString()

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
		responseBody = sanitizeOperationBody(path, responseBuffer)
		if len(responseBody) > 4096 {
			responseBody = responseBody[:4096]
		}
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

	// 异步写入日志（使用独立 context，避免请求结束后 ctx 被取消）
	go func() {
		asyncCtx := gctx.New()
		err := service.Tenant().WithTenantContext(asyncCtx, tenantId, func(ctx context.Context) error {
			_, err := dao.SysLog.Ctx(ctx).Data(do.SysLog{
				Id:           id,
				TenantId:     tenantId,
				Title:        title,
				Method:       method,
				Url:          path,
				Ip:           ip,
				UserAgent:    userAgent,
				RequestBody:  requestBody,
				ResponseBody: responseBody,
				Status:       status,
				Duration:     duration,
				UserId:       userId,
				Username:     username,
			}).Insert()
			return err
		})
		if err != nil {
			g.Log().Errorf(asyncCtx, "写入操作日志失败: %v", err)
		}
	}()
}

func isOperationLogModuleEnabled(ctx context.Context, module string) bool {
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
	agentManager := strings.HasPrefix(normalizedPath, "/admin/agent-manager")
	var data any
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		if strings.HasPrefix(normalizedPath, "/admin/job-center") || agentManager {
			return "***"
		}
		return body
	}
	redactOperationValue(
		data,
		strings.HasPrefix(normalizedPath, "/admin/config-center"),
		strings.HasPrefix(normalizedPath, "/admin/job-center"),
		agentManager,
	)

	result, err := json.Marshal(data)
	if err != nil {
		return body
	}
	return string(result)
}

func redactOperationValue(value any, configCenter, jobCenter, agentManager bool) {
	switch data := value.(type) {
	case map[string]any:
		for key, item := range data {
			lower := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
			genericSensitive := strings.Contains(lower, "password") || strings.Contains(lower, "token") || (strings.Contains(lower, "secret") && lower != "issecret")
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

func isJobCenterOperationSensitiveKey(normalizedKey string) bool {
	switch normalizedKey {
	case "handlerparams", "definitionsnapshot", "triggerparams", "params", "payload", "result",
		"output", "error", "errormessage", "content", "receiver", "receivers":
		return true
	default:
		return false
	}
}
