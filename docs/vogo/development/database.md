# 数据库开发规范

涉及数据库查询、写入、表结构、迁移、备份恢复或维护任务时，按 [AGENTS.md](../../../AGENTS.md) 的入口要求阅读本文件。此处维护数据库细则，其他入口不复制这些细则。

本项目默认数据库为 PostgreSQL 18（本地 `docker/postgres` 和一次性测试库都用 `postgres:18.7` 镜像，线上实例也按 18 准备）；只有需求明确要求兼容 MySQL 时才实现 MySQL 方言。通用规则适用于两种数据库，方言规则只适用于对应引擎。

## 通用访问与安全

- 标准 CRUD 优先使用 GoFrame ORM、`dao`、`do`，数据写入优先使用 `do` 对象。
- 禁止常规写入使用 `g.Map` 或 `map[string]interface{}`。
- 禁止租户业务表只按主键查询、更新或删除；即使 PostgreSQL 已启用 RLS，也必须显式携带可信的 `tenant_id` 条件。
- 禁止业务代码执行无明确 `WHERE` 条件的 `UPDATE`、`DELETE`；批量维护必须同时限定租户、状态、时间范围或确定的主键集合。
- 禁止在业务列表接口中执行无上限查询；必须设置最大分页大小，大数据量翻页优先使用稳定排序键的游标分页。
- 禁止使用 `SELECT *` 作为稳定接口或跨表查询的数据契约；只选择实际需要的字段。
- 禁止拼接用户输入形成 SQL 值、表名、列名、排序字段或 schema 名；值使用参数绑定，标识符使用服务端白名单。
- 禁止在日志、异常或审计数据中输出数据库密码、连接串、完整 SQL 参数、Token、密钥及未脱敏个人信息。
- 禁止业务代码直接绕过 `service` 修改强关系、余额、积分、配额、库存、订单、支付或状态机数据。

## 禁止外键与引用完整性

- **禁止项目所有数据库表定义外键；禁止在初始化 SQL、迁移 SQL、测试夹具或运行时代码中新增 `FOREIGN KEY`、`REFERENCES`。**
- 禁止使用触发器、规则、存储过程或引用其他表数据的 `CHECK` 约束变相模拟外键。
- 每个 `*_id`、父子层级或关联表必须在设计和代码中明确以下关系类型：
  - **强关系**：父记录必须存在。写入前在同一租户、同一事务中校验父记录，并检查 `deleted_at IS NULL` 及必要的业务状态；存在并发删除风险时锁定父记录。
  - **历史快照关系**：允许父记录删除后继续保留。子表保存追溯所需的名称、编码、配置、金额或内容快照，历史查询不依赖父表仍存在。
  - **弱关系或多态关系**：如 `created_by`、附件归属、外部系统标识。字段注释或模块文档必须说明是否允许为空、允许失联及清理策略。
- 禁止父记录删除时隐式遗留未定义语义的子记录；必须显式实现代码级 `RESTRICT`、事务内级联、软删除联动或历史快照保留。后台模块的做法（删除前调用 `relations` 的引用检查、强关系与历史引用的登记和选择、`repocheck` 的检查）见[后端开发规范](backend.md)第 3.5 节。
- 禁止用事务外 `Count()` 或一次普通查询作为强关系的最终一致性保证；检查和写入必须在同一事务中完成，并按并发风险使用行锁或条件写入。
- 禁止批量导入、备份恢复、管理脚本和 Raw SQL 绕过同租户校验、唯一约束及删除策略；完成后必须运行只读完整性检查。
- 强关系必须提供定期孤儿数据巡检，按租户统计并告警；禁止巡检任务默认自动删除数据，修复前必须确认关系语义和历史保留要求。
  - 例外：系统生成、用户不可见也不可引用的临时文件（如生成后未能关联到导出任务的导出文件）不是业务数据，超过保留期后由维护任务自动清理并扣回存储用量。

## 事务、并发与幂等

- 多表写入、状态流转、余额/积分变更和父子关系维护必须在 `service` 中使用同一事务完成。
- 禁止事务内混用传入的 `tx` 与 `g.DB()`；事务内所有 ORM 和 Raw SQL 必须绑定同一个 `tx`。
- 禁止事务中执行不受控的 HTTP、邮件、Webhook、对象存储等外部网络调用；需要可靠投递时先提交业务状态或使用持久化 Outbox/队列表。
- 禁止 SQL 执行失败后继续复用当前事务；立即返回错误并回滚。
- 并发“检查后写入”必须使用行锁、条件 `UPDATE`、原子 UPSERT 或唯一约束消除竞态；锁定多行时保持稳定顺序以降低死锁风险。
- 状态机更新、队列领取、租约、余额变更等关键写入必须检查 `RowsAffected`，并按具体方言的影响行数语义验证结果。
- 可重试写操作必须有租户级幂等键或确定的业务唯一键；禁止仅依赖进程内锁、时间窗口或前端防重复提交。
- 依赖隔离级别的逻辑必须显式说明并编写并发测试；禁止假设 PostgreSQL 与 MySQL 默认隔离级别及锁行为相同。
- 事务必须保持短小；禁止长时间空闲事务、无界批处理事务及在锁内执行耗时计算。

## 表结构、命名与数据类型

