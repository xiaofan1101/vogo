# 功能完善实现计划

> **For agentic workers:** REQUIRED: Use superpowers:subagent-driven-development (if subagents available) or superpowers:executing-plans to implement this plan. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现在线用户管理、操作日志自动采集、定时任务执行引擎、Dashboard 数据对接四个模块

**Architecture:** 后端基于 GoFrame 框架，使用原生 SQL + Redis。前端基于 Vue 3 + Ant Design Vue。遵循现有 service 单例模式、controller 包级变量模式、参数化 SQL 查询模式。

**Tech Stack:** Go (GoFrame v2.10), Redis, PostgreSQL, Vue 3, TypeScript, ECharts

**Spec:** `docs/superpowers/specs/2026-03-19-feature-completion-design.md`

---

## Chunk 1: 操作日志表迁移与字段重命名

### Task 1: 数据库迁移 — 表重命名和字段重命名

**Files:**

- Create: `apps/server/resource/migrations/000006_rename_oper_log.sql`

- [ ] **Step 1: 创建迁移目录和脚本**

```bash
mkdir -p apps/server/resource/migrations
```

```sql
-- 表重命名
ALTER TABLE shared.sys_oper_log RENAME TO sys_log;

-- 字段重命名
ALTER TABLE shared.sys_log RENAME COLUMN req_body TO request_body;
ALTER TABLE shared.sys_log RENAME COLUMN resp_body TO response_body;
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/resource/migrations/000006_rename_oper_log.sql
git commit -m "feat: 添加操作日志表迁移脚本（sys_oper_log → sys_log）"
```

### Task 2: 后端 — 更新操作日志 API 定义

**Files:**

- Modify: `apps/server/api/admin/v1/oper_log.go:24-38`

- [ ] **Step 1: 更新 OperLogItem 结构体字段名**

将 `ReqBody` 和 `RespBody` 改为 `RequestBody` 和 `ResponseBody`：

```go
// OperLogItem 操作日志项
type OperLogItem struct {
	Id           int64  `json:"id"`
	Title        string `json:"title"`
	Method       string `json:"method"`
	Url          string `json:"url"`
	Ip           string `json:"ip"`
	UserAgent    string `json:"userAgent"`
	RequestBody  string `json:"requestBody"`
	ResponseBody string `json:"responseBody"`
	Status       int    `json:"status"`
	Duration     int    `json:"duration"`
	UserId       int64  `json:"userId"`
	Username     string `json:"username"`
	CreatedAt    string `json:"createdAt"`
}
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/api/admin/v1/oper_log.go
git commit -m "feat: 更新 OperLogItem 字段名 reqBody/respBody → requestBody/responseBody"
```

### Task 3: 后端 — 更新操作日志 Service

**Files:**

- Modify: `apps/server/internal/service/oper_log.go`

- [ ] **Step 1: 更新所有 SQL 中的表名和字段名**

将 `shared.sys_oper_log` → `shared.sys_log`，`req_body` → `request_body`，`resp_body` → `response_body`。

`oper_log.go` 第 58 行 COUNT 查询：

```go
totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM shared.sys_log WHERE "+where, countArgs...).Value()
```

第 66 行 SELECT 查询：

```go
query := fmt.Sprintf("SELECT id, title, method, url, ip, user_agent, request_body, response_body, status, duration, user_id, username, created_at FROM shared.sys_log WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
```

第 87 行 DELETE：

```go
`DELETE FROM shared.sys_log WHERE id=$1 AND tenant_id=$2`,
```

第 101-102 行 Clean DELETE：

```go
`DELETE FROM shared.sys_log WHERE tenant_id=$1`,
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/internal/service/oper_log.go
git commit -m "feat: 更新操作日志 service 表名和字段名"
```

### Task 4: 前端 — 更新操作日志 API 类型和视图

**Files:**

- Modify: `apps/web-antd/src/api/system/oper-log.ts:4-17`
- Modify: `apps/web-antd/src/views/system/oper-log/index.vue:204-213`

- [ ] **Step 1: 更新 API Item 接口字段名**

`oper-log.ts` 第 11-12 行：

```typescript
requestBody: string;
responseBody: string;
```

替换原来的 `reqBody` 和 `respBody`。

- [ ] **Step 2: 更新视图中的字段引用**

`index.vue` 第 204-213 行，详情弹窗中的字段：

```html
<a-descriptions-item label="请求参数" :span="2">
  <div style="max-height: 200px; overflow: auto; white-space: pre-wrap">
    {{ detailRecord.requestBody }}
  </div>
</a-descriptions-item>
<a-descriptions-item label="响应结果" :span="2">
  <div style="max-height: 200px; overflow: auto; white-space: pre-wrap">
    {{ detailRecord.responseBody }}
  </div>
</a-descriptions-item>
```

- [ ] **Step 3: Commit**

```bash
git add apps/web-antd/src/api/system/oper-log.ts apps/web-antd/src/views/system/oper-log/index.vue
git commit -m "feat: 前端操作日志字段名同步更新 reqBody/respBody → requestBody/responseBody"
```

---

## Chunk 2: 操作日志自动采集中间件

### Task 5: 后端 — 创建操作日志配置缓存服务

