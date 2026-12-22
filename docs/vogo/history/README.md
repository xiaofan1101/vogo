# 历史记录

某个时间点的评审、计划、验证和验收记录，内容不再随代码更新；功能现状看 [features](../features)，开发规范看 [development](../development)。文件名以记录日期开头，按时间排列。新记录沿用 `日期-主题-类型.md`，类型用 `review`（审查）、`plan`（计划）、`fixes`（整改）、`cleanup`（清理）、`acceptance`（验收）或 `validation`（验证）。

## 2026-05-17 SaaS 架构审查

- [SaaS 架构审查](2026-05-17-saas-architecture-review.md)：当时的审查结论、风险和功能完成度，附 2026-05-17、2026-08-30 两次实现进度
- [SaaS 实现文档与开发需求](2026-05-17-saas-implementation-plan.md)：把审查结论拆成 P0–P3 的开发需求清单

## 2026-09-03 至 09-09 上线前清理与规则审查

- [单行查询空结果处理修复](2026-09-03-empty-result-fixes.md)：空结果被当成失败的问题和全仓排查
- [上线前兼容逻辑清理](2026-09-04-prelaunch-compatibility-cleanup.md)：删掉未发布过的旧接口、旧字段和启动回填
- [代理规则与工作流审查](2026-09-06-agent-rules-review.md)：规则入口、技能、Lefthook 和 CI 工作流的审查与验证
- [项目当前契约清理](2026-09-09-current-contract-cleanup.md)：全仓只保留当前接口、数据和配置契约

## 2026-08-30 至 09-17 功能验收

- [P0–P2 功能补齐验收记录](2026-08-30-p0-p2-acceptance.md)
- [已删除数据验收记录](2026-09-06-deleted-data-acceptance.md)：含当天的页面布局调整
- [业务列表筛选验证记录](2026-09-07-list-filter-validation.md)
- [字段权限原型检查](2026-09-07-field-permission-prototype-acceptance.md) 和 [角色权限扩展原型检查](2026-09-07-role-permission-prototype-acceptance.md)：截图在 [screenshots/permission-prototype](screenshots/permission-prototype)
- [角色权限正式应用验收](2026-09-08-role-permission-acceptance.md)：截图在 [screenshots/role-permission-acceptance](screenshots/role-permission-acceptance)
- [字段权限业务资源导航验收](2026-09-08-field-resource-navigation-acceptance.md)：模块分组和资源名称统一，截图在同一目录
- [登录后补充验收](2026-09-08-live-acceptance.md)：API 管理、通知中心、流程中心验收的汇总
- [API 管理验收记录](2026-09-08-api-management-acceptance.md)
- [通知中心验收记录](2026-09-08-notification-center-acceptance.md)
- [流程中心验收记录](2026-09-08-flow-center-acceptance.md)
- [通知与流程列表布局验收](2026-09-08-list-layout-acceptance.md)：截图和布局测量在 [screenshots/list-layout](screenshots/list-layout)
- [后台企业身份源验证记录](2026-09-08-identity-source-validation.md)
- [会员登录验证记录](2026-09-09-member-login-validation.md)
- [多身份源组织与员工归属验证记录](2026-09-09-directory-organizations-validation.md)
- [部门人员与后台账号验证记录](2026-09-10-personnel-validation.md)
- [监控大盘还原验收](2026-09-17-monitor-overview-acceptance.md)

## 2026-09-27 整体架构审查

- [整体架构与 Server 实现审查](2026-09-27-architecture-review.md)：F01–F14 问题和整改进度
- [四项优先整改交付说明](2026-09-27-architecture-priority-fixes.md)：F01–F04 的实现和验证
- [后台页面拆分验证记录](2026-09-27-admin-page-split-validation.md)：会员列表、Agent 配置、配置中心
- [产品 CI 验收记录](2026-09-27-product-ci-acceptance.md)
- [服务包拆分验收记录](2026-09-28-service-package-acceptance.md)：F08 拆分 `internal/service` 根包
- [运行可靠性与容量验收](2026-09-29-runtime-reliability-validation.md)：进程中断演练和身份源同步容量演练

## 2026-12-08 重构验证

- [`service/system` 拆包验证记录](2026-12-08-service-system-split-validation.md)
