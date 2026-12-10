# P0–P2 功能补齐验收记录

当时的验收过程，不再随代码更新；设计和交付状态见 [对标 XYGo 的 P0–P2 功能补齐](../design/2026-08-30-p0-p2-gap-completion.md)。

## 浏览器验收中修复的边界缺陷

1. 监控大盘在没有主机历史样本时，GoFrame `Scan` 返回 `sql.ErrNoRows`，页面曾错误显示系统异常；现已将“暂无最新样本”规范化为正常空态，并增加回归测试。
2. 业务队列在没有失败任务时，读取“最近失败摘要”返回 `sql.ErrNoRows`，页面曾错误显示系统异常；现已复用可选行扫描规则，并增加代码契约回归测试。
3. Portal 开发代理原指向错误端口 `8000`；已与当前后端默认端口 `8888` 对齐。

## 自动化与构建验证

已通过：

```bash
cd apps/server
go test ./...

cd ../..
pnpm check:type
pnpm exec vitest run --dom apps/web-antd-vogo/src
pnpm --filter @vben/web-antd-vogo build
pnpm --filter @vben/portal build
git diff --check
```

P0-P2 管理端目标测试共 34 个测试文件、125 个测试，全部通过。仓库级 `pnpm test:unit` 共 104 个测试文件，其中 103 个通过；既有 `packages/@core/ui-kit/form-ui/__tests__/form-integration.test.ts` 有 2 个失败，单独复跑后仍有“blur 触发必填校验”1 个失败。该文件不在本轮改动范围，未顺手修改；全量输出另有受限网络下 Iconify `ENOTFOUND` 警告。构建环境 Node.js 为 `22.16.0`，低于仓库声明的 `^22.18.0 || ^24.12.0`，类型检查和管理端/Portal 构建仍通过；管理端主包仍有大于 2 MB 的既有分包警告。

本地 PostgreSQL 已核对：`public.monitor_host_sample` 存在、旧 `shared.monitor_host_sample` 不存在、全局采样表未启用 RLS；`sys_export_task` 已不存在 `file_data` 且包含 `attachment_id`；`public/shared` 外键数量为 0；CMS 页面/区块和导出任务/附件的当前孤儿数均为 0。集成测试入口 `TestDatabaseMaintenanceOrphanScanPostgres` 因未配置隔离测试库环境变量 `VOGO_PG_INTEGRATION_DSN` 未执行，改用上述只读 SQL 对当前本地库完成等价关系核验。

## 真实页面验收

- 使用当前源码后端和本地 PostgreSQL/Redis 登录管理端，逐页检查 18 个关键路由：监控大盘、请求分析、服务监控、告警规则/事件、会员列表/分组/菜单/资金/签到/通知、角色字段矩阵、导出任务、业务队列、短信模板/变量/日志、CMS 文档中心。
- 18 个页面均未出现系统错误、登录回跳、空白根节点或浏览器控制台错误；空数据页面显示正常空态。
- 角色编辑弹窗已确认字段权限矩阵按资源展示 `隐藏/只读/可编辑`。
- Portal 已确认文档搜索、空态和会员登录/注册入口正常；390px 窄屏无横向溢出。
- 本轮新增 CMS 页面管理后再次启动开发版进行浏览器核验，但现有浏览器 Token 已过期，受保护路由停在登录页；未输入或读取密码，因此新增页面的当前态交互式截图未复验。其 API 类型、路由、国际化、目标单测、类型检查和生产构建均已通过。