**Files:**

- Create: `apps/server/internal/service/log_config.go`

- [ ] **Step 1: 实现配置缓存**

```go
package service

import (
	"context"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/frame/g"
)

type sLogConfig struct {
	mu      sync.RWMutex
	modules map[string]bool // 需要记录日志的模块
	loaded  bool
}

var logConfigService = &sLogConfig{}

func LogConfig() *sLogConfig {
	return logConfigService
}

// Load 从数据库加载日志配置
func (s *sLogConfig) Load(ctx context.Context) error {
	val, err := g.DB().Ctx(ctx).Raw(
		"SELECT value FROM shared.sys_config WHERE key = 'sys.log.module' AND status = 1 AND deleted_at IS NULL LIMIT 1",
	).Value()
	if err != nil {
		return err
	}

	modules := make(map[string]bool)
	if val.String() != "" {
		for _, m := range strings.Split(val.String(), ",") {
			m = strings.TrimSpace(m)
			if m != "" {
				modules[m] = true
			}
		}
	}

	s.mu.Lock()
	s.modules = modules
	s.loaded = true
	s.mu.Unlock()
	return nil
}

// IsModuleEnabled 判断模块是否开启日志记录
func (s *sLogConfig) IsModuleEnabled(module string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.loaded {
		return false
	}
	return s.modules[module]
}

// Refresh 刷新配置缓存
func (s *sLogConfig) Refresh(ctx context.Context) error {
	return s.Load(ctx)
}
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/internal/service/log_config.go
git commit -m "feat: 添加操作日志模块配置缓存服务"
```

### Task 6: 后端 — 创建操作日志采集中间件

**Files:**

- Create: `apps/server/internal/middleware/oper_log.go`

- [ ] **Step 1: 实现中间件**

```go
package middleware

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/consts"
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
	// ⚠️ 必须在 Next() 之前捕获请求数据，Next() 之后 request 可能被回收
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
		requestBody = sanitizeBody(requestBody)
		if len(requestBody) > 4096 {
			requestBody = requestBody[:4096]
		}
	}

	r.Middleware.Next()

	// Next() 之后读取响应数据
	responseBuffer := r.Response.BufferString()

	// 提取模块名：/admin/{module}/xxx
	parts := strings.Split(strings.TrimPrefix(path, "/admin/"), "/")
	if len(parts) < 1 {
		return
	}
	module := parts[0]

	// 检查模块是否开启日志
	if !service.LogConfig().IsModuleEnabled(module) {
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
		responseBody = responseBuffer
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
		_, err := g.DB().Raw(
			`INSERT INTO shared.sys_log (id, tenant_id, title, method, url, ip, user_agent, request_body, response_body, status, duration, user_id, username, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
			id, tenantId, title, method, path, ip, userAgent,
			requestBody, responseBody, status, duration, userId, username, time.Now(),
		).Exec()
		if err != nil {
			g.Log().Errorf(asyncCtx, "写入操作日志失败: %v", err)
		}
	}()
}

// sanitizeBody 脱敏请求体中的敏感字段
func sanitizeBody(body string) string {
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		return body
	}

	for key := range data {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "token") {
			data[key] = "***"
		}
	}

	result, err := json.Marshal(data)
	if err != nil {
		return body
	}
	return string(result)
}
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/internal/middleware/oper_log.go
git commit -m "feat: 添加操作日志自动采集中间件"
```

### Task 7: 后端 — 注册操作日志中间件和启动加载

**Files:**

- Modify: `apps/server/internal/cmd/cmd.go:42-44`

- [ ] **Step 1: 在已认证路由组中添加 OperLog 中间件和启动时加载配置**

在 `cmd.go` 第 19 行添加 import `"vogo/internal/service"`。

在 `cmd.go` 第 20 行 `s := g.Server()` 之后添加：

```go
			// 加载操作日志配置
			if err := service.LogConfig().Load(ctx); err != nil {
				g.Log().Warningf(ctx, "加载操作日志配置失败: %v", err)
			}
```

在 `cmd.go` 第 44 行 `group.Middleware(middleware.TenantResolver)` 之后添加：

```go
					group.Middleware(middleware.OperLog)
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/internal/cmd/cmd.go
git commit -m "feat: 注册操作日志中间件，启动时加载日志配置"
```

---

## Chunk 3: 在线用户管理

### Task 8: 后端 — 更新 OnlineItem API 定义

**Files:**

- Modify: `apps/server/api/admin/v1/online.go:17-23`

- [ ] **Step 1: 给 OnlineItem 添加 userAgent 字段**

```go
// OnlineItem 在线用户项
type OnlineItem struct {
	UserId    int64  `json:"userId"`
	Username  string `json:"username"`
	RealName  string `json:"realName"`
	Ip        string `json:"ip"`
	UserAgent string `json:"userAgent"`
	LoginTime string `json:"loginTime"`
}
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/api/admin/v1/online.go
git commit -m "feat: OnlineItem 增加 userAgent 字段"
```

### Task 9: 后端 — 重写在线用户 Service（Redis 实现）

**Files:**

- Modify: `apps/server/internal/service/online.go`

- [ ] **Step 1: 重写完整的 online.go**

```go
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
)