- 表名、列名和索引名统一使用小写 `snake_case`，名称必须表达业务含义，禁止使用数据库关键字和含糊缩写。
- 每张业务表必须有稳定主键；租户业务表必须包含 `tenant_id`，主键值在创建后保持不变。
- 必填业务字段使用 `NOT NULL`；状态、金额、计数、时间范围和 JSON 类型使用本行 `CHECK` 约束限制有效值。
- 禁止为频繁变化的业务状态使用数据库 `ENUM`；优先使用短字符串或小整数，并配合 `CHECK`、常量和状态机测试。
- 金额统一使用最小货币单位的整数；比例、汇率等确需小数的字段使用明确精度的 `numeric/decimal`。
- 禁止使用 `float`、`double` 保存金额、余额、积分或需要精确比较的业务值。
- 时间在数据库中统一保存 UTC：PostgreSQL 使用 `timestamp with time zone`，MySQL 使用明确精度的 `datetime`/`timestamp`；业务日界线通过租户时区计算。
- 结构可变的配置、快照和扩展字段可使用 JSON；禁止使用 JSON 替代稳定的一对多、多对多关系或核心检索字段。
- 敏感配置和凭证必须加密或仅保存不可逆摘要；禁止明文保存密码、Token、密钥、完整支付凭证和私钥。

## 标准建表模板

新租户业务表照下面写（示例由 `shared.cms_category` 精简而来，RLS 策略按新表写法显式写出 `WITH CHECK`）。每张表都写 `COMMENT ON TABLE`、`COMMENT ON COLUMN`。

| 列 | 定义 | 说明 |
| --- | --- | --- |
| `id` | `bigint NOT NULL` | 和 `tenant_id` 组成主键 `(tenant_id, id)`；由 service 用 `snowflake.GenID()` 生成，数据库不设默认值；种子数据用固定的小整数 |
| `tenant_id` | `character varying(32) DEFAULT 'default' NOT NULL` | 租户业务表必有 |
| `status` | `smallint DEFAULT 1 NOT NULL` + `CHECK (status IN (1, 2))` | 1 启用、2 停用（`consts.StatusEnabled`），多状态按业务定义 |
| `sort` | `integer DEFAULT 0 NOT NULL` | 仅需保存人工顺序或专用业务顺序时加，表头排序不加列 |
| `remark` | `text DEFAULT '' NOT NULL` | 有备注需求时加 |
| `created_by`、`updated_by`、`deleted_by` | `bigint` | 由 service 写入 |
| `created_at` | `timestamp with time zone DEFAULT now() NOT NULL` | 每行都必须有创建时间；由 GoFrame 自动维护，代码不赋值 |
| `updated_at` | `timestamp with time zone DEFAULT now()` | 由 GoFrame 自动维护，代码不赋值 |
| `deleted_at` | `timestamp with time zone` | 软删除；有它时 ORM 查询自动加 `IS NULL` |

```sql
CREATE TABLE shared.cms_category (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    pid bigint DEFAULT 0 NOT NULL,
    name character varying(100) NOT NULL,
    slug character varying(120) NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT cms_category_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_cms_category_parent CHECK (pid >= 0),
    CONSTRAINT chk_cms_category_status CHECK (status IN (1, 2))
) PARTITION BY LIST (tenant_id);
CREATE UNIQUE INDEX uk_cms_category_slug ON shared.cms_category USING btree (tenant_id, slug) WHERE (deleted_at IS NULL);
ALTER TABLE shared.cms_category ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_cms_category ON shared.cms_category USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.cms_category FORCE ROW LEVEL SECURITY;
```

- 列表分页必须有唯一的顺序。租户表默认 `id DESC`，平台字符串主键表默认 `created_at DESC, id DESC`，人工顺序为 `sort ASC, id ASC`，特定业务顺序见[逐页清单](../design/2026-12-18-list-sorting.md)。表头排序追加同向唯一键，空值沿用 PostgreSQL 默认规则。
- 大表开放表头排序需同时满足三点。已有以租户和排序列或对应表达式开头的适用索引，部分索引的条件与查询一致。字段非空。连库巡检实际执行双向排序，且 [SQL 大数据量测试](../design/2026-12-14-sql-performance-test.md)在 1,000 万档通过性能判定。仓库检查 `repocheck/list_sorting_test.go` 核对列和索引前缀，执行计划还需用真实过滤范围验证。不要按表头数量批量加索引。
- 主键写 `PRIMARY KEY (tenant_id, id)`，不另建只有 `tenant_id` 的索引：主键就是租户索引。主键只建在 `id` 上时，按 `id` 排序取数会顺着主键扫过别的租户的行（见「索引、约束与查询」）。`id` 只在租户内由数据库保证唯一，全局唯一靠雪花 ID：节点号由 `public.server_node` 的租约分配，同一时刻不会有两个实例用同一个节点号；租户表的查询都受 RLS 限制，只看得到当前租户的行。没有 `id` 的表（如 `auth_session_version`）主键也以 `tenant_id` 开头。
- 命名：主键 `<表>_pkey`，普通索引 `idx_<表>_<列>`，唯一索引 `uk_<表>_<列>`（软删除表带 `WHERE deleted_at IS NULL`），检查约束 `chk_<表>_<含义>`，RLS 策略 `tenant_isolation_<表>`。
- `CHECK` 写成表尾的命名约束，不写在列定义上。
- 租户表都按 `tenant_id` 列表分区（`) PARTITION BY LIST (tenant_id);`，见下节「租户分区」）；在 `shared.sql` 里建表之后、写它的种子之前要调用过一次 `SELECT public.vogo_create_tenant_partitions('default');` 给平台租户建分区，最后一张表之后也要有一次（`repocheck/tenant_partition_contract_test.go` 检查）。
- 新租户表同时加进 `internal/library/tenancy` 的 `tenantScopedTables` 白名单（`repocheck/tenant_table_contract_test.go` 要求它与启用 RLS 的表一致）。代码生成的模块由生成的代码在 `init` 里登记，生成器在生成前按本节核对表（初始化 SQL 里的建表语句和 RLS、数据库里的 RLS、租户隔离策略、`tenant_id` 非空和索引、没有外键），不合规就拒绝生成；后台「可视化建表」按本节建表并把建表语句追加进 `shared.sql`，见[后端开发规范](backend.md)第 4 节「代码生成的模块」。
- 树表加 `pid bigint DEFAULT 0 NOT NULL`；需要级联删除恢复的表加 `delete_batch_id`。
- public 平台表（如 `tenant`）不带 RLS，经 `pgmodel.Public` 访问。

