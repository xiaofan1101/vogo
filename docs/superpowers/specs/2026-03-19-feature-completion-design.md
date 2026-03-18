# Vogo 功能完善设计文档

> 日期：2026-03-19
> 范围：在线用户管理、操作日志自动采集、定时任务执行引擎、通知公告前端、Dashboard 数据对接

---

## 一、在线用户管理（Redis Token 存储方案）

### 数据结构

- Redis Key：`online:{tenantId}:{userId}`
- TTL：与 AccessToken 过期时间一致（默认 7200s）
- Value（JSON）：

```json
{
  "userId": 1,
  "username": "admin",
  "realName": "管理员",
  "ip": "192.168.1.1",
  "userAgent": "Mozilla/5.0...",
  "loginTime": "2026-03-19 10:00:00"
}
```

### 改动文件

| 文件 | 改动 |
|------|------|
| `service/online.go` | 重写：SaveSession / List（SCAN） / Kick（DEL） / RemoveSession |
| `service/auth.go` | Login 成功后调用 SaveSession，Logout 调用 RemoveSession |
| `middleware/auth.go` | Token 解析后校验 Redis 中是否存在会话 key，不存在则拒绝 |

### 逻辑流程

1. **登录**：生成 Token → 将会话信息写入 Redis（key=`online:{tenantId}:{userId}`，TTL=accessExpire）
2. **请求认证**：解析 Token → 检查 Redis key 是否存在 → 不存在则返回 10001（未登录）
3. **查询在线用户**：SCAN `online:{tenantId}:*` → 批量 GET → 返回列表
4. **踢出用户**：DEL `online:{tenantId}:{targetUserId}`
5. **登出**：DEL `online:{tenantId}:{userId}`

---

## 二、操作日志自动采集

### 配置

- 系统配置 key：`sys.log.module`
- 默认值：`user,role,menu,dept,post,dict-type,dict-data,config,cron,notice,attachment,online`
- 运行时缓存到内存，配置变更时刷新

### 表结构变更

- 表名：`sys_oper_log` → `sys_log`
- 字段重命名：`req_body` → `request_body`，`resp_body` → `response_body`

需要数据库迁移脚本：
```sql
ALTER TABLE shared.sys_oper_log RENAME TO sys_log;
ALTER TABLE shared.sys_log RENAME COLUMN req_body TO request_body;
ALTER TABLE shared.sys_log RENAME COLUMN resp_body TO response_body;
```

### 新增中间件

`middleware/oper_log.go`：

```
1. r.Middleware.Next() — 先执行业务逻辑
2. 提取 URL 中的模块名（/admin/{module}/xxx）
3. 查内存缓存，判断该模块是否开启日志
4. 开启则 goroutine 异步写入 sys_log 表：
   - title: 根据 URL 后缀推断（edit=创建/更新, delete=删除, status=状态变更, list=查询, clean=清空）
   - method: HTTP 方法
   - url: 请求路径
   - ip: 客户端 IP
   - user_agent: User-Agent
   - request_body: 请求体（POST 时记录，password 字段脱敏为 ***）
   - response_body: 响应体
   - status: 响应 code（0=成功，其他=失败）
   - duration: 请求耗时（毫秒）
   - user_id, username: 从 context 获取
```

### 现有代码同步修改

- `service/oper_log.go`：表名 `sys_oper_log` → `sys_log`，字段名同步更新
- `api/admin/v1/oper_log.go`：`ReqBody`/`RespBody` → `RequestBody`/`ResponseBody`
- 前端 `api/system/oper-log.ts`：字段名同步更新
- 前端 `views/system/oper-log/index.vue`：字段名同步更新

---

## 三、定时任务执行引擎

### 架构

新增 `service/cron_engine.go`：

```
CronEngine
├── registry: map[string]CronFunc          — 函数注册表
├── running:  map[int64]string             — 运行中的 gcron entry name
├── Register(name, fn)                     — 注册任务函数
├── Start(ctx)                             — 启动时从 DB 加载已启用任务
├── AddTask(ctx, cronItem)                 — 添加单个调度任务
├── RemoveTask(taskId)                     — 移除调度任务
├── Reload(ctx)                            — 重新加载所有任务
└── 内置任务：cleanExpiredLogs, refreshConfigCache
```

