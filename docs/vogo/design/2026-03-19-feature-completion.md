# Vogo 功能完善设计文档

> 日期：2026-03-19
> 范围：在线用户管理、操作日志自动采集、定时任务执行引擎、Dashboard 数据对接

## 前提与约束

- **单实例部署**：当前项目为单实例部署，定时任务引擎不做分布式锁处理
- **会话策略**：由 `auth.singleSessionOnly` 明确选择单会话或多会话，安全撤销以数据库会话版本为准
- **数据范围**：Dashboard 展示当前租户数据，`tenantTotal` 除外（查 public 表）

## 实施顺序

模块间存在依赖，按以下顺序实施：

1. **模块二：操作日志**（表迁移 + 中间件 + 配置缓存）
2. **模块一：在线用户管理**（Redis 会话存储）
3. **模块三：定时任务引擎**（依赖模块二的 `sys_log` 表名和配置缓存）
4. **模块四：Dashboard**（依赖模块一的 Redis 在线计数）

> 注：通知公告前端页面经核实已完整实现（views/notice/index.vue + edit.vue + 路由 + API），无需额外开发。

---

## 一、在线用户管理（Redis Token 存储方案）

### 数据结构

- Redis Key：`online:{tenantId}:{userId}:{sessionId}`
- TTL：与 AccessToken 过期时间一致（默认 7200s）
- Value（JSON）：

```json
{
  "userId": 1,
  "sessionId": "01J...",
  "username": "admin",
  "realName": "管理员",
  "ip": "192.168.1.1",
  "userAgent": "Mozilla/5.0...",
  "loginTime": "2026-03-19 10:00:00"
}
```

### 单会话策略

单会话模式在写入新会话前删除该用户全部 session key；多会话模式保留各自带 `sessionId` 的 key。Token 必须命中自己的 session key，并同时通过数据库权威会话版本校验。

### 改动文件

| 文件                     | 改动                                                           |
| ------------------------ | -------------------------------------------------------------- |
| `service/online.go`      | 重写：SaveSession / List（SCAN） / Kick（DEL） / RemoveSession |
| `service/auth.go`        | Login 成功后调用 SaveSession，Logout 调用 RemoveSession        |
| `middleware/auth.go`     | Token 解析后校验 Redis 中是否存在会话 key，不存在则拒绝        |
| `api/admin/monitor/online.go` | OnlineItem 增加 `userAgent` 字段                               |

### 逻辑流程

1. **登录**：生成带 `sessionId` 的 Token → 按策略清理旧 key → 写入 `online:{tenantId}:{userId}:{sessionId}`。
2. **请求认证**：解析 Token → 检查精确 session key 与数据库会话版本 → 任一不匹配即拒绝。
3. **查询在线用户**：SCAN `online:{tenantId}:*:*` → 批量 GET → 返回列表。
4. **踢出用户**：先递增数据库会话版本，再清理该用户全部 session key。
5. **登出**：只允许当前有效会话递增权威版本；过期会话只能清理自己的 key。

---

## 二、操作日志自动采集

### 配置

- 系统配置 key：`sys.log.module`
- 默认值：`user,role,menu,dept,post,dict-type,dict-data,config,cron,notice,attachment,online`
- 运行时缓存到内存，配置变更时通过 `refreshConfigCache` 刷新

### 表结构变更

- 表名：`sys_oper_log` → `sys_log`
- 字段重命名：`req_body` → `request_body`，`resp_body` → `response_body`

数据库迁移脚本（放在 `apps/server/resource/migrations/`）：

```sql
ALTER TABLE shared.sys_oper_log RENAME TO sys_log;
ALTER TABLE shared.sys_log RENAME COLUMN req_body TO request_body;
ALTER TABLE shared.sys_log RENAME COLUMN resp_body TO response_body;
```

### 新增中间件

`middleware/oper_log.go`：

```
1. 记录开始时间
2. r.Middleware.Next() — 执行业务逻辑
3. 提取 URL 中的模块名（/admin/{module}/xxx）
4. 查内存缓存，判断该模块是否开启日志
5. 开启则 goroutine 异步写入 sys_log 表
```

#### URL 后缀 → 操作名映射表

| URL 后缀  | title                     |
| --------- | ------------------------- |
| `/list`   | 查询列表                  |
| `/edit`   | 新增/编辑                 |
| `/delete` | 删除                      |
| `/status` | 状态变更                  |
| `/clean`  | 清空                      |
| `/upload` | 上传                      |
| `/kick`   | 踢出用户                  |
| `/login`  | 登录                      |
| `/logout` | 登出                      |
| 其他      | 取 URL 最后一段作为 title |

#### 字段采集规则

| 字段            | 规则                                                                    |
| --------------- | ----------------------------------------------------------------------- |
| `request_body`  | 仅 POST 请求记录；包含 `password`/`secret`/`token` 的字段值替换为 `***` |
| `response_body` | 截断至 4KB，超过部分丢弃；GET+list 操作不记录响应体（数据量大且价值低） |
| `status`        | 响应 code=0 为成功(1)，其他为失败(2)                                    |
| `duration`      | 毫秒，业务处理前后时间差                                                |

