# 设计方案

功能和重构的设计、取舍和决定。文件名以设计日期开头，按时间排列；新方案沿用 `日期-主题.md`，写完登记到下表。方案里的执行步骤不作为当前流程，采用前先核对代码现状；功能现状看 [features](../features)，一次性的清理、修复和验收记录看 [history](../history)。

「现在」一列是 2026-12-10 按代码和提交记录核对的结果；文中自己写的状态是写方案时的情况，两者不一致时以这一列为准。

| 日期       | 设计                                                                                    | 现在                                                                                                                                         |
| ---------- | --------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| 2026-03-19 | [功能完善：在线用户、操作日志、定时任务、Dashboard](2026-03-19-feature-completion.md)   | 已实现；其中单实例定时任务已被 [定时任务持久调度](../features/system/cron-scheduler.md) 取代                                                 |
| 2026-03-19 | [租户管理](2026-03-19-tenant-management.md)                                             | 已实现；现行架构见 [SaaS 架构](../features/tenant/saas-architecture.md)                                                                      |
| 2026-05-17 | [租户会员、CMS、官网与系统监控运维](2026-05-17-tenant-unified-member-cms-portal-ops.md) | 已实现                                                                                                                                       |
| 2026-08-30 | [对标 XYGo 的 P0–P2 功能补齐](2026-08-30-p0-p2-gap-completion.md)                       | 已实现并验证                                                                                                                                 |
| 2026-09-06 | [已删除数据查询、恢复与永久删除](2026-09-06-deleted-data-lifecycle.md)                  | 已实现；文中的页面数和资源类型数是当时的统计                                                                                                 |
| 2026-09-08 | [字段权限与角色权限工作区](2026-09-08-field-permissions/README.md)                      | 已接入主应用，现状见 [角色权限](../features/security/role-permissions.md)；HTML 原型保留为设计快照                                           |
| 2026-09-08 | [会员登录：第三方授权、扫码与短信验证码](2026-09-08-member-social-login.md)             | 核心已实现，真实供应商联调和部分增强项未完成；现状见 [会员登录实现与接入](../features/member/member-login.md)                                |
| 2026-09-09 | [多身份源组织与员工归属](2026-09-09-directory-organizations.md)                         | 已实现；现状见 [部门人员与后台账号](../features/organization/personnel.md) 和 [后台企业身份源](../features/organization/identity-sources.md) |
| 2026-10-22 | [官网模板与官网设置](2026-10-22-portal-site-templates.md)                               | 已实现                                                                                                                                       |
| 2026-10-29 | [平台与租户可修改信息的边界](2026-10-29-tenant-customization-boundaries.md)             | 文中写「未实施」；P1、P2 已在 2026-10-29 当天按文末决定实施（品牌设置、系统名称、维护模式拆分等提交），P3 按决定不做                         |
| 2026-12-05 | [后端文字按编码翻译（方案 C）](2026-12-05-server-text-i18n.md)                          | 6 步全部完成，已知局限见文末                                                                                                                 |
| 2026-12-06 | [信封加密](2026-12-06-envelope-encryption.md)                                           | 已实现（`apps/server/internal/library/envelope`）                                                                                            |
| 2026-12-06 | [日志外发](2026-12-06-log-forwarding.md)                                                | 已实现；现状见 [日志外发](../features/system/log-forwarding.md)                                                                              |
| 2026-12-08 | [Server 目录结构](2026-12-08-server-directory-layout.md)                                | 已按第九节的修订版实施                                                                                                                       |
| 2026-12-08 | [`service/system` 拆包](2026-12-08-service-system-split.md)                             | 已实施（2026-12-08 拆包收尾）；文首「方案待定，代码未改」是写方案时的状态                                                                    |