## 租户分区

- shared 下的租户业务表都是按 `tenant_id` 列表分区的父表，每个租户一个分区。租户的分区放在它自己的 schema `tenant_<租户号>` 里（如 `tenant_default`，`tenancy.TenantSchema`，schema 注释是 `vogo tenant <租户号>`），表名、索引名和父表相同。父表不存数据；表结构、索引、约束只写在父表上，数据库自动带到每个分区，数据库也不允许分区单独改列。
- 租户事务（`tenancy.SetTenantScopeTx`）的 `search_path` 是 `tenant_<本租户号>, shared, public, pg_temp`（`pg_temp` 写在最后：不写时 PostgreSQL 最先找临时表，连接池里一条连接上建的同名临时表会遮住之后所有请求的业务表）：不写 schema 的租户表名直接落到本租户的分区，查询不经父表，规划和加锁只涉及这一张表。写了 `shared.` 的语句经过父表，必须带 `tenant_id = 值`（绑定参数也可以）的条件，连表、子查询的连接条件也带 `tenant_id`：只靠行级安全过滤时，数据库规划查询要把所有租户的分区都过一遍并全部加锁，租户一多会把锁表撑满（2000 个租户实测：规划从 0.03 毫秒涨到 40 毫秒、持有 8021 个锁，10 个这样的查询同时跑全部报 `out of shared memory`）。
- 分区由 `manifest/sql/tenant_partitions.sql` 的数据库函数以建表账号的身份建和删，运行账号只能调用这两个函数：
  - `vogo_create_tenant_partitions(租户号)`：建租户（`service/tenant` 的后台任务）、恢复租户（`service/tenant/backup`）时在写入租户数据之前、同一事务里经 `tenancy.EnsureTenantPartitionsTx` 调用。给每张父表建好这个租户的分区，分区不启用行级安全、没有策略，增删改查授权和索引名与父表一致；已建好的只做同步。挂分区先建独立表再 `ATTACH`，只对父表加 `SHARE UPDATE EXCLUSIVE` 锁，不挡其他租户读写；不用 `CREATE TABLE ... PARTITION OF`，它要独占父表。这把锁持有到建租户、恢复租户的事务提交，所以要挂分区的事务先排队（`tenancy.LockTenantPartitionsTx`，全库一把事务级 advisory lock `tenant-partitions`，2026-12-22 维护人定）：一次只有一个租户在挂，后面的等它提交，最多等 10 分钟，等不到报 `tenant.partition_busy`（请稍后重试），后台建租户按失败退避再试。建租户在锁套餐、读套餐和平台菜单之前先排队，排队期间套餐照常能改，轮到以后按最新的建。分区已经齐全时不挂、不排队：恢复租户平时就是这样，不会挡住建租户；只有租户建好之后新增过表、还没同步分区时才要排队，这时排队锁持有到恢复提交。排到以后数据库函数等父表的锁仍最多 5 秒，只会撞上没排队的操作（建表账号执行同步存储过程、清除租户删分区），同样按退避再试。同名 schema 已被别的用途占用（schema 注释不是 `vogo tenant <租户号>`）时报 `tenant.id_unavailable`，提示管理员联系研发（租户号由系统生成，管理员换不了）。
  - 建租户不在网页请求里做：挂一张分区的耗时随父表上已有的分区数增长，建一个租户约 8.5 毫秒 × 已有租户数（1000 个租户时 8.5 秒），请求里单条语句最多 30 秒（`tenancy.RequestStatementTimeout`），约 3500 个租户时就会超时。新增租户的请求只做校验，把输入写进 `public.tenant_provision`（租户号和域名先占住）就返回，管理员初始密码只存哈希、明文只在响应里出现一次；后台任务（`TenantService.StartProvisioner`，每 2 秒检查一次，新增、重试时立即检查）用 `FOR UPDATE SKIP LOCKED` 领一行，改成 running、租约 10 分钟，然后在一个事务里插入 `public.tenant`（含新增时填的配额覆盖值）、建分区、写默认运行环境、管理员、员工和角色菜单，并删掉这一行，所以租户出现在 `public.tenant` 里时已经全部建好。租户号、域名在排队之后被别的路径用掉这类确定性失败直接标为创建失败，其余失败按 10 秒、30 秒退避重试，第 3 次仍失败标为创建失败，由平台管理员在租户列表上方重试或取消。测试和接口巡检不起后台任务，新增租户后调用 `Tenant().ProcessProvisions` 把排队的建完。
  - `vogo_drop_tenant_partition(租户号, 表名)`：租户归档清除（`service/system/maintenance`）按数据库目录里这个租户实际有的分区（`tenancy.TenantPartitionTables`，含代码里还没登记、经 Archery 新加的表）经 `tenancy.DropTenantPartition` 逐张表调用，每张表一个短事务（删分区要独占父表）；只删已删除、已归档备份、清除时间已到的租户，平台租户 `default` 永远不删，删完最后一张时把它的空 schema 一起删掉。删表那一下（毫秒级）所有租户往这张表插入都要等（插入分区要锁父表核对分区范围），读、改、删和别的表不受影响；等锁期间排在它后面的这些语句也跟着等，所以拿不到锁 0.5 秒就放弃，下一批再删；还剩分区（含跳过的空分区）时租户不标已清除。这些前置条件记在 `public.tenant`、`public.tenant_backup_record` 里，运行账号能改这两张表，所以这道检查防的是程序走错流程，拦不住拿到运行账号的人（那样的人本来就能按任意租户号删光数据）。
  - `CALL public.vogo_sync_tenant_partitions();`：新增业务表、索引、行级安全策略或改了父表的授权（如换了运行账号名）后，由建表账号执行，给在用的和已删除还没开始清除的租户补分区并同步；每处理完一个租户提交一次，不能放在事务块里执行（存储过程因此不能带 `SET` 子句）。
