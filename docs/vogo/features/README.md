# 功能说明

现有功能怎么运作、边界和取舍，按模块分目录。某次验证、验收的过程记录放在 [history](../history)，这里只写现状。

## 平台与租户（tenant/）

- [SaaS 架构](tenant/saas-architecture.md)：租户模型、平台和租户怎么共用系统管理、权限链、数据隔离
- [租户备份任务](tenant/tenant-backup.md)：异步备份、删除租户和删除前归档、维护状态、恢复和租户数据导出
- [租户到期提醒](tenant/tenant-expiry-reminders.md)：即将到期租户的站内、邮件和短信提醒
- [微信支付退款状态与对账](tenant/commerce-refunds.md)：退款状态、补偿查询、线下收款和[订阅订单批量操作](tenant/commerce-refunds.md#订阅订单的勾选与批量操作)

## 登录与安全（security/）

- [登录安全](security/login-security.md)：频率限制、失败锁定、密码、IP 白名单和黑名单、二次验证、异常登录提醒
- [文件上传安全](security/file-upload.md) 说明整文件和分片的频率限制、生产扫描、拒绝和重试。
- [客户端 IP 与反向代理](security/client-ip-trust.md)：怎么确定客户端 IP、可信代理怎么配
- [角色权限](security/role-permissions.md)：角色的功能、数据、字段三类权限怎么配置和生效
- [操作审计](security/operation-audit.md)：后台请求的审计日志什么时候写、结果怎么确认

## 部门人员与企业身份源（organization/）

- [部门人员与后台账号](organization/personnel.md)：本地人员和同步员工、主部门、人员与账号的关系
- [后台企业身份源与组织管理](organization/identity-sources.md)：LDAP / AD、企业微信、飞书、Lark、钉钉的登录和组织同步，同步调度与容量
- [企业身份源适配](organization/identity-source-providers.md)：Okta、Authing、Entra ID、Google Workspace、Keycloak、Moka People、北森
- [通用 OAuth / OIDC / SAML 身份源](organization/identity-source-federation.md)：后台配置的三种通用登录协议

## 会员与门户（member/）

- [会员登录实现与接入](member/member-login.md)：已实现的会员登录方式、页面和接口、部署配置；完整目标设计见 [会员第三方登录设计](../design/2026-09-08-member-social-login.md)
- [会员积分调整幂等契约](member/member-points.md)：积分调整接口的请求标识和重试规则
- [公开门户接口归属](member/public-portal.md)：官网模板、公开内容、文档、用户协议、robots.txt 与 sitemap.xml

## 系统功能（system/）

- [加密主密钥探测与故障恢复](system/encryption-master-key.md) 介绍备份、告警、只读诊断、故障处置和恢复验收。
- [业务列表筛选](system/list-filters.md)：各列表「更多筛选」的条件、查询语义和时间范围快捷项
- [开放 API 管理](system/api-management.md)：对外接口注册、自有应用和开发者应用的授权与 Token、开发者中心、调用日志和用量
- [定时任务持久调度](system/cron-scheduler.md)：多实例下定时任务的调度、领取和中断恢复
- [主机监控采样与告警](system/service-monitor.md)：每台 Server 各自采集主机样本，告警和监控大盘按节点工作
- [流程中心](system/flow-center.md)：审批流程的定义、发起、办理和权限
- [日志外发](system/log-forwarding.md)：把日志推送到 Kafka、Elasticsearch / OpenSearch、Splunk 或 HTTP
- [通知中心](system/notification-center.md)：站内通知、公告和外发渠道、短信网关
- [机器人消息](system/bot-messaging.md)：飞书、Lark、企业微信、钉钉、Telegram 的配置，告警机器人和流程机器人，新模块怎么接
- [任务中心与 Agent中心](system/task-center.md)：Task Agent 的任务调度、运行环境、mTLS 和 Agent 协议