type sOnline struct{}

var onlineService = &sOnline{}

func Online() *sOnline {
	return onlineService
}

// onlineSession Redis 中存储的会话信息
type onlineSession struct {
	UserId    int64  `json:"userId"`
	SessionId string `json:"sessionId"`
	Username  string `json:"username"`
	RealName  string `json:"realName"`
	Ip        string `json:"ip"`
	UserAgent string `json:"userAgent"`
	LoginTime string `json:"loginTime"`
}

func onlineSessionKey(tenantId string, userId int64, sessionId string) string {
	return fmt.Sprintf("online:%s:%d:%s", tenantId, userId, sessionId)
}

// SaveSession 保存在线会话到 Redis
func (s *sOnline) SaveSession(ctx context.Context, tenantId string, userId int64, sessionId, username, realName, ip, userAgent string) error {
	session := onlineSession{
		UserId:    userId,
		SessionId: sessionId,
		Username:  username,
		RealName:  realName,
		Ip:        ip,
		UserAgent: userAgent,
		LoginTime: time.Now().Format("2006-01-02 15:04:05"),
	}

	data, err := json.Marshal(session)
	if err != nil {
		return err
	}

	// TTL 与 AccessToken 过期时间一致
	expire, _ := g.Cfg().Get(ctx, "jwt.accessExpire", 7200)
	ttl := time.Duration(expire.Int()) * time.Second

	_, err = g.Redis().Set(ctx, onlineSessionKey(tenantId, userId, sessionId), string(data))
	if err != nil {
		return err
	}
	_, err = g.Redis().Expire(ctx, onlineSessionKey(tenantId, userId, sessionId), int64(ttl.Seconds()))
	return err
}

// RemoveSession 移除在线会话
func (s *sOnline) RemoveSession(ctx context.Context, tenantId string, userId int64, sessionId string) error {
	_, err := g.Redis().Del(ctx, onlineSessionKey(tenantId, userId, sessionId))
	return err
}

// IsOnline 检查用户是否在线（Redis key 是否存在）
func (s *sOnline) IsOnline(ctx context.Context, tenantId string, userId int64, sessionId string) bool {
	val, err := g.Redis().Exists(ctx, onlineSessionKey(tenantId, userId, sessionId))
	if err != nil {
		return false
	}
	return val > 0
}

// List 获取在线用户列表
func (s *sOnline) List(ctx context.Context) (*v1.OnlineListRes, error) {
	r := g.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()

	pattern := fmt.Sprintf("online:%s:*:*", tenantId)
	var cursor uint64
	var items []v1.OnlineItem

	for {
		var keys []string
		var err error
		result, err := g.Redis().Do(ctx, "SCAN", cursor, "MATCH", pattern, "COUNT", 100)
		if err != nil {
			return nil, err
		}
		scanResult := result.Interfaces()
		if len(scanResult) != 2 {
			break
		}
		cursor = uint64(scanResult[0].(int64))
		keyVals := scanResult[1].([]interface{})
		for _, k := range keyVals {
			keys = append(keys, k.(string))
		}

		for _, key := range keys {
			val, err := g.Redis().Get(ctx, key)
			if err != nil || val.IsEmpty() {
				continue
			}
			var session onlineSession
			if err := json.Unmarshal([]byte(val.String()), &session); err != nil {
				continue
			}
			items = append(items, v1.OnlineItem{
				UserId:    session.UserId,
				Username:  session.Username,
				RealName:  session.RealName,
				Ip:        session.Ip,
				UserAgent: session.UserAgent,
				LoginTime: session.LoginTime,
			})
		}

		if cursor == 0 {
			break
		}
	}

	if items == nil {
		items = []v1.OnlineItem{}
	}

	return &v1.OnlineListRes{Items: items, Total: len(items)}, nil
}

// Kick 踢出在线用户
func (s *sOnline) Kick(ctx context.Context, userId int64) error {
	r := g.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	return s.RemoveSession(ctx, tenantId, userId)
}

// OnlineCount 获取当前租户在线用户数
func (s *sOnline) OnlineCount(ctx context.Context, tenantId string) int {
	pattern := fmt.Sprintf("online:%s:*", tenantId)
	count := 0
	var cursor uint64

	for {
		result, err := g.Redis().Do(ctx, "SCAN", cursor, "MATCH", pattern, "COUNT", 100)
		if err != nil {
			break
		}
		scanResult := result.Interfaces()
		if len(scanResult) != 2 {
			break
		}
		cursor = uint64(scanResult[0].(int64))
		keyVals := scanResult[1].([]interface{})
		count += len(keyVals)
		if cursor == 0 {
			break
		}
	}

	return count
}
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/internal/service/online.go
git commit -m "feat: 重写在线用户 service，使用 Redis 存储会话"
```

### Task 10: 后端 — Auth 集成在线会话

**Files:**

- Modify: `apps/server/internal/controller/admin/auth.go:19-43` (Login 方法)
- Modify: `apps/server/internal/controller/admin/auth.go:62-74` (Logout 方法)

- [ ] **Step 1: 在 service/auth.go Login 方法中添加 SaveSession 调用**

Login 在未认证路由组中（无 TenantResolver），但 `user.TenantId` 在 service 层可用。在 `service/auth.go` 第 87 行 `return` 之前添加：

```go
	// 保存在线会话到 Redis
	r := ghttp.RequestFromCtx(ctx)
	if saveErr := Online().SaveSession(ctx, user.TenantId, user.Id, user.Username, user.RealName, r.GetClientIp(), r.UserAgent()); saveErr != nil {
		g.Log().Warningf(ctx, "保存在线会话失败: %v", saveErr)
	}