- 父表启用并强制行级安全，分区不启用（2026-12-15 定）：分区约束保证一个分区里只有这个租户的行，运行账号经 search_path 只访问本租户的分区，分区上的行级安全过滤不掉任何行，却让 PostgreSQL 只肯把 leakproof 的条件当索引条件，关键字搜索的 `ILIKE`（三元组索引）、`jsonb @>`（GIN 索引）、`lower()` 这类条件在运行账号下全用不上，大租户只能全表扫（1000 万档实测：会员关键字搜索几秒，操作日志按对象查超过 60 秒；分区不启用后分别是 5 毫秒、0.1 毫秒以内）。经 `shared.<表>` 父表的查询仍受行级安全约束，只看得到 `app.tenant_id` 的行。
- 分区不启用行级安全以后，直接写别的租户的 schema 名能读到那个租户的行，所以业务代码不写租户 schema 名，也不自己算它（`tenancy.TenantSchema` 只给租户库和测试辅助包用，`repocheck` 的 `TestBusinessCodeNeverNamesTenantSchemas` 检查调用 `TenantSchema`、自己拼 `tenant_` 前缀和写内置租户的 schema 名；不按 `tenant_` 前缀认任意名字，因为很多表名也以 `tenant_` 开头）；写入别的租户号违反分区约束。
- 分区的全部表权限不会随父表自动变化，由上面的函数照抄父表；租户 schema 的权限照抄 shared。函数以建表账号的身份运行，线上的建表账号不要用超级用户。
- 按 `ctid` 删行（保留期清理）只用在不写 schema 的表名上：落到本租户的分区，`ctid` 只在一张表里唯一；经父表时不同分区会有相同的 `ctid`。
- 数据库参数：在父表上改结构要同时锁住它的全部分区（每个租户一张），`max_locks_per_transaction` 要留足：锁表容量约等于 `max_locks_per_transaction × (max_connections + max_prepared_transactions)`，几千个租户时建议设到 512（改了要重启）。整库 `pg_dump` 要同时锁住约 104 × 租户数张表，用它时按这个数设（3000 个租户、max_connections 为 100 时至少 3120）。AWS RDS 的自动备份是存储卷快照加事务日志，不受表数量影响。

## 索引、约束与查询