### 现有代码同步修改

| 文件                                   | 改动                                                                                          |
| -------------------------------------- | --------------------------------------------------------------------------------------------- |
| `service/oper_log.go`                  | 表名 `sys_oper_log` → `sys_log`，字段 `req_body`/`resp_body` → `request_body`/`response_body` |
| `api/admin/monitor/oper_log.go`             | 结构体字段 `ReqBody`/`RespBody` → `RequestBody`/`ResponseBody`，JSON tag 同步                 |
| 前端 `api/system/oper-log.ts`          | Item 接口字段名更新                                                                           |
| 前端 `views/system/oper-log/index.vue` | 表格列 dataIndex 更新                                                                         |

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

### 错误处理与执行记录

每次任务执行时：

1. 使用 `defer recover()` 捕获 panic，防止单个任务崩溃影响整个调度器
2. 记录执行日志到 GoFrame logger（`g.Log().Infof` / `g.Log().Errorf`），包含：任务名、耗时、成功/失败、错误信息
3. `concurrent=false` 时，使用 `sync.Mutex` 防止同一任务并发执行，若上次未完成则跳过本次

### 生命周期

| 事件           | 动作                                                                  |
| -------------- | --------------------------------------------------------------------- |
| 服务启动       | `internal/cmd/boot.go` 调用 `CronEngine().Start(ctx)`，加载所有启用任务注册到 gcron |
| SetStatus 启用 | 调用 `AddTask()` 添加调度                                             |
| SetStatus 禁用 | 调用 `RemoveTask()` 移除调度                                          |
| Edit 保存      | 如果任务启用中，先 RemoveTask 再 AddTask                              |
| Delete 删除    | 调用 `RemoveTask()`                                                   |

### 字段说明

| 字段              | 用途                                    |
| ----------------- | --------------------------------------- |
| `invoke_target`   | 注册表中的函数名，如 `cleanExpiredLogs` |
| `cron_expression` | cron 表达式，传给 gcron                 |
| `misfire_policy`  | 1=立即补执行一次 2=放弃（启动时判断）   |
| `concurrent`      | false 时用 mutex 防止同一任务并发执行   |

### 内置任务

| 函数名               | 功能                                        | 需要 sys_cron 表记录  |
| -------------------- | ------------------------------------------- | --------------------- |
| `cleanExpiredLogs`   | 清理 30 天前的 `sys_log` 和 `sys_login_log` | 是，需初始化 SQL 插入 |
| `refreshConfigCache` | 刷新操作日志模块配置缓存                    | 是，需初始化 SQL 插入 |

初始化 SQL（插入到 `sys_cron` 表，前端可见可管理）：

```sql
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, status, sort)
VALUES
  (1, 'default', '清理过期日志', 'system', 'cleanExpiredLogs', '0 2 * * *', 2, 1),
  (2, 'default', '刷新配置缓存', 'system', 'refreshConfigCache', '0 */5 * * *', 2, 2);
```

> 默认 status=2（禁用），管理员可在前端手动启用。

---

## 四、Dashboard 系统运营数据

### 后端新增

**API**：`GET /admin/dashboard/stats`（经过 AdminAuth + TenantResolver 中间件）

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
  "loginTrend": [{ "date": "2026-03-13", "count": 32 }],
  "operTrend": [{ "date": "2026-03-13", "count": 180 }]
}
```

**数据来源**：

| 指标              | 查询                                                                  |
| ----------------- | --------------------------------------------------------------------- |
| `tenantTotal`     | `SELECT COUNT(*) FROM public.tenant WHERE status = 1`                 |
| `userTotal`       | `SELECT COUNT(*) FROM shared.admin_user WHERE deleted_at IS NULL`     |
| `onlineCount`     | Redis SCAN `online:{tenantId}:*` 计数（当前租户）                     |
| `todayLoginCount` | `SELECT COUNT(*) FROM shared.sys_login_log WHERE created_at >= today` |
| `todayOperCount`  | `SELECT COUNT(*) FROM shared.sys_log WHERE created_at >= today`       |
| `loginTrend`      | `shared.sys_login_log GROUP BY DATE(created_at)` 近 7 天              |
| `operTrend`       | `shared.sys_log GROUP BY DATE(created_at)` 近 7 天                    |

### 新增文件

- `api/admin/dashboard/dashboard.go` — API 定义（DashboardStatsReq/Res）
- `internal/controller/admin/dashboard/dashboard.go` — 控制器（var Dashboard = cDashboard{}）
- `internal/service/dashboard/dashboard.go` — 业务逻辑
- `apps/web-antd-vogo/src/api/system/dashboard.ts` — 前端 API

### 前端改动

修改 `views/dashboard/analytics/index.vue`：

- 概览卡片 5 个：租户数、用户总数、在线人数、今日登录、今日操作
- 趋势图：登录趋势 + 操作趋势折线图（近 7 天）
- 移除演示用的销售额、来源分布等无关图表

### 路由

在 `internal/router/admin/dashboard.go` 中添加 `/admin/dashboard` 路由组，在已认证的路由组内。