```

需要在 `service/auth.go` 文件顶部 import 中添加 `"github.com/gogf/gf/v2/net/ghttp"`（如果尚未导入）。注意这里使用 `Online()`（同 package 内直接调用，无需 `service.` 前缀）。

- [ ] **Step 2: 在 controller/admin/auth.go Logout 方法中添加 RemoveSession 调用**

Logout 在已认证路由组中，tenantId 和 userId 从 context 获取。在 `auth.go` Logout 方法中，`r.Cookie.SetHttpCookie(...)` 之后（第 72 行后），添加：

```go
	// 移除在线会话
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	if removeErr := service.Online().RemoveSession(ctx, tenantId, userId); removeErr != nil {
		g.Log().Warningf(ctx, "移除在线会话失败: %v", removeErr)
	}
```

需要在 `controller/admin/auth.go` 顶部导入 `"vogo/internal/consts"` 和 `"github.com/gogf/gf/v2/frame/g"`。

- [ ] **Step 3: Commit**

```bash
git add apps/server/internal/controller/admin/auth.go
git commit -m "feat: 登录/登出时管理 Redis 在线会话"
```

### Task 11: 后端 — Auth 中间件增加在线校验

**Files:**

- Modify: `apps/server/internal/middleware/auth.go`

- [ ] **Step 1: 在 Token 解析成功后添加 Redis 在线检查**

在 `auth.go` 中，`r.SetCtxVar(consts.CtxKeyRoleIds, claims.RoleIds)` 之后（现有代码末尾，`r.Middleware.Next()` 之前），添加：

```go
	// 检查用户是否在线（Redis 会话是否存在）
	if !service.Online().IsOnline(ctx, claims.TenantId, claims.UserId) {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "会话已过期，请重新登录"))
		return
	}
```

需要在文件顶部导入 `"vogo/internal/service"`。

- [ ] **Step 2: Commit**

```bash
git add apps/server/internal/middleware/auth.go
git commit -m "feat: Auth 中间件增加 Redis 在线会话校验"
```

---

## Chunk 4: 定时任务执行引擎

### Task 12: 后端 — 创建定时任务引擎

**Files:**

- Create: `apps/server/internal/service/cron_engine.go`

- [ ] **Step 1: 实现 CronEngine**

```go
package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcron"
	"github.com/gogf/gf/v2/os/gctx"
)

// CronFunc 定时任务函数签名
type CronFunc func(ctx context.Context) error

type sCronEngine struct {
	mu       sync.RWMutex
	registry map[string]CronFunc // 函数注册表
	running  map[int64]string    // 运行中任务: taskId -> gcron entry name
}

var cronEngineService = &sCronEngine{
	registry: make(map[string]CronFunc),
	running:  make(map[int64]string),
}

func CronEngine() *sCronEngine {
	return cronEngineService
}

// Register 注册任务函数
func (s *sCronEngine) Register(name string, fn CronFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.registry[name] = fn
}

// Start 服务启动时加载所有已启用的定时任务
func (s *sCronEngine) Start(ctx context.Context) error {
	// 注册内置任务
	s.Register("cleanExpiredLogs", cleanExpiredLogs)
	s.Register("refreshConfigCache", refreshConfigCache)

	// 从数据库加载已启用的任务
	var tasks []struct {
		Id             int64  `json:"id"`
		Name           string `json:"name"`
		InvokeTarget   string `json:"invoke_target"`
		CronExpression string `json:"cron_expression"`
		MisfirePolicy  int    `json:"misfire_policy"`
		Concurrent     bool   `json:"concurrent"`
	}

	err := g.DB().Ctx(ctx).Raw(
		"SELECT id, name, invoke_target, cron_expression, misfire_policy, concurrent FROM shared.sys_cron WHERE status = 1 AND deleted_at IS NULL",
	).Scan(&tasks)
	if err != nil {
		return err
	}

	for _, task := range tasks {
		if err := s.addTaskInternal(ctx, task.Id, task.Name, task.InvokeTarget, task.CronExpression, task.Concurrent, task.MisfirePolicy); err != nil {
			g.Log().Errorf(ctx, "加载定时任务 [%s] 失败: %v", task.Name, err)
		}
	}

	g.Log().Infof(ctx, "定时任务引擎启动完成，已加载 %d 个任务", len(tasks))
	return nil
}