- 数据唯一性必须由数据库唯一约束或唯一索引兜底；前端和后端预检查只用于改善提示。
- 租户内唯一键、幂等键和关联键必须包含 `tenant_id`；多对多关系使用包含 `tenant_id` 与两端 ID 的唯一索引。
- 租户表（shared 里启用 RLS 的表）的索引第一列必须是 `tenant_id`。租户表的每条查询只看一个租户，索引不以 `tenant_id` 开头时，按这个索引取数会把别的租户的行一起扫：大租户的数据越多，其他租户越慢（例如按 `created_at` 倒序取前 20 个文件，要先扫过所有比它新的别的租户的文件）。只有按全局唯一的值查、命中的只有本租户的行时才可以例外（如按对象编号查操作日志的 GIN 索引），例外登记在 `repocheck/tenant_index_contract_test.go` 的 `tenantIndexWithoutTenantPrefix` 并写明理由。 租户表按租户分区后，每个分区只装一个租户的行，这条规则仍保留：分区表的主键和唯一索引必须包含分区键 `tenant_id`，经 `shared.` 父表的查询也按它只读一个分区。
- 关联表和子表按真实查询路径建立 `(tenant_id, parent_id)` 等组合索引；多对多关系表两端各建 `(tenant_id, 该端 ID)` 索引：唯一索引只能按排在前面的一端查，软删除表的唯一索引还只收未删除的行，而回收站恢复时要按任一端查已删除的关联。队列表优先评估 `(tenant_id, status, scheduled_at)`。
- 租户表的主键是 `(tenant_id, id)`（`repocheck/tenant_index_contract_test.go` 检查）：按 `id` 排序取前 N 条的查询（列表分页、选择框、队列领取、按 `id` 游标分批）走主键只读本租户的行。主键只建在 `id` 上时，PostgreSQL 会顺着主键按 `id` 扫，边扫边丢别的租户的行：老租户按 `id` 倒序、新租户按 `id` 正序取数时，要先扫过别的租户全部更新或更早的行；本租户占全表大半时规划器也会选这条路。条件里还有固定的等值列、而这一列能筛掉本租户大部分行时，再建 `(tenant_id, 等值列, id)` 或带 `WHERE` 的部分索引（如运行中的流程实例 `(tenant_id, id) WHERE status IN ('running','blocked')`）。
- 总数要数的只是大表里能用部分索引圈住的一小部分行、又常带关键字时，把关键字列和数据范围用到的列 `INCLUDE` 进这条部分索引，只读索引就能数准，不用封顶。trigram 索引只能找出候选行，每个命中都要回表复核，常见关键字的命中分散在整张表里，等于把表读一遍。例如流程体检在没有结束的实例里数有问题的（`flow_instance_active_idx`，`INCLUDE (title, dept_id, initiator_id, status)`）：100 万个实例、其中 17 万个在处理，按常见关键字取这些实例从读 5.9 万个数据块降到 2800 个，数据不在内存里时从 1 秒以上降到约 50 毫秒。数据范围的列（部门、发起人）缺一列，限定部门的用户就仍要回表。
- 非唯一、没有 `WHERE` 条件的 btree 索引，列是同表另一条这样的索引（含主键）的前缀时，是被覆盖的重复索引，不再建（`repocheck/tenant_index_contract_test.go` 检查）。
- 组合索引字段顺序依据等值过滤、范围过滤、排序和选择性确定；修改前后使用目标数据库的执行计划验证。
- 禁止为了“以后可能使用”批量添加索引；禁止保留完全被其他索引前缀覆盖且无独立用途的重复索引。
- 禁止索引低选择性字段作为唯一前导列，除非查询计划和实际数据分布证明有效。
- 禁止对大表执行无索引的高频关联、排序、模糊前缀 `%keyword` 搜索或锁定扫描。
- 日志、遥测、事件、队列和历史快照表必须定义保留期、分批清理策略及清理索引，禁止无限增长。清理不能留下孤儿记录（被引用的父记录随子记录一起删、等子记录清掉后再删，或清掉子记录的引用列），见[后端开发规范](backend.md)第 3.6 节。
- 慢查询优化必须提供真实参数分布下的执行计划和基线；禁止仅凭 SQL 形状猜测索引效果。
- 大表列表（日志、会员、文件、短信记录、任务执行、通知投递、流程实例等一个租户就能有几百万行的表）的后台页面接口，总数显示真实值，翻到第几页都要能用（维护人 2026-12-23 定，不设翻页上限）：
  - **总数**：和第一屏一起返回的总数只数到 `pgmodel.ListTotalCap`（10000）条（查询前调用 `pgmodel.WithCappedListTotal`，用 `pgmodel.ListTotal` 数），超过时返回 `total=10000`、`totalCapped=true`。页面这时显示「正在统计总数…」，再用同样的条件带 `exactTotal=true` 请求一次（控制器调用 `pgmodel.WithExactListTotal`），总数数全，最多数 `pgmodel.ExactListTotalTimeout`（30 秒，用数据库的 `statement_timeout`，在保存点里设、数完回滚到保存点），数不完仍返回 `totalCapped=true`，页面提示没有数完。不缓存，每次查询都重新数。
  - **翻页**：用 `pgmodel.LargePage`（只要主键时用 `LargePageKeys`）：先只取这一页的主键，再按主键取详情。它从三处里选离这一页最近的开始数：列表开头；列表末尾（请求带了 `knownTotal`）；当前页的首行或末行（请求带了 `anchorId`、`anchorIndex`）。这三个参数由请求结构嵌入 `common.LargeListQuery` 接收，控制器用 `pgmodel.WithListPosition` 传给服务。调用时把刚数出的总数一起传入（`pgmodel.ListPage`）：总数已经数准、不超过 10000 条时，先按筛选条件取出全部命中的行再排序，不会因为数据库高估命中行数而顺着时间索引把整个租户扫一遍。
  - **索引**：默认排序要有 `(tenant_id, 时间列, id)` 索引，跳过前面的行才只读索引；只有时间列时每跳一行都要回表。千万行级的表再把列表常用的筛选列和数据范围列放进 `INCLUDE`，筛选时也不用回表。1000 万行的操作日志、每页 100 条，跳到正中间从 9.5 秒降到 0.2 秒，最后一页从 30 秒降到 1 毫秒以内；按命中一半行的词搜索再跳到正中间约 1.5 秒。
  - **不适用的接口**：门户的列表不提供 `exactTotal` 和定位参数，只能翻到前 10000 条（`pgmodel.CheckPortalListPage`），免得反复触发很重的查询。导出、后台任务复用同一个列表查询时不带这些标记，总数照旧数全。
  - **封顶计数的顺序**：默认不排序；命中集中在最新数据里的筛选（带创建时间下限）可改用 `pgmodel.ListTotalInOrder` 按时间倒序数：不排序时数据库常从最旧的数据顺序扫起（1000 万档附件「最近 7 天 + 常见词」3.5 秒，按上传时间倒序 88 毫秒）。命中分散时按顺序走索引要把整个租户走一遍（同一列表不带时间范围的中频词 38 毫秒变 4 秒），所以只在附件列表带上传时间下限时用，不给所有列表默认加。
  - 新增这类大表列表时照做。
