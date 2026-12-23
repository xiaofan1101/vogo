# 设计方案

功能和重构的设计、取舍和决定。文件名以设计日期开头，按时间排列；新方案沿用 `日期-主题.md`，写完登记到下表。方案里的执行步骤不作为当前流程，采用前先核对代码现状；功能现状看 [features](../features)，一次性的清理、修复和验收记录看 [history](../history)。

「现在」一列是 2026-12-10 按代码和提交记录核对的结果；文中自己写的状态是写方案时的情况，两者不一致时以这一列为准。

| 日期 | 设计 | 现在 |
| --- | --- | --- |
| 2026-03-19 | [功能完善：在线用户、操作日志、定时任务、Dashboard](2026-03-19-feature-completion.md) | 已实现；其中单实例定时任务已被 [定时任务持久调度](../features/system/cron-scheduler.md) 取代 |
| 2026-03-19 | [租户管理](2026-03-19-tenant-management.md) | 已实现；现行架构见 [SaaS 架构](../features/tenant/saas-architecture.md) |
| 2026-05-17 | [租户会员、CMS、官网与系统监控运维](2026-05-17-tenant-unified-member-cms-portal-ops.md) | 已实现 |
| 2026-08-30 | [对标 XYGo 的 P0–P2 功能补齐](2026-08-30-p0-p2-gap-completion.md) | 已实现并验证 |
| 2026-09-06 | [已删除数据查询、恢复与永久删除](2026-09-06-deleted-data-lifecycle.md) | 已实现；文中的页面数和资源类型数是当时的统计 |
| 2026-09-08 | [字段权限与角色权限工作区](2026-09-08-field-permissions/README.md) | 已接入主应用，现状见 [角色权限](../features/security/role-permissions.md)；HTML 原型保留为设计快照 |
| 2026-09-08 | [会员登录：第三方授权、扫码与短信验证码](2026-09-08-member-social-login.md) | 核心已实现，真实供应商联调和部分增强项未完成；现状见 [会员登录实现与接入](../features/member/member-login.md) |
| 2026-09-09 | [多身份源组织与员工归属](2026-09-09-directory-organizations.md) | 已实现；现状见 [部门人员与后台账号](../features/organization/personnel.md) 和 [后台企业身份源](../features/organization/identity-sources.md) |
| 2026-10-22 | [官网模板与官网设置](2026-10-22-portal-site-templates.md) | 已实现 |
| 2026-10-29 | [平台与租户可修改信息的边界](2026-10-29-tenant-customization-boundaries.md) | 文中写「未实施」；P1、P2 已在 2026-10-29 当天按文末决定实施（品牌设置、系统名称、维护模式拆分等提交），P3 按决定不做 |
| 2026-12-05 | [后端文字按编码翻译（方案 C）](2026-12-05-server-text-i18n.md) | 6 步全部完成，已知局限见文末 |
| 2026-12-06 | [信封加密](2026-12-06-envelope-encryption.md) | 已实现（`server/internal/library/envelope`） |
| 2026-12-06 | [日志外发](2026-12-06-log-forwarding.md) | 已实现；现状见 [日志外发](../features/system/log-forwarding.md) |
| 2026-12-08 | [Server 目录结构](2026-12-08-server-directory-layout.md) | 已按第九节的修订版实施 |
| 2026-12-08 | [`service/system` 拆包](2026-12-08-service-system-split.md) | 已实施（2026-12-08 拆包收尾）；文首「方案待定，代码未改」是写方案时的状态 |
| 2026-12-12 | [Agent 网关多节点部署](2026-12-12-agent-gateway-multi-node.md) | 已实施（2026-12-12），本地两节点验证通过 |
| 2026-12-12 | [Server中心与本地主密钥同步](2026-12-12-server-center.md) | 已实施（2026-12-12） |
| 2026-12-14 | [租户业务表按租户分区](2026-12-14-tenant-partitions.md) | 已实施（2026-12-14）；现行规则见数据库开发规范「租户分区」 |
| 2026-12-14 | [SQL 大数据量性能测试](2026-12-14-sql-performance-test.md) | 已实施（2026-12-14），入口 `scripts/vogo/perf/sqlperf.sh` |
| 2026-12-18 | [会员门户每次请求的检查开销优化](2026-12-18-member-portal-access-check-cost.md) | 已实施并实测（2026-12-18） |
| 2026-12-18 | [管理员账号的密码重置、联系方式变更与降权保护](2026-12-18-admin-credential-change-protection.md) | 已实施（2026-12-18）；复核方式已由下一行的方案替换 |
| 2026-12-18 | [操作人复核改用二次验证，企业身份源账号纳入二次验证](2026-12-18-operator-mfa-step-up.md) | 已实施（2026-12-18） |
| 2026-12-18 | [加密主密钥探测、告警与故障恢复手册（最小集）](2026-12-18-master-key-probe.md) | 已实施（2026-12-18），见[运维手册](../features/system/encryption-master-key.md) |
| 2026-12-18 | [列表排序与数据库 sort 字段取舍](2026-12-18-list-sorting.md) | 已实施。表头排序、导出顺序与同级拖动规则，含 25 张表的字段取舍及 127 张表的去向 |
| 2026-12-20 | [代码生成器：表单控件与生成选项一次补齐](2026-12-20-code-generator-controls.md) | 已实施（8 个阶段及复核修正，2026-12-20） |
| 2026-12-20 | [接口目录改用 gf gen ctrl 规范（按资源拆子模块）](2026-12-20-gf-gen-ctrl-layout.md) | 已实施（2026-12-20），Claude 验收通过 |
| 2026-12-20 | [antd 提示和确认框跟随主题与文字方向](2026-12-20-antd-static-feedback.md) | 已实施（2026-12-20），Claude 验收通过 |
| 2026-12-21 | [开放 API：应用、开发者门户与调用日志（模式一）](2026-12-21-open-api-developer-apps.md) | 已实施，2026-12-22 合并到 `feat/goframe` |
| 2026-12-22 | [机器人消息：公共发送能力，各模块自己管配置](2026-12-22-bot-messaging.md) | 已实施（2026-12-22），合并到 `feat/goframe`，未用真实平台发过消息 |
| 2026-12-23 | [节点资源信息与告警补齐](2026-12-23-node-resources-and-alerts.md) | 已实施（2026-12-23），在分支 `feat/node-resources-alerts`，未合并 |