func (s *sCronEngine) addTaskInternal(ctx context.Context, taskId int64, name, invokeTarget, cronExpression string, concurrent bool, misfirePolicy int) error {
	s.mu.RLock()
	fn, ok := s.registry[invokeTarget]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("未注册的任务函数: %s", invokeTarget)
	}

	entryName := fmt.Sprintf("cron_task_%d", taskId)

	var err error
	if concurrent {
		// 允许并发执行
		_, err = gcron.Add(ctx, cronExpression, func(ctx context.Context) {
			s.executeTask(ctx, name, invokeTarget, fn, concurrent)
		}, entryName)
	} else {
		// 不允许并发执行，使用 gcron.AddSingleton 保证单实例
		_, err = gcron.AddSingleton(ctx, cronExpression, func(ctx context.Context) {
			s.executeTask(ctx, name, invokeTarget, fn, concurrent)
		}, entryName)
	}
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.running[taskId] = entryName
	s.mu.Unlock()

	g.Log().Infof(ctx, "定时任务 [%s] 已注册，cron: %s", name, cronExpression)

	// misfire_policy=1 时立即执行一次
	if misfirePolicy == 1 {
		go s.executeTask(gctx.New(), name, invokeTarget, fn, concurrent)
	}

	return nil
}

func (s *sCronEngine) executeTask(ctx context.Context, name, invokeTarget string, fn CronFunc, concurrent bool) {
	start := time.Now()

	// recover panic
	defer func() {
		if r := recover(); r != nil {
			g.Log().Errorf(ctx, "定时任务 [%s] panic: %v", name, r)
		}
	}()

	err := fn(ctx)
	duration := time.Since(start)

	if err != nil {
		g.Log().Errorf(ctx, "定时任务 [%s] 执行失败，耗时 %v: %v", name, duration, err)
	} else {
		g.Log().Infof(ctx, "定时任务 [%s] 执行成功，耗时 %v", name, duration)
	}
}

// AddTask 添加一个调度任务
func (s *sCronEngine) AddTask(ctx context.Context, taskId int64, name, invokeTarget, cronExpression string, concurrent bool) error {
	return s.addTaskInternal(ctx, taskId, name, invokeTarget, cronExpression, concurrent, 0)
}

// RemoveTask 移除一个调度任务
func (s *sCronEngine) RemoveTask(taskId int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entryName, ok := s.running[taskId]; ok {
		gcron.Remove(entryName)
		delete(s.running, taskId)
	}
}

// ---- 内置任务 ----

// cleanExpiredLogs 清理 30 天前的操作日志和登录日志
func cleanExpiredLogs(ctx context.Context) error {
	cutoff := time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")

	_, err := g.DB().Ctx(ctx).Raw("DELETE FROM shared.sys_log WHERE created_at < $1", cutoff).Exec()
	if err != nil {
		return fmt.Errorf("清理操作日志失败: %w", err)
	}

	_, err = g.DB().Ctx(ctx).Raw("DELETE FROM shared.sys_login_log WHERE created_at < $1", cutoff).Exec()
	if err != nil {
		return fmt.Errorf("清理登录日志失败: %w", err)
	}

	return nil
}

// refreshConfigCache 刷新操作日志模块配置缓存
func refreshConfigCache(ctx context.Context) error {
	return LogConfig().Refresh(ctx)
}
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/internal/service/cron_engine.go
git commit -m "feat: 添加定时任务执行引擎（gcron + 函数注册表）"
```

### Task 13: 后端 — Cron Service 集成引擎

**Files:**

- Modify: `apps/server/internal/service/cron.go:75-95` (Edit 方法)
- Modify: `apps/server/internal/service/cron.go:97-114` (Delete 方法)
- Modify: `apps/server/internal/service/cron.go:116-128` (SetStatus 方法)

- [ ] **Step 1: Edit 方法集成引擎**

在 `cron.go` Edit 方法中，更新成功后（第 86 行 `return err` 前），添加引擎同步逻辑：

```go
	if req.Id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE shared.sys_cron SET name=$1, group_name=$2, invoke_target=$3, cron_expression=$4, misfire_policy=$5, concurrent=$6, status=$7, sort=$8, remark=$9, updated_by=$10, updated_at=$11 WHERE id=$12 AND tenant_id=$13 AND deleted_at IS NULL`,
			req.Name, req.GroupName, req.InvokeTarget, req.CronExpression, req.MisfirePolicy, req.Concurrent, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		if err != nil {
			return err
		}
		// 同步更新引擎调度
		CronEngine().RemoveTask(req.Id)
		if req.Status == consts.StatusEnabled {
			_ = CronEngine().AddTask(ctx, req.Id, req.Name, req.InvokeTarget, req.CronExpression, req.Concurrent)
		}
		return nil
	}
```

新增记录后（第 93 行后），也需要同步：

```go
	if err != nil {
		return err
	}
	if req.Status == consts.StatusEnabled {
		_ = CronEngine().AddTask(ctx, id, req.Name, req.InvokeTarget, req.CronExpression, req.Concurrent)
	}
	return nil
```

- [ ] **Step 2: Delete 方法集成引擎**

在 `cron.go` Delete 方法的 for 循环内，DB 操作成功后添加：

```go
		CronEngine().RemoveTask(id)
```

- [ ] **Step 3: SetStatus 方法集成引擎**

在 `cron.go` SetStatus 方法中，DB 操作成功后添加引擎同步。需要先查询任务信息：