- 大数据量下各功能 SQL 的耗时用 SQL 大数据量性能测试（`scripts/vogo/perf/sqlperf.sh`，设计见 [SQL 大数据量性能测试](../design/2026-12-14-sql-performance-test.md)）检查：它采集连库测试发出的全部 SQL，到按档位造好的大库上逐条执行并判红黄绿。新加的表要在 `server/hack/tools/sqlperf/profile.yaml` 登记它的类（仓库检查会拦）；连库测试没走到的功能测不到。
- 关键字搜索（前后都带 `%` 的 `ILIKE`）一律不区分大小写，不用 GoFrame 的 `WhereLike`（生成区分大小写的 `LIKE`，`repocheck/keyword_search_test.go` 检查）；模式用 `pgmodel.LikeContains` 拼：关键字里的 `%`、`_`、`\` 按普通字符搜。大表上常搜的列建 trigram 索引（`USING gin (列 gin_trgm_ops)`，要 `public.sql` 里装的 `pg_trgm` 扩展）；同一条查询常和渠道、状态这类等值条件一起用时，把等值列放进同一个 GIN 索引（`USING gin (列 gin_trgm_ops, channel, status)`，要 `btree_gin` 扩展），在索引里一起求交，不用取出全部关键字命中再逐行回表筛；一条搜索用 OR 查几列时每一列都要有，缺一列就只能全扫。trigram 至少要 3 个字符，更短的关键字仍按顺序扫，但列表总数封顶后扫到 10000 条命中就停。100 万行的日志按用户名搜，命中 200 条时从约 200 毫秒降到 2.5 毫秒。

## SQL 性能库复用

本机千万档共用 PostgreSQL 容器 `vogo-postgres-perf`（默认 `127.0.0.1:15433`）和数据卷 `vogo-postgres-perf-data`。其中的 `vogo_deleted_test_sqlperf` 是常驻样本库，测试结束后保留。即使库名以 `vogo_deleted_test_` 开头，也不能按普通测试库清理。入口见 [sqlperf.sh](../../../scripts/vogo/perf/sqlperf.sh) 和[性能测试设计第六节](../design/2026-12-14-sql-performance-test.md#六放在哪怎么跑)。

在仓库根目录执行。先查现有容器和卷，容器已停止时用 `scripts/vogo/perf/sqlperf.sh start` 启动原容器。如果只剩卷，先确认可以挂回原卷。容器运行后可只读检查装数记录。

```bash
docker ps -a --filter 'name=^/vogo-postgres-perf$'
docker volume ls --filter 'name=^vogo-postgres-perf-data$'
docker exec vogo-postgres-perf psql -X -U postgres -d vogo_deleted_test_sqlperf \
  -c 'SELECT n, version, loaded_at FROM sqlperf_seed.dataset'
