# 字段权限重设计：全表归属清单

状态：保留的设计阶段历史快照，不代表当前运行时目录。后台登录日志和操作日志现归[安全中心](../../features/security/login-security.md)。当前通知公告与短信归属已统一为[通知中心](../../features/system/notification-center.md)，字段授权键保持兼容。数据来自 2026-09-07 的初始化 SQL（提交 `a9d294517`），没有查询或修改运行中的数据库。

共 **91 张表、1,391 个列定义**。现有运行时目录仍为 **2 个资源、12 个字段**。下表为目标归属，不代表这些表已经受字段权限保护。

全量列名、类型与已有注释见 [inventory.json](inventory.json)。本清单覆盖物理表；文章 / 文档等多个业务资源可共用一张表，最终业务资源数与表数不等。

## 归属原则

- 业务资源：所有对管理员暴露或接受的业务字段须登记；读取、筛选、修改能力由真实接口逐项核定。
- 只读业务记录：字段可隐藏或只读，重试、撤销、审核等动作继续通过独立操作权限控制。
- 关联关系：跟随角色、用户、分组、任务等主资源管理，保持独立的关联授权及同租户完整性检查。
- 从属记录：查询随主资源控制，本人已读等合法状态变化走专用业务动作。
- 系统内部：不提供普通字段授权；运维和认证流程按现有专项权限处理。

## 统计

| 分类         | 表数 |
| ------------ | ---: |
| 系统内部     |    9 |
| 只读业务记录 |   24 |
| 业务资源     |   51 |
| 从属记录     |    2 |
| 关联关系     |    6 |

## 系统管理（15 张表）