替换整个 SetStatus 方法为：

```go
// SetStatus 修改定时任务状态
func (s *sCron) SetStatus(ctx context.Context, id int64, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE shared.sys_cron SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		status, userId, now, id, tenantId,
	)
	if err != nil {
		return err
	}

	if status == consts.StatusEnabled {
		// 查询任务信息以注册调度
		var task struct {
			Name           string `json:"name"`
			InvokeTarget   string `json:"invoke_target"`
			CronExpression string `json:"cron_expression"`
			Concurrent     bool   `json:"concurrent"`
		}
		err = g.DB().Ctx(ctx).Raw(
			"SELECT name, invoke_target, cron_expression, concurrent FROM shared.sys_cron WHERE id = $1 AND tenant_id = $2",
			id, tenantId,
		).Scan(&task)
		if err == nil && task.Name != "" {
			_ = CronEngine().AddTask(ctx, id, task.Name, task.InvokeTarget, task.CronExpression, task.Concurrent)
		}
	} else {
		CronEngine().RemoveTask(id)
	}

	return nil
}
```

- [ ] **Step 4: Commit**

```bash
git add apps/server/internal/service/cron.go
git commit -m "feat: Cron service 集成定时任务引擎（Edit/Delete/SetStatus 联动）"
```

### Task 14: 后端 — 启动时加载定时任务引擎

**Files:**

- Modify: `apps/server/internal/cmd/cmd.go`

- [ ] **Step 1: 在 cmd.go 启动时调用 CronEngine().Start()**

在 `cmd.go` 中 `s.Run()` 之前（第 166 行前）添加：

```go
			// 启动定时任务引擎
			if err := service.CronEngine().Start(ctx); err != nil {
				g.Log().Warningf(ctx, "启动定时任务引擎失败: %v", err)
			}
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/internal/cmd/cmd.go
git commit -m "feat: 服务启动时加载定时任务引擎"
```

---

## Chunk 5: Dashboard 系统运营数据

### Task 15: 后端 — Dashboard API 定义

**Files:**

- Create: `apps/server/api/admin/v1/dashboard.go`

- [ ] **Step 1: 创建 API 定义**

```go
package v1

import "github.com/gogf/gf/v2/frame/g"

// DashboardStatsReq Dashboard 统计数据请求
type DashboardStatsReq struct {
	g.Meta `path:"/stats" method:"get" tags:"Dashboard" summary:"获取 Dashboard 统计数据"`
}

// DashboardStatsRes Dashboard 统计数据响应
type DashboardStatsRes struct {
	Overview   DashboardOverview   `json:"overview"`
	LoginTrend []DashboardTrend    `json:"loginTrend"`
	OperTrend  []DashboardTrend    `json:"operTrend"`
}

// DashboardOverview 概览统计
type DashboardOverview struct {
	TenantTotal     int `json:"tenantTotal"`
	UserTotal       int `json:"userTotal"`
	OnlineCount     int `json:"onlineCount"`
	TodayLoginCount int `json:"todayLoginCount"`
	TodayOperCount  int `json:"todayOperCount"`
}

// DashboardTrend 趋势数据
type DashboardTrend struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/api/admin/v1/dashboard.go
git commit -m "feat: 添加 Dashboard API 定义"
```

### Task 16: 后端 — Dashboard Service

**Files:**

- Create: `apps/server/internal/service/dashboard.go`

- [ ] **Step 1: 实现 Dashboard 业务逻辑**

```go
package service

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
)

type sDashboard struct{}

var dashboardService = &sDashboard{}

func Dashboard() *sDashboard {
	return dashboardService
}

// GetStats 获取 Dashboard 统计数据
func (s *sDashboard) GetStats(ctx context.Context) (*v1.DashboardStatsRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()
	today := time.Now().Format("2006-01-02")

	// 租户总数（查 public 表）
	tenantTotal, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM public.tenant WHERE status = 1",
	).Value()
	if err != nil {
		g.Log().Warningf(ctx, "查询租户总数失败: %v", err)
	}

	// 用户总数
	userTotal, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM shared.admin_user WHERE deleted_at IS NULL",
	).Value()
	if err != nil {
		g.Log().Warningf(ctx, "查询用户总数失败: %v", err)
	}

	// 在线用户数
	onlineCount := Online().OnlineCount(ctx, tenantId)

	// 今日登录数
	todayLoginCount, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM shared.sys_login_log WHERE created_at >= $1", today,
	).Value()
	if err != nil {
		g.Log().Warningf(ctx, "查询今日登录数失败: %v", err)
	}

	// 今日操作数
	todayOperCount, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM shared.sys_log WHERE created_at >= $1", today,
	).Value()
	if err != nil {
		g.Log().Warningf(ctx, "查询今日操作数失败: %v", err)
	}

	overview := v1.DashboardOverview{
		TenantTotal:     tenantTotal.Int(),
		UserTotal:       userTotal.Int(),
		OnlineCount:     onlineCount,
		TodayLoginCount: todayLoginCount.Int(),
		TodayOperCount:  todayOperCount.Int(),
	}

	// 近 7 天登录趋势
	loginTrend, _ := s.getTrend(ctx, "shared.sys_login_log")
	// 近 7 天操作趋势
	operTrend, _ := s.getTrend(ctx, "shared.sys_log")

	return &v1.DashboardStatsRes{
		Overview:   overview,
		LoginTrend: loginTrend,
		OperTrend:  operTrend,
	}, nil
}

func (s *sDashboard) getTrend(ctx context.Context, table string) ([]v1.DashboardTrend, error) {
	sevenDaysAgo := time.Now().AddDate(0, 0, -6).Format("2006-01-02")

	var result []v1.DashboardTrend
	err := g.DB().Ctx(ctx).Raw(
		"SELECT DATE(created_at) as date, COUNT(*) as count FROM "+table+" WHERE created_at >= $1 GROUP BY DATE(created_at) ORDER BY date ASC",
		sevenDaysAgo,
	).Scan(&result)
	if err != nil {
		return []v1.DashboardTrend{}, err
	}
	if result == nil {
		result = []v1.DashboardTrend{}
	}
	return result, nil
}
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/internal/service/dashboard.go
git commit -m "feat: 添加 Dashboard service 统计查询"
```