### 任务函数签名

```go
type CronFunc func(ctx context.Context) error
```

### 生命周期

| 事件 | 动作 |
|------|------|
| 服务启动 | `cmd.go` 调用 `CronEngine().Start(ctx)`，加载所有启用任务注册到 gcron |
| SetStatus 启用 | 调用 `AddTask()` 添加调度 |
| SetStatus 禁用 | 调用 `RemoveTask()` 移除调度 |
| Edit 保存 | 如果任务启用中，先 RemoveTask 再 AddTask |
| Delete 删除 | 调用 `RemoveTask()` |

### 字段说明

| 字段 | 用途 |
|------|------|
| `invoke_target` | 注册表中的函数名，如 `cleanExpiredLogs` |
| `cron_expression` | cron 表达式，传给 gcron |
| `misfire_policy` | 1=立即补执行一次 2=放弃（启动时判断） |
| `concurrent` | false 时用 mutex 防止同一任务并发执行 |

### 内置任务

- `cleanExpiredLogs`：清理 30 天前的 `sys_log` 和 `sys_login_log` 记录
- `refreshConfigCache`：刷新操作日志模块配置缓存

---

## 四、通知公告前端页面

### 文件结构

```
apps/web-antd/src/views/system/notice/
├── index.vue    — 列表页
└── edit.vue     — 编辑弹窗
```

### 列表页

| 列 | 字段 | 组件 |
|----|------|------|
| 标题 | `title` | 文本 |
| 类型 | `type` | Tag（1=通知 蓝色，2=公告 绿色） |
| 状态 | `status` | Switch 切换 |
| 排序 | `sort` | 数字 |
| 创建时间 | `createdAt` | 时间 |
| 操作 | — | 编辑、删除 |

搜索条件：标题（模糊）、类型（下拉）、状态（下拉）

### 编辑弹窗

字段：标题（必填）、类型（select）、内容（textarea）、排序（inputNumber）、备注（textarea）

### 路由

`router/routes/modules/system.ts` 中添加：

```typescript
{
  name: "Notice",
  path: "/notice",
  component: () => import("#/views/system/notice/index.vue"),
  meta: { icon: "lucide:bell", title: "通知公告" },
}
```

### API

使用已有的 `api/system/notice.ts`，无需修改。

---

## 五、Dashboard 系统运营数据

### 后端新增

**API**：`GET /admin/dashboard/stats`

**响应结构**：

```json
{
  "overview": {
    "tenantTotal": 5,
    "userTotal": 128,
    "onlineCount": 12,
    "todayLoginCount": 45,
    "todayOperCount": 230
  },
  "loginTrend": [
    { "date": "2026-03-13", "count": 32 }
  ],
  "operTrend": [
    { "date": "2026-03-13", "count": 180 }
  ]
}
```

**数据来源**：

| 指标 | 查询 |
|------|------|
| `tenantTotal` | `SELECT COUNT(*) FROM public.tenant WHERE status = 1` |
| `userTotal` | `SELECT COUNT(*) FROM admin_user WHERE deleted_at IS NULL` |
| `onlineCount` | Redis SCAN `online:{tenantId}:*` 计数 |
| `todayLoginCount` | `SELECT COUNT(*) FROM sys_login_log WHERE created_at >= today` |
| `todayOperCount` | `SELECT COUNT(*) FROM sys_log WHERE created_at >= today` |
| `loginTrend` | `sys_login_log GROUP BY DATE(created_at)` 近 7 天 |
| `operTrend` | `sys_log GROUP BY DATE(created_at)` 近 7 天 |

### 新增文件

- `api/admin/v1/dashboard.go` — API 定义
- `internal/controller/admin/dashboard.go` — 控制器
- `internal/service/dashboard.go` — 业务逻辑
- `apps/web-antd/src/api/system/dashboard.ts` — 前端 API

### 前端改动

修改 `views/dashboard/analytics/index.vue`：
- 概览卡片 5 个：租户数、用户总数、在线人数、今日登录、今日操作
- 趋势图：登录趋势 + 操作趋势折线图（近 7 天）
- 移除演示用的销售额、来源分布等无关图表

### 路由

在 `cmd.go` 中添加 `/admin/dashboard` 路由组。