| 表 / 结构来源 | 业务归属 | 列数 | 处理方式 | 说明 |
| --- | --- | --: | --- | --- |
| [`shared.admin_dept`](../../../../apps/server/manifest/sql/shared.sql#L14) | 部门 | 19 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.admin_menu`](../../../../apps/server/manifest/sql/shared.sql#L37) | 菜单 | 25 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.admin_notice`](../../../../apps/server/manifest/sql/shared.sql#L66) | 系统通知 | 18 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.admin_notice_recipient`](../../../../apps/server/manifest/sql/shared.sql#L89) | 用户通知收件箱 | 12 | 从属记录 | 归属「通知收件箱」，后台查询字段受控；已读等状态保留本人操作和既有业务权限。 |
| [`shared.admin_post`](../../../../apps/server/manifest/sql/shared.sql#L107) | 岗位 | 13 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.admin_role`](../../../../apps/server/manifest/sql/shared.sql#L124) | 角色 | 19 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.admin_role_menu`](../../../../apps/server/manifest/sql/shared.sql#L157) | 角色菜单关联表 | 8 | 关联关系 | 归属「角色 → 菜单授权」，使用专用关联授权及关系校验，不提供独立关联表 CRUD。 |
| [`shared.admin_role_dept`](../../../../apps/server/manifest/sql/shared.sql#L169) | 角色可见部门数据权限表 | 9 | 关联关系 | 归属「角色 → 可见部门」，使用专用关联授权及关系校验，不提供独立关联表 CRUD。 |
| [`shared.admin_user`](../../../../apps/server/manifest/sql/shared.sql#L182) | 后台用户 | 26 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.admin_user_role`](../../../../apps/server/manifest/sql/shared.sql#L224) | 用户角色关联表 | 8 | 关联关系 | 归属「后台用户 → 角色绑定」，使用专用关联授权及关系校验，不提供独立关联表 CRUD。 |
| [`shared.admin_user_data_scope`](../../../../apps/server/manifest/sql/shared.sql#L236) | 用户可见部门数据权限表 | 9 | 关联关系 | 归属「后台用户 → 额外可见部门」，使用专用关联授权及关系校验，不提供独立关联表 CRUD。 |
| [`shared.sys_config`](../../../../apps/server/manifest/sql/shared.sql#L452) | 系统配置 | 16 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.app_config`](../../../../apps/server/manifest/sql/shared.sql#L472) | 应用配置 | 13 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.sys_dict_data`](../../../../apps/server/manifest/sql/shared.sql#L713) | 字典数据 | 18 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.sys_dict_type`](../../../../apps/server/manifest/sql/shared.sql#L737) | 字典类型 | 13 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |

## 内容管理（4 张表）

| 表 / 结构来源 | 业务归属 | 列数 | 处理方式 | 说明 |
| --- | --- | --: | --- | --- |
| [`shared.cms_article`](../../../../apps/server/manifest/sql/shared.sql#L249) | 文章与文档 | 22 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.cms_block`](../../../../apps/server/manifest/sql/shared.sql#L277) | 页面区块 | 20 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.cms_category`](../../../../apps/server/manifest/sql/shared.sql#L305) | 内容与文档分类 | 15 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.cms_page`](../../../../apps/server/manifest/sql/shared.sql#L326) | 内容页面 | 16 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |

## 会员管理（11 张表）

| 表 / 结构来源 | 业务归属 | 列数 | 处理方式 | 说明 |
| --- | --- | --: | --- | --- |
| [`shared.tenant_member`](../../../../apps/server/manifest/sql/shared.sql#L888) | 会员 | 27 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.tenant_member_level`](../../../../apps/server/manifest/sql/shared.sql#L925) | 会员等级 | 15 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.tenant_member_login_log`](../../../../apps/server/manifest/sql/shared.sql#L946) | 会员登录日志 | 9 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.tenant_member_points_log`](../../../../apps/server/manifest/sql/shared.sql#L959) | 积分流水 | 9 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.tenant_member_group`](../../../../apps/server/manifest/sql/shared.sql#L973) | 会员分组 | 13 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.tenant_member_menu`](../../../../apps/server/manifest/sql/shared.sql#L991) | 会员菜单 | 18 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.tenant_member_group_menu`](../../../../apps/server/manifest/sql/shared.sql#L1015) | 租户会员分组菜单关系表 | 8 | 关联关系 | 归属「会员分组 → 菜单授权」，使用专用关联授权及关系校验，不提供独立关联表 CRUD。 |
| [`shared.tenant_member_balance_log`](../../../../apps/server/manifest/sql/shared.sql#L1027) | 余额流水 | 11 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.tenant_member_checkin`](../../../../apps/server/manifest/sql/shared.sql#L1043) | 会员签到 | 6 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.tenant_member_notice`](../../../../apps/server/manifest/sql/shared.sql#L1054) | 会员通知 | 17 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.tenant_member_notice_recipient`](../../../../apps/server/manifest/sql/shared.sql#L1079) | 租户会员通知收件人表 | 11 | 从属记录 | 归属「会员通知收件记录」，后台查询字段受控；已读等状态保留本人操作和既有业务权限。 |

## 短信中心（3 张表）

| 表 / 结构来源 | 业务归属 | 列数 | 处理方式 | 说明 |
| --- | --- | --: | --- | --- |
| [`shared.sms_template`](../../../../apps/server/manifest/sql/shared.sql#L1095) | 短信模板 | 15 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.sms_variable`](../../../../apps/server/manifest/sql/shared.sql#L1115) | 短信变量 | 13 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.sms_send_log`](../../../../apps/server/manifest/sql/shared.sql#L1133) | 短信发送日志 | 16 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |

## 配置中心（11 张表）

| 表 / 结构来源 | 业务归属 | 列数 | 处理方式 | 说明 |
| --- | --- | --: | --- | --- |
| [`public.config_access_key_locator`](../../../../apps/server/manifest/sql/public.sql#L260) | 配置中心接入密钥租户定位索引，不保存密钥或配置内容 | 7 | 系统内部 | 接入密钥租户定位索引，不独立授权或返回。 |
| [`shared.config_app`](../../../../apps/server/manifest/sql/shared.sql#L489) | 配置应用 | 13 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.config_environment`](../../../../apps/server/manifest/sql/shared.sql#L506) | 配置环境 | 14 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.config_cluster`](../../../../apps/server/manifest/sql/shared.sql#L524) | 配置集群 | 14 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.config_namespace`](../../../../apps/server/manifest/sql/shared.sql#L542) | 命名空间 | 18 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.config_namespace_link`](../../../../apps/server/manifest/sql/shared.sql#L564) | 共享配置关联 | 12 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.config_item`](../../../../apps/server/manifest/sql/shared.sql#L580) | 配置项 | 16 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.config_release`](../../../../apps/server/manifest/sql/shared.sql#L600) | 配置发布 | 22 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.config_release_message`](../../../../apps/server/manifest/sql/shared.sql#L626) | 客户端长轮询发布通知消息 | 9 | 系统内部 | 客户端长轮询通知消息，由发布流程维护。 |
| [`shared.config_access_key`](../../../../apps/server/manifest/sql/shared.sql#L639) | 接入密钥元数据 | 17 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.config_instance`](../../../../apps/server/manifest/sql/shared.sql#L660) | 配置客户端 | 14 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |

## Agent 中心（8 张表）

| 表 / 结构来源 | 业务归属 | 列数 | 处理方式 | 说明 |
| --- | --- | --: | --- | --- |
| [`public.agent_identity_locator`](../../../../apps/server/manifest/sql/public.sql#L271) | 通用 Agent Bearer token 租户与运行环境定位索引，仅保存公开 token_id 与路由字段，不保存密钥 | 8 | 系统内部 | Agent 身份租户定位索引，不独立授权或返回。 |
| [`shared.agent_runtime_environment`](../../../../apps/server/manifest/sql/shared.sql#L1156) | 运行环境 | 14 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.agent_configuration`](../../../../apps/server/manifest/sql/shared.sql#L1176) | Agent 配置 | 18 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.agent_enrollment_ticket`](../../../../apps/server/manifest/sql/shared.sql#L1205) | 接入票据 | 16 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.agent_node`](../../../../apps/server/manifest/sql/shared.sql#L1233) | Agent 节点 | 30 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.agent_certificate_authority`](../../../../apps/server/manifest/sql/shared.sql#L1274) | 证书颁发机构 | 17 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.agent_node_certificate`](../../../../apps/server/manifest/sql/shared.sql#L1298) | 节点证书 | 18 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.agent_diagnostic_sample`](../../../../apps/server/manifest/sql/shared.sql#L1322) | Agent 诊断 | 22 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |

## 任务中心（9 张表）

| 表 / 结构来源 | 业务归属 | 列数 | 处理方式 | 说明 |
| --- | --- | --: | --- | --- |
| [`public.job_trigger_identity_locator`](../../../../apps/server/manifest/sql/public.sql#L285) | 任务 API 触发 token 租户定位索引，仅保存公开 token_id 与路由字段，不保存密钥 | 6 | 系统内部 | 任务触发身份定位索引，不独立授权或返回。 |
| [`shared.job_definition`](../../../../apps/server/manifest/sql/shared.sql#L1350) | 任务定义 | 36 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.job_dependency`](../../../../apps/server/manifest/sql/shared.sql#L1400) | 任务依赖 | 14 | 关联关系 | 归属「任务 → 依赖关系」，使用专用关联授权及关系校验，不提供独立关联表 CRUD。 |
| [`shared.job_execution`](../../../../apps/server/manifest/sql/shared.sql#L1422) | 执行记录 | 31 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.job_execution_shard`](../../../../apps/server/manifest/sql/shared.sql#L1462) | 执行分片 | 20 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.job_execution_attempt`](../../../../apps/server/manifest/sql/shared.sql#L1488) | 执行尝试 | 26 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.job_log_chunk`](../../../../apps/server/manifest/sql/shared.sql#L1521) | 执行日志 | 16 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.job_alert_rule`](../../../../apps/server/manifest/sql/shared.sql#L1544) | 任务告警规则 | 15 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.job_alert_event`](../../../../apps/server/manifest/sql/shared.sql#L1567) | 任务告警事件 | 21 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |

## 系统监控（11 张表）

| 表 / 结构来源 | 业务归属 | 列数 | 处理方式 | 说明 |
| --- | --- | --: | --- | --- |
| [`public.cron_distributed_lock`](../../../../apps/server/manifest/sql/public.sql#L45) | 定时任务跨实例锁 | 4 | 系统内部 | 跨实例锁，由锁协议维护。 |
| [`public.server_node`](../../../../apps/server/manifest/sql/public.sql#L17)（2026-12-12 由 `server_node_lease` 改名） | Server 分布式 Snowflake 节点租约表 | 10 | 系统内部 | 节点租约与 ID 分配基础设施。 |
| [`public.monitor_host_sample`](../../../../apps/server/manifest/sql/public.sql#L83) | 主机监控 | 20 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.sys_cron`](../../../../apps/server/manifest/sql/shared.sql#L678) | 定时任务 | 17 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.sys_cron_log`](../../../../apps/server/manifest/sql/shared.sql#L699) | 定时任务日志 | 10 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.sys_log`](../../../../apps/server/manifest/sql/shared.sql#L754) | 操作日志 | 14 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.sys_login_log`](../../../../apps/server/manifest/sql/shared.sql#L772) | 登录日志 | 10 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.monitor_request_bucket`](../../../../apps/server/manifest/sql/shared.sql#L787) | 请求统计 | 14 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`shared.monitor_alert_rule`](../../../../apps/server/manifest/sql/shared.sql#L808) | 监控告警规则 | 21 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.monitor_alert_incident`](../../../../apps/server/manifest/sql/shared.sql#L841) | 告警事件 | 20 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.monitor_alert_delivery`](../../../../apps/server/manifest/sql/shared.sql#L868) | 告警投递记录 | 13 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |

## 租户与交易（14 张表）

| 表 / 结构来源 | 业务归属 | 列数 | 处理方式 | 说明 |
| --- | --- | --: | --- | --- |
| [`public.tenant`](../../../../apps/server/manifest/sql/public.sql#L108) | 租户 | 27 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`public.tenant_backup_record`](../../../../apps/server/manifest/sql/public.sql#L144) | 备份记录 | 15 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`public.tenant_contract`](../../../../apps/server/manifest/sql/public.sql#L163) | 合同 | 17 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`public.tenant_invoice`](../../../../apps/server/manifest/sql/public.sql#L186) | 发票 | 18 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`public.tenant_order`](../../../../apps/server/manifest/sql/public.sql#L212) | 订单 | 18 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`public.tenant_package`](../../../../apps/server/manifest/sql/public.sql#L239) | 套餐 | 17 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`public.tenant_package_sync_record`](../../../../apps/server/manifest/sql/public.sql#L296) | 套餐同步记录 | 9 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`public.tenant_payment`](../../../../apps/server/manifest/sql/public.sql#L309) | 支付流水 | 11 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`public.tenant_payment_reconcile`](../../../../apps/server/manifest/sql/public.sql#L328) | 支付对账 | 10 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`public.tenant_quota`](../../../../apps/server/manifest/sql/public.sql#L343) | 配额 | 13 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`public.tenant_refund`](../../../../apps/server/manifest/sql/public.sql#L360) | 退款 | 9 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`public.tenant_renewal_record`](../../../../apps/server/manifest/sql/public.sql#L375) | 续费记录 | 8 | 只读业务记录 | 覆盖读取、搜索、排序、导出、详情及历史快照；变更仅经现有业务动作，不能开启任意编辑。 |
| [`public.tenant_subscription`](../../../../apps/server/manifest/sql/public.sql#L399) | 订阅 | 14 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |

## 公共与开发工具（5 张表）

| 表 / 结构来源 | 业务归属 | 列数 | 处理方式 | 说明 |
| --- | --- | --: | --- | --- |
| [`shared.auth_session_version`](../../../../apps/server/manifest/sql/shared.sql#L213) | 后台用户与会员的数据库权威会话版本；安全状态变更时在同一事务内递增 | 5 | 系统内部 | 认证会话撤销版本，只允许认证安全流程维护。 |
| [`shared.gen_codes`](../../../../apps/server/manifest/sql/shared.sql#L347) | 代码生成配置 | 21 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.sys_attachment`](../../../../apps/server/manifest/sql/shared.sql#L386) | 附件 | 16 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
| [`shared.sys_attachment_delete_queue`](../../../../apps/server/manifest/sql/shared.sql#L406) | 附件对象上传补偿与延迟删除队列表 | 12 | 系统内部 | 附件补偿与删除队列，只通过运维动作处理。 |
| [`shared.sys_export_task`](../../../../apps/server/manifest/sql/shared.sql#L424) | 导出任务 | 19 | 业务资源 | 对列表、详情、表单及现有业务动作逐字段登记；系统生成字段只读，凭证不进入普通字段授权。 |