### Task 17: 后端 — Dashboard Controller 和路由

**Files:**

- Create: `apps/server/internal/controller/admin/dashboard.go`
- Modify: `apps/server/internal/cmd/cmd.go`

- [ ] **Step 1: 创建 Controller**

```go
package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var Dashboard = cDashboard{}

type cDashboard struct{}

// GetStats 获取 Dashboard 统计数据
func (c *cDashboard) GetStats(ctx context.Context, req *v1.DashboardStatsReq) (res *v1.DashboardStatsRes, err error) {
	return service.Dashboard().GetStats(ctx)
}
```

- [ ] **Step 2: 在 cmd.go 添加 Dashboard 路由**

在 `cmd.go` 中在线用户路由组之前（第 158 行前），添加：

```go
					// Dashboard
					group.Group("/dashboard", func(group *ghttp.RouterGroup) {
						group.Bind(admin.Dashboard.GetStats)
					})
```

- [ ] **Step 3: Commit**

```bash
git add apps/server/internal/controller/admin/dashboard.go apps/server/internal/cmd/cmd.go
git commit -m "feat: 添加 Dashboard controller 和路由"
```

### Task 18: 前端 — Dashboard API 和页面改造

**Files:**

- Create: `apps/web-antd/src/api/system/dashboard.ts`
- Modify: `apps/web-antd/src/views/dashboard/analytics/index.vue`

- [ ] **Step 1: 创建前端 Dashboard API**

```typescript
import { requestClient } from "#/api/request";

export namespace DashboardApi {
  export interface Overview {
    tenantTotal: number;
    userTotal: number;
    onlineCount: number;
    todayLoginCount: number;
    todayOperCount: number;
  }
  export interface Trend {
    date: string;
    count: number;
  }
  export interface StatsResult {
    overview: Overview;
    loginTrend: Trend[];
    operTrend: Trend[];
  }
}

/** 获取 Dashboard 统计数据 */
export async function getDashboardStatsApi() {
  return requestClient.get<DashboardApi.StatsResult>("/admin/dashboard/stats");
}
```

- [ ] **Step 2: 改造 Dashboard 分析页**

完整替换 `apps/web-antd/src/views/dashboard/analytics/index.vue`：