```

1. 用 `scripts/vogo/perf/sqlperf.sh tool prepare -n 10000000` 核对档位和版本。已有库匹配时直接复用。**库不存在时本命令会建库装数**，仅查询状态时用上面的只读命令。版本由 [dataset.go](../../../server/hack/tools/sqlperf/dataset.go) 对当前初始化 SQL、`test-data.sql` 和 `profile.yaml` 计算摘要。
2. SQL 变动后先用 `scripts/vogo/perf/sqlperf.sh record` 重新采集。采集时创建独立的一次性 PostgreSQL 容器，退出时只停止本次创建的容器，避免初始化和角色探测影响常驻库。采集不需要重装大库。已有当前语句时可用 `-callers` 限定调用方并用 `-name` 单独保存结果。例如复测运行环境列表可执行 `scripts/vogo/perf/sqlperf.sh tool check -callers 'runtimeEnvironmentList$' -name environment`。
3. 版本不匹配时先查实际差异。仅需增加索引等不影响已装数据的结构变更时，按授权在性能库补齐，和按当前初始化 SQL 新建的一次性库核对结构、约束、索引及样本后，才可执行 `scripts/vogo/perf/sqlperf.sh tool prepare -n 10000000 -remark`。该参数只更新标记，不会修改结构或验证数据。不可用 `-remark` 或 `-adopt` 掩盖不一致。
4. 档位、数据语义或造数规则改变，无法复用时，先说明原因、预计耗时和空间需求，得到维护人同意再重建。完成后检查装载报告中的跳表及失败批次，核对关键表行数，再执行一次同档位的 `prepare` 确认复用。未经明确授权，不执行 `-force`、`tenants -drop-big` 或 `destroy`。

普通连库测试及 `record` 采集使用一次性库。大库上的测量限于只读或回滚事务，`scenario` 等需要实际修改数据的场景使用副本。仅清理本次创建的临时库和副本，保留常驻样本库及数据卷。

## PostgreSQL 专项规范

- 租户业务表的父表启用并强制 RLS，租户分区不启用（见「租户分区」）；租户上下文必须在事务内通过受控的 `set_config`/`SET LOCAL` 设置。
- 禁止把用户输入直接写入 `search_path`、schema、表名或排序表达式；所有动态标识符必须来自服务端白名单。
- 软删除表的业务唯一性优先使用 `WHERE deleted_at IS NULL` 的部分唯一索引。
- 按部分索引查数据时，查询条件要包含索引 `WHERE` 里的每一项。PostgreSQL 从查询条件推不出索引条件，就不会用这个索引，只能扫全表。例如 `uk_tenant_domain` 只收非空域名，按域名查租户要带上 `domain <> ''`，见 `consts.TenantDomainCondition`。
- `jsonb` 只在需要结构查询、包含判断或局部更新时使用；GIN/GiST 索引必须由实际查询证明，禁止默认给所有 JSON 字段建 GIN 索引。
- UPSERT 使用参数化 `INSERT ... ON CONFLICT`，冲突目标必须对应明确的唯一约束或唯一索引。
- 禁止使用 `Raw(...).Value()` 执行 `INSERT/UPDATE/DELETE ... RETURNING`；需要返回值时使用 `Scan` 或 `Query`，不需要返回值时使用 `Exec + RowsAffected`。
- 禁止生产请求链路执行 DDL、`VACUUM FULL`、无界大批量删除或长时间持锁操作；大表清理必须分批执行。例外：恢复租户在请求里经 `tenant_partitions.sql` 的函数建租户分区（见「租户分区」），锁和范围由函数限定；建租户、清除租户建删分区分别在后台任务和定时任务里做，不在请求链路上。
- 生产新增大表索引必须评估普通 `CREATE INDEX` 的锁影响；需要并发创建时使用独立、不可包在事务中的 `CREATE INDEX CONCURRENTLY` 流程。

## MySQL 专项规范

- 业务表统一使用 `InnoDB`；禁止使用 `MyISAM` 等非事务存储引擎承载业务数据。
- 字符集统一显式使用 `utf8mb4` 并选择符合业务比较语义的 collation；禁止使用含义可能变化的 `utf8` 别名或已弃用的 `utf8mb3`。
- MySQL 必须启用严格 SQL 模式；禁止依赖静默截断、越界修正、非法日期或零日期写入。
- MySQL 目标版本必须实际支持并执行 `CHECK` 约束；禁止在旧版本中把仅解析但未执行的 `CHECK` 当作完整性保障。
- MySQL 不提供 PostgreSQL 等价的 RLS；所有租户查询和写入必须由代码显式带 `tenant_id`，并由集成测试验证隔离。
- MySQL 不支持 PostgreSQL 式部分索引；软删除唯一性必须使用经验证的生成列/函数索引方案或重新设计唯一键。
- 禁止假设 `(tenant_id, business_key, deleted_at)` 能约束软删除表的活动记录唯一性；唯一索引通常允许多个 `NULL`。
- 禁止使用 `REPLACE INTO`，避免其替换语义引起删除再插入、审计字段重置或关联状态丢失。
- 禁止使用 `INSERT IGNORE`、`UPDATE IGNORE` 隐藏重复键、截断、越界或数据转换错误；必须显式处理预期错误。
- `INSERT ... ON DUPLICATE KEY UPDATE` 只允许依赖明确的唯一键使用，并测试其 `RowsAffected` 为 0/1/2 时的业务语义。
- 编码、Token ID、哈希和幂等键必须使用大小写敏感或二进制比较语义；禁止依赖默认不区分大小写 collation 判断安全标识相等。
- 禁止使用无索引范围条件执行 `SELECT ... FOR UPDATE` 或批量更新，避免扩大行锁、间隙锁和死锁范围。
- 生产 DDL 必须先确认目标 MySQL 版本的 `ALGORITHM`、`LOCK`、是否重建表及磁盘空间需求；禁止未经验证直接在大表执行 `ALTER TABLE`。

## Raw SQL 使用边界

默认使用 ORM。仅以下场景允许 Raw SQL：

- PostgreSQL/MySQL 专有能力、参数化 UPSERT、CTE、窗口函数和复杂聚合。
- 多租户 `set_config`、`search_path`、schema 切换、RLS 和跨 schema 操作。
- 分布式锁、租约、节点调度、动态建表、备份恢复和批量迁移。
- ORM 难以正确表达且有测试覆盖的复杂权限过滤或批处理。

Raw SQL 必须满足：

- 封装成小函数或集中方法，SQL 与业务编排分离。
- 使用参数绑定；动态标识符必须经过固定白名单映射。
- 事务内显式绑定传入的 `tx`，并保留租户、数据范围和软删除条件。
- 对关键 SQL、影响行数、并发边界及两种方言差异编写测试。
- 禁止散落长 SQL、复制多份同义 SQL 或通过字符串拼接复用 SQL 片段。

## 部署前数据库要满足的条件

上线或新建环境前，按下面逐条确认；用建表账号连上目标库执行文末的自检 SQL，有「不通过」的先处理。

- **版本**：PostgreSQL 17 及以上，本地和一次性测试库是 18.7。
- **扩展**：`public.sql` 开头安装 `pg_trgm`（关键字模糊搜索的 trigram 索引）和 `btree_gin`（关键字和等值筛选合成一个 GIN 索引，2026-12-15 维护人定）。两个都是 PostgreSQL 自带的附加模块，13 起是可信扩展：对本库有 CREATE 权限的账号就能装，不需要超级用户。装不上时初始化 SQL 在第一句就报错停下。

  | 部署方式 | 要求 |
  | --- | --- |
  | 自建 | 装官方附加模块包（部分 Linux 发行版要单独装 `postgresql-contrib`；官方 Docker 镜像已带） |
  | AWS RDS、Aurora | 对本库有 CREATE 权限即可；参数 `rds.allowed_extensions` 被收窄过时要包含这两个（默认全部放行） |
  | Azure 灵活服务器 | 先在服务器参数 `azure.extensions` 里放行这两个，再用管理员账号（`azure_pg_admin` 角色）执行 |
  | Google Cloud SQL | 用有 `cloudsqlsuperuser` 角色的账号执行（默认管理员账号有） |
  | 阿里云、腾讯云、华为云 | 用实例的高权限（管理员）账号执行；普通账号能否安装没有核实，上线前实际执行一次确认 |

- **账号**：建表账号执行初始化 SQL，一直保留本库的 CREATE 权限（每个租户建一个 schema），是 shared 下父表的属主，不用超级用户；执行顺序、分区函数和运行账号的要求见 [租户分区设计](../design/2026-12-14-tenant-partitions.md) 第六节。
- **参数**：`max_locks_per_transaction` 建议 512（在父表上改结构要同时锁住所有分区）。这是静态参数，改了要重启，最好建实例时就设好。

自检 SQL（每行一项，结果列出「通过」或原因）：

```sql
SELECT 'PostgreSQL 版本 ≥ 17' AS 检查项,
       CASE WHEN current_setting('server_version_num')::int >= 170000 THEN '通过' ELSE '不通过：' || current_setting('server_version') END AS 结果
UNION ALL
SELECT '扩展 ' || e.name || ' 可安装', CASE WHEN a.name IS NOT NULL THEN '通过' ELSE '不通过：实例上没有这个扩展' END
  FROM (VALUES ('pg_trgm'), ('btree_gin')) AS e(name) LEFT JOIN pg_available_extensions a ON a.name = e.name
