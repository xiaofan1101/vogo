# Vogo 上线前兼容逻辑清理设计

## 1. 目标

项目尚未上线，本轮不保留从未对外发布的旧接口、旧字段编码、旧数据格式和启动回填逻辑。所有入口只保留一套正式契约，避免上线后继续背负双路由、双数据格式和静默纠正输入的维护成本。

本轮仍保留真正的正式能力：租户默认站点回退、配置中心灰度/共享配置回退、数据库证书文件启动回退、密钥版本轮换、任务 misfire 策略、对象存储多驱动和 PostgreSQL 空结果处理。这些属于产品行为、容灾或安全能力，不是历史兼容层。

## 2. 审查结论

| 范围 | 当前兼容行为 | 正式逻辑 | 涉及层 |
| --- | --- | --- | --- |
| 平台控制面 | `/admin/tenant/*`、`/admin/tenant/package/*`、`/admin/gen/*` 与 `/admin/platform/*` 双挂载 | 只保留 `/admin/platform/tenant/*`、`/admin/platform/package/*`、`/admin/platform/gen/*` | Server 路由、权限、租户事务例外、OpenAPI、架构文档 |
| 用户/会员导出 | 保留同步 CSV 下载接口，页面实际已使用导出任务 | 删除 `/admin/user/export`、`/admin/member/export`；统一创建导出任务 | API、controller、权限、前端 API、OpenAPI、测试 |
| 字段权限 | 接受 `resource:field` 旧码并解释为可编辑 | 只接受 `resource.field:hidden | readonly | editable`；平台超级管理员继续使用 `*` | Server、前端矩阵、SQL 种子、测试、设计文档 |
| 可视化建表 | 接受 `tenant_id` 固定默认值后静默丢弃 | 非空默认值直接拒绝，数据库函数只从受信租户上下文写入 | Server 校验、测试 |
| 附件定位 | 删除队列缺失/损坏定位快照时回读当前存储配置 | 每条队列记录必须携带创建时定位快照；缺失或损坏即失败 | SQL 约束、附件 service、备份契约、测试 |
| 在线会话 | 单会话和多会话使用两种 Redis key 结构并相互兼容 | 全部使用带 `session_id` 的 key；单会话模式先撤销旧会话再写新 key | 鉴权 service、在线用户 service、测试 |
| 任务敏感数据 | 启动时接受并回填明文 JSON/接收人 | 读取只接受加密信封；启动只执行密钥版本轮换 | 加密组件、任务中心 service、配置注释、测试 |
| 密钥信封 | Agent 密钥与任务载荷允许缺少 `keyId`，解密时遍历当前/历史密钥猜测版本 | 所有新写入必须携带 `keyId`；读取只接受当前或明确列入 `previousKeys` 的版本 | 加密组件、Agent 配置、租户备份恢复、任务中心、测试 |
| 任务处理器 | `handler_type` 与持久化/管理端 `handler_name` 重复，保存时强制覆盖 | 数据库和管理端只保存 `handler_type`；Agent wire 的 `handlerName` 由 `handler_type` 派生 | SQL、DAO 生成物、Server、前端、OpenAPI、测试 |
| 运行配置 | `system.timezone` 缺失时读取旧 `database.default.timezone` | 只读取系统配置，缺失使用明确默认值 | Server、配置说明、测试 |
| 租户备份配置 | 同时读取 `tenant.backupDriver`、`tenant.backupPath` 和嵌套键 | 只保留 `tenant.backup.driver`、`tenant.backup.path` | Server、启动配置、测试 |
| 任务告警渠道 | 服务端要求单渠道，但 API/SQL 仍以 `channels` 数组保存，前端处理历史多渠道 | API/SQL/前端统一为单值 `channel`；多渠道使用多条规则 | SQL、DAO 生成物、Server、前端、i18n、OpenAPI、测试 |
| 代码生成选项 | 前端接受字符串或缺字段 options 并静默补齐，服务端接受 `{}` | options 使用必填正式结构，Server 校验，SQL 使用 `NOT NULL + CHECK` | SQL、Server、前端类型与页面、OpenAPI、测试 |
| 遗留命名 | 正式映射与模型文件仍命名 `legacy_*` / `admin_legacy.go` | 改为职责命名，不改变分层 | Server 文件、测试名 |
| 系统定时任务 | 测试把独立系统定时任务称为“迁移期 legacy cron” | 保留正式系统维护调度器，并明确与分布式任务中心职责不同 | Server 注释、测试、任务文档 |

## 3. 数据和安全边界

- 初始化 SQL 只描述全新数据库最终结构，不加入 `DROP`、`TRUNCATE` 或兼容迁移语句。
- 禁止新增外键；附件定位完整性通过本表 `CHECK`、同事务写入和服务端解码校验保证。
- 密钥轮换继续支持当前密钥 ID 与 previous keys；禁止读取明文或无版本信封，也禁止通过裸密钥 API 生成无版本信封。
- 附件队列定位快照是历史快照关系，删除对象时不读取可能已经变化的租户存储配置。
- 平台控制接口仍由 `PlatformOnly` 和权限中间件双重校验，不依赖前端隐藏。

## 4. 测试顺序与完成标准

1. 先修改契约测试，让旧路由、旧字段码、旧明文和旧定位回退成为失败条件。
2. 最小修改 Server、前端和 SQL，使聚焦测试通过。
3. 表结构变更应用到隔离的 PostgreSQL 结构后运行 `gf gen dao`，禁止手改 `dao/do/entity`。
4. 重新生成管理端 API 契约和权限矩阵。
5. 运行 Server 全量测试、Task Agent 全量测试、前端类型检查/单测/构建和 `git diff --check`。

完成时，代码、初始化 SQL、生成 DAO、OpenAPI、前端类型与页面、测试和当前架构文档中不再暴露上述旧契约。

## 5. 风险与评审点

- 旧 URL、旧字段权限码、同步导出 URL 和明文任务数据会立即失效；项目未上线，因此不提供转换期。
- 现有开发数据库若含上述旧格式数据，需要人工重建或清理；初始化 SQL 不负责破坏性清理。
- 附件元数据没有定位快照时将拒绝签名/删除，避免使用新配置误删旧对象。
- Agent wire 暂保留 `handlerName`，因为它是执行器注册表的正式协议字段；管理端和数据库不再允许单独配置它。
- 任务告警只允许单渠道；同时通知多个渠道时创建多条规则，避免渠道与接收人数组产生笛卡尔积或截断语义。
- 代码生成 options 缺字段或类型错误时直接拒绝；不再由前端补默认对象。