```vue
<script lang="ts" setup>
import type { AnalysisOverviewItem } from "@vben/common-ui";
import type { EchartsUIType } from "@vben/plugins/echarts";

import { computed, onMounted, ref } from "vue";

import { AnalysisOverview } from "@vben/common-ui";
import { SvgBellIcon, SvgCakeIcon, SvgCardIcon, SvgDownloadIcon } from "@vben/icons";
import { EchartsUI, useEcharts } from "@vben/plugins/echarts";

import { getDashboardStatsApi, type DashboardApi } from "#/api/system/dashboard";

defineOptions({ name: "DashboardAnalytics" });

const stats = ref<DashboardApi.StatsResult>();
const loginChartRef = ref<EchartsUIType>();
const operChartRef = ref<EchartsUIType>();
const { renderEcharts: renderLoginChart } = useEcharts(loginChartRef);
const { renderEcharts: renderOperChart } = useEcharts(operChartRef);

const overviewItems = computed<AnalysisOverviewItem[]>(() => {
  const o = stats.value?.overview;
  return [
    {
      icon: SvgCardIcon,
      title: "租户数",
      totalTitle: "总租户数",
      totalValue: o?.tenantTotal ?? 0,
      value: o?.tenantTotal ?? 0,
    },
    {
      icon: SvgCakeIcon,
      title: "用户数",
      totalTitle: "总用户数",
      totalValue: o?.userTotal ?? 0,
      value: o?.userTotal ?? 0,
    },
    {
      icon: SvgDownloadIcon,
      title: "在线人数",
      totalTitle: "当前在线",
      totalValue: o?.onlineCount ?? 0,
      value: o?.onlineCount ?? 0,
    },
    {
      icon: SvgBellIcon,
      title: "今日登录",
      totalTitle: "今日登录数",
      totalValue: o?.todayLoginCount ?? 0,
      value: o?.todayLoginCount ?? 0,
    },
    {
      icon: SvgBellIcon,
      title: "今日操作",
      totalTitle: "今日操作数",
      totalValue: o?.todayOperCount ?? 0,
      value: o?.todayOperCount ?? 0,
    },
  ];
});

function renderTrendChart(
  renderFn: typeof renderLoginChart,
  data: DashboardApi.Trend[],
  color: string,
  title: string,
) {
  renderFn({
    grid: { bottom: 0, containLabel: true, left: "1%", right: "1%", top: "10%" },
    title: { text: title, left: "center", textStyle: { fontSize: 14 } },
    tooltip: { trigger: "axis" },
    xAxis: {
      type: "category",
      boundaryGap: false,
      data: data.map((d) => d.date),
      axisTick: { show: false },
    },
    yAxis: { type: "value", splitNumber: 4 },
    series: [
      {
        type: "line",
        smooth: true,
        areaStyle: {},
        data: data.map((d) => d.count),
        itemStyle: { color },
      },
    ],
  });
}

onMounted(async () => {
  const data = await getDashboardStatsApi();
  stats.value = data;
  renderTrendChart(renderLoginChart, data.loginTrend, "#5ab1ef", "近 7 天登录趋势");
  renderTrendChart(renderOperChart, data.operTrend, "#019680", "近 7 天操作趋势");
});
</script>

<template>
  <div class="p-5">
    <AnalysisOverview :items="overviewItems" />
    <div class="mt-5 w-full md:flex">
      <div class="md:mr-4 md:w-1/2">
        <div class="rounded-lg bg-white p-4 shadow-sm dark:bg-gray-800">
          <EchartsUI ref="loginChartRef" height="350px" />
        </div>
      </div>
      <div class="mt-5 md:mt-0 md:w-1/2">
        <div class="rounded-lg bg-white p-4 shadow-sm dark:bg-gray-800">
          <EchartsUI ref="operChartRef" height="350px" />
        </div>
      </div>
    </div>
  </div>
</template>
```

- [ ] **Step 3: 删除不再使用的 demo 图表组件**

删除以下文件（已被 Dashboard 新实现替代）：

- `apps/web-antd/src/views/dashboard/analytics/analytics-trends.vue`
- `apps/web-antd/src/views/dashboard/analytics/analytics-visits.vue`
- `apps/web-antd/src/views/dashboard/analytics/analytics-visits-data.vue`
- `apps/web-antd/src/views/dashboard/analytics/analytics-visits-sales.vue`
- `apps/web-antd/src/views/dashboard/analytics/analytics-visits-source.vue`

运行：

```bash
rm apps/web-antd/src/views/dashboard/analytics/analytics-trends.vue
rm apps/web-antd/src/views/dashboard/analytics/analytics-visits.vue
rm apps/web-antd/src/views/dashboard/analytics/analytics-visits-data.vue
rm apps/web-antd/src/views/dashboard/analytics/analytics-visits-sales.vue
rm apps/web-antd/src/views/dashboard/analytics/analytics-visits-source.vue
```

- [ ] **Step 4: Commit**

```bash
git add apps/web-antd/src/api/system/dashboard.ts apps/web-antd/src/views/dashboard/analytics/
git commit -m "feat: Dashboard 对接真实数据，展示系统运营统计"
```

---

## Chunk 6: 初始化数据和最终验证

### Task 19: 初始化 — 操作日志配置和内置定时任务

**Files:**

- Create: `apps/server/resource/migrations/000007_init_sys_config_and_cron.sql`

- [ ] **Step 1: 创建初始化 SQL**

```sql
-- 操作日志模块配置
INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, created_at)
VALUES (
  10001, 'default', 'system', '日志记录模块', 'sys.log.module',
  'user,role,menu,dept,post,dict-type,dict-data,config,cron,notice,attachment,online',
  'text', 1, 100, '配置哪些模块需要记录操作日志，逗号分隔', 1, NOW()
) ON CONFLICT DO NOTHING;

-- 内置定时任务
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, status, sort, created_by, created_at)
VALUES
  (10001, 'default', '清理过期日志', 'system', 'cleanExpiredLogs', '0 2 * * *', 2, 1, 1, NOW()),
  (10002, 'default', '刷新配置缓存', 'system', 'refreshConfigCache', '0 */5 * * *', 2, 2, 1, NOW())
ON CONFLICT DO NOTHING;
```

- [ ] **Step 2: Commit**

```bash
git add apps/server/resource/migrations/000007_init_sys_config_and_cron.sql
git commit -m "feat: 添加操作日志配置和内置定时任务初始化 SQL"
```

### Task 20: 验证 — 编译检查

- [ ] **Step 1: 后端编译检查**

```bash
cd apps/server && go build ./...
```

Expected: 编译成功，无错误。

- [ ] **Step 2: 前端类型检查**

```bash
pnpm check:type
```

Expected: 无类型错误。

- [ ] **Step 3: 修复编译/类型错误（如有）**

根据错误信息修复，然后重新运行检查。

- [ ] **Step 4: Final commit（如有修复）**

```bash
git add -A
git commit -m "fix: 修复编译和类型检查错误"
```