UNION ALL
SELECT '当前账号对本库有 CREATE 权限', CASE WHEN has_database_privilege(current_database(), 'CREATE') THEN '通过' ELSE '不通过' END
UNION ALL
SELECT 'max_locks_per_transaction ≥ 512',
       CASE WHEN current_setting('max_locks_per_transaction')::int >= 512 THEN '通过' ELSE '不通过：现在是 ' || current_setting('max_locks_per_transaction') END;
```

「可安装」只说明实例上有这个扩展；Azure 上还要确认已经放行，云上用普通账号时以实际执行 `CREATE EXTENSION` 为准。

## 初始化 SQL、结构变更与验证

- `server/manifest/sql/` 只维护 PostgreSQL 当前初始化，分四类，执行人不同（`repocheck` 的 `TestInitSQLSeparatesSchemaFromAccounts` 检查）：
  - `public.sql`、`tenant_partitions.sql`、`shared.sql`：表、索引、约束、RLS 策略、租户分区函数和种子数据。由建表账号（线上是 Archery 等平台用的账号）依次执行，不出现任何数据库账号名、`GRANT`、`ALTER DEFAULT PRIVILEGES` 或 `DO` 语句块；`public.sql`、`shared.sql` 也不出现 `REVOKE`，`tenant_partitions.sql` 只把函数默认的执行权限从 `PUBLIC` 收回。`tenant_partitions.sql` 的函数以建表账号的身份建删分区，所以建表账号要一直保留本库的 `CREATE` 权限（每个租户建一个 schema），shared 下的父表也都要归它所有（挂分区、摘分区要求父表属主）；开发库和测试库的建表账号是超级用户，可视化建表建出的、归 `vogo_schema_owner` 所有的表也能挂分区。`shared.sql` 开头的 `set_config('app.tenant_id', 'default', false)` 要和后面的种子数据在同一个连接里执行：租户表强制启用 RLS，连表的属主写入也要求当前租户是 `default`。
  - `roles.sql`：线上唯一的运行账号 `vogo_app` 和它的授权（含两个分区函数的执行权限）。建完表后由运维用超级用户执行一次；账号名可以换成运维的命名，换名时一并改 `database.default.user`。PostgreSQL 的 `GRANT ... ON ALL TABLES` 只管执行时已有的表，所以它还对现有表的属主设了默认权限（`ALTER DEFAULT PRIVILEGES FOR ROLE`），以后建的表自动授权；换了建表账号时，对新账号也执行一次这两句。
  - `devtool.sql`：开发环境的可视化建表账号 `vogo_ddl`、`vogo_schema_owner` 和受控建表函数。代码生成在生产模式禁用，线上不执行；开发库和测试库在 `roles.sql` 之后执行。
- 同目录的 `test-data.sql`、`test-data-cleanup.sql` 用于后台手工测试和一次性库的接口巡检。普通建库和打包都不执行。性能工具首次装载大库时额外执行 `test-data.sql` 作为造数样本。用法、账号和覆盖范围见[手工测试数据](test-data.md)，表结构或种子变化时同步更新这两个文件。
- 禁止在初始化 SQL 中加入 `DROP SCHEMA`、`DROP TABLE`、`TRUNCATE` 等破坏性清理语句；数据库清理由人工执行。唯一的例外是 `tenant_partitions.sql` 里清除租户的函数体（运行时删到期租户的分区和空 schema），初始化本身不删任何东西（`TestInitSQLDoesNotDestroyExistingDatabaseObjects` 检查）。
- 禁止在同一 SQL 文件混写 PostgreSQL 与 MySQL 方言；未来引入 MySQL 时必须使用独立目录和独立结构契约测试。
- 禁止只修改运行中的本地数据库；表结构变化必须同步初始化 SQL、主键、租户字段、RLS、索引、唯一约束、`CHECK`、字段注释、种子及测试。
- 禁止在生产请求链路自动执行未经审查的结构迁移；生产 DDL 必须先评估锁、表重写、WAL/binlog、复制延迟、磁盘和回滚方案。
- 表结构确定并应用到本地数据库后才能执行 `gf gen dao`；禁止手工修改 `dao/do/entity` 生成代码。
- 开发库（`vogo`）由维护人自己删库重建，代码代理不对它执行写操作，也不写开发库同步脚本。普通连库测试、结构验证和 `gf gen dao` 连按当前 `public.sql`、`tenant_partitions.sql`、`shared.sql`、`roles.sql`、`devtool.sql` 新建的一次性库（命名 `vogo_deleted_test_<用途>`），用完删除。大数据量性能测试遵循 [SQL 性能库复用](#sql-性能库复用)。
- 生成代码的列顺序和字段注释取自所连的库，本地库必须与初始化 SQL 完全一致，否则别人对新建的库重新生成时会出现无关改动：
  - 新增列写在 `CREATE TABLE` 的末尾，与本地执行 `ALTER TABLE ... ADD COLUMN` 后的位置一致；
  - 修改字段注释时，本地库同步执行同样的 `COMMENT ON COLUMN`；
  - 无法确认本地库与初始化 SQL 一致时，连接按当前 `public.sql`、`tenant_partitions.sql`、`shared.sql`、`roles.sql`、`devtool.sql` 新建的库执行 `gf gen dao`。`gf gen dao` 只列父表、跳过分区，生成的代码与分区无关。
- 结构变更至少验证：非破坏性初始化、当前结构一致、租户隔离、唯一/幂等约束、事务回滚、并发行为、执行计划和强关系孤儿检查。
- 涉及 PostgreSQL/MySQL 兼容时必须分别在真实目标引擎运行集成测试；禁止以 SQLite、Mock 或单一方言测试代替兼容性验证。
