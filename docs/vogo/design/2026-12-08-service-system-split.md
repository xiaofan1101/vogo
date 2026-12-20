# `service/system` 拆包方案

> 本文保留拆包前的接收者、备选方案和当时的验证命令，便于复核决策。当前服务实例使用 [New 和 Default](../development/backend-service-boundaries.md#服务实例)，对应角色、菜单、认证、附件的类型为各包的 `Service`，用户为 `user.UserService`。当前控制器按资源调用 `NewV1()`，路由见 [router/admin](../../../apps/server/internal/router/admin/)。

日期：2026-12-08 状态：方案待定，代码未改 基线：`feat/goframe` 的 `da449660f`

> 2026-12-10 补记：已实施，现状见 [设计方案索引](README.md)。

## 0. 先读这里

**结论**：`apps/server/internal/service/system` 顶层这一个 Go 包（下文叫「根包」）拆成 18 个子包，根目录最后只留测试文件。用脚本对拆分后的依赖逐条核对过，18 个子包之间没有导入循环。迁移分 9 步：第 0 步只在根包里整理，不搬目录；第 1～8 步每步把几个子包搬出去。每一步都能单独编译、单独跑测试。

**为什么不能按文件名前缀直接搬**：按文件算，106 个文件里有 61 个互相引用，形成一个环（见 2.2），按文件整体搬一定会出现导入循环。按函数算，引用关系里一个环都没有。环是因为同一个文件里放了不同层次的函数，比如 `user.go` 里既有用户增删改，也有「平台超级管理员不能被删光」这类被角色、身份源、在线会话共同调用的保护函数。所以先在根包里把这些函数挪到对应文件（第 0 步，约 17 个文件要拆，14 个方法要改挂，见 3.4），之后每个文件只属于一个子包，第 1～8 步就只是整文件搬目录、改包名、改导出名和改导入。

**要你定的事**（详细说明见第 8 节，每条都写了背景、选项和我的建议）：

1. 18 个子包的名字（都是我拟的）。
2. 三处合并：部门、岗位、员工合成 `org`；登录日志、操作日志合成 `auditlog`；附件和存储配置分成 `attachment`、`storage` 两个包，还是合成一个。
3. 当前操作人的数据范围、字段权限、权限码这类查询（现在挂在 `Role()`、`Menu()` 上）搬到 `access` 以后，写成包级函数，还是另起一个单例。
4. 拆包后根目录的去留：只留测试（我的建议），还是彻底清空、把测试挪到别处。
5. 迁移按每小步一个提交（第 0 步分 0a～0e，共 13 小步），还是合并成更少的提交。

下文的「子包」只指本方案新建的 18 个包；`config`、`exporttask`、`menuseed`、`platformmenu`、`recycle` 这五个已有的叫「现有子包」。

## 1. 现状与目标

### 1.1 现状数字

| 项 | 数 | 来源 |
| --- | --: | --- |
| 根包非测试文件 | 106 个，25,873 行 | `wc -l`，不含现有子包 |
| 根包测试文件 | 180 个，24,725 行 | 同上 |
| 根包顶层声明（函数、方法、类型、变量、常量） | 1,464 个 | go/types 统计 |
| 根包内部的符号引用 | 3,340 条 | 同上，只算引用根包自己顶层声明的 |
| 导入根包的包 | 27 个（26 个有正式代码引用，另 1 个是外部测试包 `system_test`） | 同上 |
| 导入根包的文件（根包以外） | 166 个 | `rg` |

现有子包里，`config`、`menuseed`、`platformmenu` 被根包导入（在下层）；`exporttask`、`recycle` 导入根包（在上层）。

### 1.2 目标

- 根包按业务拆成若干子包，每个子包职责单一，子包之间单向依赖。
- 行为不变：接口路径、Req/Res、权限码、前端、数据库结构、i18n 编码都不改。
- 遵守项目约束：分层 `api -> controller -> service -> dao`；不留转发层、旧名别名或兼容包装（根目录 AGENTS.md「全新开发，不做历史兼容」，以及 [服务包边界](../development/backend-service-boundaries.md) 里「不存在为维持根包调用方式而保留的包装函数」）。

### 1.3 不做的事

- 不改 `dao/do/entity`，不跑 `gf gen dao`。
- 不改 `api/admin/system`、路由路径、菜单 SQL。
- 不顺手重写业务逻辑；第 0 步只挪位置、改接收者、换掉几个一行的小工具函数（见 3.5）。
- 不处理 `controller/admin/monitor` 调 `service/system` 这类模块对不齐的问题（见 7.4），只列出来。

## 2. 怎么分析的、发现了什么

### 2.1 方法

用 `golang.org/x/tools/go/packages` 加载整个 `apps/server` 模块（含测试），用 go/types 的 `Uses` 表找出：

1. 根包每个顶层声明引用了根包里哪些别的顶层声明（结构体字段算到所属类型上，方法算到 `类型.方法`）；
2. 根包以外每个包用了根包的哪些符号；
3. 根包每个测试文件用了哪些正式代码符号、哪些别的测试文件里的辅助函数。

然后给每个声明指定一个目标子包，算出子包之间的依赖图，检查环、检查方法是否和接收者类型在同一个包、统计哪些未导出符号会被别的子包用到（要改成导出）。按这个方法试算了 6 轮，最后一轮 0 个环、0 条越层引用。脚本和中间数据放在共享笔记目录 `side-session-notes/local_7882e682-.../service-system-split-analysis/`（仓库外，没入库），可以照着复算。

脚本看不到的依赖：通过接口动态分派的调用、反射、SQL 字符串里的表名。根包里的接口实现和构造点都在同一个子包里，构造是显式引用，脚本能看到；动态部分列在第 7 节第 6 条。

### 2.2 发现

1. **按文件看，61 个文件在同一个强连通分量里**（互相直接或间接引用），另外三对文件各自成环：`attachment_chunk`↔`attachment_chunk_merge`、`dict_data`↔`dict_options`、`identity_dispatcher`↔`identity_worker`（这三对拆分后都在同一个子包里，不碍事）。
2. **按函数看，1,464 个声明之间没有环**（除了函数自己递归调用自己）。所以只要把放错层次的函数挪开，就能拆成单向依赖。
3. **大家导入根包，主要是为了少数几个「权限读取」函数**：`Role().CurrentDataScope`、`Role().CurrentFieldPolicy`、`Menu().HasAnyAccessCode`、`RequireAccessCode`、`ApplyDataScopeModelCondition`。其中 agentmanager、content、diagnostic、flowcenter 只用这几个函数（agentmanager 另用一个分批删除工具，见 3.5）；configcenter、jobcenter、monitor、notification 等也主要用它们。这些函数拆分后进入 `access`，前面四个包以后只导入 `access`。
4. **方法挂错了接收者**：数据范围、字段权限是「当前操作人能看什么」，却挂在角色服务 `sRole` 上，写在 `data_scope.go`、`field_permission.go` 里；权限码查询挂在菜单服务 `sMenu` 上；密码哈希挂在登录服务 `sAuth` 上。Go 要求方法和接收者类型在同一个包，不改挂就拆不开（见 3.4）。
5. **测试**：180 个测试文件里，有 8 个测试辅助函数被 5～15 个测试文件共用（如 `insertScopedRole` 被 15 个文件用），29 个测试按路径读源码或从相对目录递归扫描（如 `sourcecheck.Read(t, "user.go")`、`filepath.WalkDir("../..")`），这些在搬家时都要跟着改（见 4.6）。

## 3. 子包划分

### 3.0 拆分后的目录结构

文件名先保持不变，便于和 3.3 逐行对照；带 `*` 的是第 0 步新建的文件，装从别的文件挪来的声明（来源见 3.3）。`auth_security.go`、`id_string.go`、`tree_build.go` 三个文件的内容全部挪走，文件删除。行数是估算，测试文件数按附录 B。

```text
apps/server/internal/service/system/
├── *_test.go            根测试包：14 个跨子包契约测试 + main_test.go，无正式代码
│
│   ── 第 0 层 ──
├── csvio/                CSV 导入导出，约 447 行，1 个文件，1 个测试文件
│   ├── csv.go
│   └── *_test.go
├── credential/           密码与二次验证，约 851 行，10 个文件，2 个测试文件
│   ├── account_mfa.go
│   ├── auth_password_slots.go
│   ├── login_rate.go *
│   ├── mfa_shared.go
│   ├── operator_verify.go
│   ├── password_expiry.go
│   ├── password_history.go
│   ├── password_policy.go *
│   ├── temporary_password.go
│   ├── verify_rate.go
│   └── *_test.go
│   ── 第 1 层 ──
├── access/               当前操作人的权限读取，约 2,104 行，11 个文件，6 个测试文件
│   ├── access_code.go *
│   ├── account_status.go *
│   ├── data_scope.go
│   ├── data_scope_coverage.go
│   ├── field_permission.go
│   ├── field_permission_export.go
│   ├── field_permission_guard.go
│   ├── field_permission_set.go *
│   ├── field_permission_sources.go
│   ├── menu_effective.go
│   ├── platform_permission.go
│   └── *_test.go
│   ── 第 2 层 ──
├── attachment/           附件与对象存储，约 4,256 行，13 个文件，22 个测试文件
│   ├── attachment.go
│   ├── attachment_antivirus.go
│   ├── attachment_archive.go
│   ├── attachment_chunk.go
│   ├── attachment_chunk_cleanup.go
│   ├── attachment_chunk_merge.go
│   ├── attachment_content.go
│   ├── attachment_purge_access.go
│   ├── attachment_references.go
│   ├── attachment_secure.go
│   ├── deleted_attachment.go
│   ├── object_storage.go
│   ├── storage_store.go *
│   └── *_test.go
├── auditlog/             登录日志、操作日志，约 857 行，7 个文件，10 个测试文件
│   ├── auth_lock.go
│   ├── log_batches.go *
│   ├── login_alert.go
│   ├── login_log.go
│   ├── oper_log.go
│   ├── oper_log_tenant_activity.go
│   ├── oper_log_title.go
│   └── *_test.go
├── dict/                 字典，约 1,064 行，6 个文件，5 个测试文件
│   ├── dict_builtin.go
│   ├── dict_data.go
│   ├── dict_options.go
│   ├── dict_text.go
│   ├── dict_transfer.go
│   ├── dict_type.go
│   └── *_test.go
├── openapi/              开放 API，约 1,111 行，5 个文件，5 个测试文件
│   ├── open_api_access.go
│   ├── open_api_gate.go
│   ├── open_api_integrity.go
│   ├── open_api_management.go
│   ├── open_api_permission.go
│   └── *_test.go
│   ── 第 3 层 ──
├── gallery/              图库与锁屏，约 497 行，2 个文件，2 个测试文件
│   ├── gallery.go
│   ├── lock_screen.go
│   └── *_test.go
├── guard/                账号与授权变更守卫，约 1,644 行，7 个文件，1 个测试文件
│   ├── account_field_timeline.go
│   ├── admin_protection.go
│   ├── directory_guard.go *
│   ├── grant_scope.go
│   ├── role_assignment.go *
│   ├── role_grant_effects.go
│   ├── super_admin_protection.go *
│   └── *_test.go
├── maintenance/          定时维护，约 722 行，1 个文件，3 个测试文件
│   ├── database_maintenance.go
│   └── *_test.go
├── storage/              存储配置与迁移，约 1,150 行，5 个文件，4 个测试文件
│   ├── object_presign.go
│   ├── storage_config.go
│   ├── storage_config_backup.go
│   ├── storage_migration.go
│   ├── storage_probe.go
│   └── *_test.go
│   ── 第 4 层 ──
├── menu/                 菜单，约 956 行，3 个文件，10 个测试文件
│   ├── menu.go
│   ├── menu_move.go
│   ├── menu_ownership.go
│   └── *_test.go
├── session/              后台会话与在线用户，约 776 行，3 个文件，2 个测试文件
│   ├── admin_stream_session.go
│   ├── online.go
│   ├── session_version.go
│   └── *_test.go
│   ── 第 5 层 ──
├── auth/                 后台登录，约 950 行，6 个文件，8 个测试文件
│   ├── admin_ip_allowlist.go
│   ├── auth.go
│   ├── auth_captcha.go
│   ├── auth_mfa.go
│   ├── auth_password_reset.go
│   ├── auth_unlock.go
│   └── *_test.go
├── org/                  部门、岗位、员工，约 1,169 行，5 个文件，5 个测试文件
│   ├── dept.go
│   ├── dept_capacity.go
│   ├── employee.go
│   ├── employee_account.go
│   ├── post.go
│   └── *_test.go
│   ── 第 6 层 ──
├── identity/             企业身份源，约 3,293 行，15 个文件，26 个测试文件
│   ├── identity_account_scope.go
│   ├── identity_callback.go
│   ├── identity_dispatcher.go
│   ├── identity_employee.go
│   ├── identity_federation.go
│   ├── identity_hr.go
│   ├── identity_login.go
│   ├── identity_login_name.go
│   ├── identity_organization.go
│   ├── identity_organization_units.go
│   ├── identity_source.go
│   ├── identity_source_delete.go
│   ├── identity_sync.go
│   ├── identity_sync_item.go
│   ├── identity_worker.go
│   └── *_test.go
├── role/                 角色，约 1,365 行，5 个文件，20 个测试文件
│   ├── role.go
│   ├── role_identity_mapping_guard.go
│   ├── role_members.go
│   ├── role_permissions.go
│   ├── role_scope_preview.go
│   └── *_test.go
├── user/                 用户，约 2,542 行，8 个文件，33 个测试文件
│   ├── account_mfa_reset.go
│   ├── account_mfa_self.go
│   ├── account_remark.go
│   ├── list_filter.go
│   ├── user.go
│   ├── user_avatar.go
│   ├── user_import.go
│   ├── user_preferences.go
│   └── *_test.go
│   ── 现有子包（不动） ──
├── config/               现有：运行配置（在所有子包之下）
├── menuseed/             现有：菜单种子
├── platformmenu/         现有：平台菜单
├── exporttask/           现有：异步导出（在所有子包之上）
└── recycle/              现有：删除数据恢复与清除（在所有子包之上）

system 以外的改动（3.5）：
apps/server/internal/
├── pgmodel/                 + DeleteInBatchesWithinBudget、RequireAffected（原 requireAllRowsAffected）
├── utility/tree/            新建：buildTreeByParent
├── utility/batchids/        + SameSet、Strings、Contains（原 sameInt64Set、stringifyInt64Slice、containsInt64）
└── test/bizfixture/     + 8 个共用测试夹具（4.6）
```

### 3.1 总览

层次从下往上编号，0 层不依赖任何子包；每个子包只依赖层号比它小的子包。「文件」是拆分后的非测试文件数，与 3.0 的目录树一致。「约行数」是把每个文件的行数按其中声明的行数比例分摊到各子包后的估算，合计等于 25,873。

| 层 | 子包 | 管什么 | 文件 | 约行数 | 直接依赖的子包 | 包外主要调用方 |
| --: | --- | --- | --: | --: | --- | --- |
| 0 | `csvio` | CSV 导入解析、导出下载写出、并发槽 | 1 | 447 | — | member、exporttask |
| 0 | `credential` | 密码策略、哈希、历史、过期，临时密码，密码校验并发槽与限流，二次验证密钥与恢复码，敏感操作复核 | 10 | 851 | — | member、tenant、encryption、middleware |
| 1 | `access` | 当前操作人的权限读取：数据范围、字段权限、权限码、平台权限保护，账号与角色是否生效 | 11 | 2,104 | csvio | 中间件和十几个业务服务 |
| 2 | `openapi` | 开放 API 管理、调用鉴权、权限码目录 | 5 | 1,111 | access | configcenter、jobcenter、middleware、tenant/backup |
| 2 | `auditlog` | 登录日志（含登录失败计数、异地登录提醒）、操作日志 | 7 | 857 | access | monitor controller、middleware、member、exporttask |
| 2 | `dict` | 字典类型与字典数据 | 6 | 1,064 | access | system controller、recycle、tenant/backup |
| 2 | `attachment` | 附件上传下载、分片、归档、删除队列，对象存储客户端，存储配置的读取 | 13 | 4,256 | access、csvio | common controller、member、cron、exporttask、recycle、backup |
| 3 | `guard` | 账号与授权变更的守卫：操作人授权上限、内置管理员保护、平台超管保护、目录托管账号保护、角色可分配性、账号配额 | 7 | 1,644 | access、openapi | recycle、encryption、logforward |
| 3 | `storage` | 存储配置管理、存储迁移、连通性探测、备份存储目标 | 5 | 1,150 | access、attachment | system controller、cron、tenant/backup |
| 3 | `gallery` | 图库与锁屏背景 | 2 | 497 | attachment | system controller |
| 3 | `maintenance` | 数据保留清理、孤儿数据扫描、租户清除等定时维护 | 1 | 722 | attachment、openapi | cron、exporttask |
| 4 | `session` | 后台会话版本号、在线会话缓存、在线列表与踢下线 | 3 | 776 | access、guard | middleware、monitor/common/jobcenter controller、member、notification、tenant |
| 4 | `menu` | 菜单管理 | 3 | 956 | access、guard | system controller |
| 5 | `org` | 部门、岗位、员工档案 | 5 | 1,169 | access、guard、session | system controller、recycle、tenant |
| 5 | `auth` | 后台登录、登录验证码、登录二次验证、找回密码、解锁屏、后台 IP 白名单 | 6 | 950 | access、auditlog、credential、session | common controller、middleware、member |
| 6 | `role` | 角色管理、成员、权限工作台、范围预览 | 5 | 1,365 | access、guard、openapi、org、session | system controller、recycle |
| 6 | `user` | 用户管理、个人资料、头像、导入导出、偏好、本人二次验证 | 8 | 2,542 | access、attachment、auditlog、credential、csvio、guard、org、session | system controller、member、tenant、notification、exporttask |
| 6 | `identity` | 企业身份源：配置、登录、联邦、组织与员工同步、同步工作器 | 15 | 3,293 | access、auditlog、auth、credential、guard、org、session | cmd、common/system controller、tenant/backup |

最大的两个子包是 `attachment`（约 4,256 行）和 `identity`（约 3,293 行），都只管一个业务；拆分前根包是 25,873 行。

### 3.2 依赖方向

箭头从使用方指向被使用方，只画去掉传递边以后的边（比如 `user` 也直接用 `access`，但 `user → org → … → access` 已经能到，就不画）。

```mermaid
graph BT
  access --> csvio
  attachment --> access
  auditlog --> access
  dict --> access
  openapi --> access
  gallery --> attachment
  storage --> attachment
  maintenance --> attachment
  maintenance --> openapi
  guard --> openapi
  menu --> guard
  session --> guard
  org --> session
  auth --> session
  auth --> auditlog
  auth --> credential
  role --> org
  user --> org
  user --> attachment
  user --> auditlog
  user --> credential
  identity --> auth
  identity --> org
```

现有子包的位置：`config`、`menuseed`、`platformmenu` 在所有子包之下，照旧被导入；`exporttask`、`recycle` 在所有子包之上，改成导入具体子包（见 4.5）。根包以外的包只会从「导入根包」变成「导入若干子包」，每个子包的导入都是原根包导入的子集，所以不会和包外产生新的循环。

几个看起来反直觉的方向，原因是：

- `session` 在 `guard` 之上：在线列表的「踢下线」要先检查操作人能不能管这个账号（`ensureAccountManageableTx`）。会话版本号本身不依赖 `guard`，但两者在同一文件同一服务里，拆成两个包收益不大。
- `identity` 不依赖 `user` 和 `role`：身份源同步要用的「账号配额」「角色可分配」「平台超管保护」都下沉到 `guard`，所以 `identity` 和 `user`、`role` 是平级的。
- `access` 不依赖 `role`、`menu`：数据范围、字段权限、权限码读取改挂到 `access` 以后，`access` 只查表，不再经过角色服务或菜单服务。

### 3.3 每个文件的去向

「整文件搬入」指文件改个 `package` 声明、改导入就搬过去。「其余搬入；拆出到……」指第 0 步先把列出的声明挪到别的文件，剩下的部分搬入本包。符号名是现在的名字；被别的子包用到的未导出名字要改成导出名，清单见附录 A。

#### csvio

| 文件     | 行数 | 处理       |
| -------- | ---: | ---------- |
| `csv.go` |  447 | 整文件搬入 |

#### credential

| 文件                     | 行数 | 处理       |
| ------------------------ | ---: | ---------- |
| `account_mfa.go`         |  146 | 整文件搬入 |
| `auth_password_slots.go` |  112 | 整文件搬入 |
| `mfa_shared.go`          |  143 | 整文件搬入 |
| `operator_verify.go`     |   55 | 整文件搬入 |
| `password_expiry.go`     |   30 | 整文件搬入 |
| `password_history.go`    |  114 | 整文件搬入 |
| `temporary_password.go`  |   63 | 整文件搬入 |
| `verify_rate.go`         |   49 | 整文件搬入 |

#### access

| 文件 | 行数 | 处理 |
| --- | --: | --- |
| `data_scope.go` | 754 | 方法从 sRole 改挂到 access（见 3.4） |
| `data_scope_coverage.go` | 45 | 整文件搬入 |
| `field_permission.go` | 116 | 方法从 sRole 改挂到 access（见 3.4） |
| `field_permission_export.go` | 140 | 整文件搬入 |
| `field_permission_guard.go` | 245 | 整文件搬入 |
| `field_permission_sources.go` | 171 | init 里三条注册拆开：system:user → user，system:dept → org，system:attachment → attachment（见 3.7） |
| `menu_effective.go` | 99 | 整文件搬入 |
| `platform_permission.go` | 126 | 整文件搬入 |

#### openapi

| 文件                     | 行数 | 处理       |
| ------------------------ | ---: | ---------- |
| `open_api_access.go`     |  154 | 整文件搬入 |
| `open_api_gate.go`       |  197 | 整文件搬入 |
| `open_api_integrity.go`  |   27 | 整文件搬入 |
| `open_api_management.go` |  558 | 整文件搬入 |
| `open_api_permission.go` |  167 | 整文件搬入 |

#### guard

| 文件                        | 行数 | 处理       |
| --------------------------- | ---: | ---------- |
| `account_field_timeline.go` |  195 | 整文件搬入 |
| `admin_protection.go`       |  410 | 整文件搬入 |
| `grant_scope.go`            |  353 | 整文件搬入 |
| `role_grant_effects.go`     |  462 | 整文件搬入 |

#### auditlog

| 文件                          | 行数 | 处理       |
| ----------------------------- | ---: | ---------- |
| `auth_lock.go`                |   94 | 整文件搬入 |
| `login_alert.go`              |   96 | 整文件搬入 |
| `login_log.go`                |  286 | 整文件搬入 |
| `oper_log.go`                 |  145 | 整文件搬入 |
| `oper_log_tenant_activity.go` |   73 | 整文件搬入 |
| `oper_log_title.go`           |  125 | 整文件搬入 |

#### dict

| 文件               | 行数 | 处理                                                     |
| ------------------ | ---: | -------------------------------------------------------- |
| `dict_builtin.go`  |  116 | 其余搬入；拆出到 pgmodel（包外）：requireAllRowsAffected |
| `dict_data.go`     |  233 | 整文件搬入                                               |
| `dict_options.go`  |  242 | 整文件搬入                                               |
| `dict_text.go`     |   22 | 整文件搬入                                               |
| `dict_transfer.go` |  210 | 整文件搬入                                               |
| `dict_type.go`     |  254 | 整文件搬入                                               |

#### attachment

| 文件                          | 行数 | 处理       |
| ----------------------------- | ---: | ---------- |
| `attachment.go`               | 1546 | 整文件搬入 |
| `attachment_antivirus.go`     |   79 | 整文件搬入 |
| `attachment_archive.go`       |  229 | 整文件搬入 |
| `attachment_chunk.go`         |  728 | 整文件搬入 |
| `attachment_chunk_cleanup.go` |   56 | 整文件搬入 |
| `attachment_chunk_merge.go`   |  533 | 整文件搬入 |
| `attachment_content.go`       |  107 | 整文件搬入 |
| `attachment_purge_access.go`  |   65 | 整文件搬入 |
| `attachment_references.go`    |   97 | 整文件搬入 |
| `attachment_secure.go`        |  418 | 整文件搬入 |
| `deleted_attachment.go`       |  147 | 整文件搬入 |
| `object_storage.go`           |  127 | 整文件搬入 |

#### storage

| 文件 | 行数 | 处理 |
| --- | --: | --- |
| `object_presign.go` | 50 | 整文件搬入 |
| `storage_config.go` | 427 | 其余搬入；拆出到 attachment：decodeStorageConfig, defaultStorageConfig, loadStorageConfig, markStorageConfigInUseTx, sameStorageLocation, storageConfigIdFromRef, storageCredentialRef, storageCredentialRefPrefix, storageSecretPurpose, storageSecretTenant, type storageConfig, type storageConfigRow |
| `storage_config_backup.go` | 137 | 整文件搬入 |
| `storage_migration.go` | 557 | 其余搬入；拆出到 attachment：storageMigrationTextParams |
| `storage_probe.go` | 103 | 其余搬入；拆出到 attachment：storageProbeReasonMaxRunes |

#### gallery

| 文件             | 行数 | 处理       |
| ---------------- | ---: | ---------- |
| `gallery.go`     |  275 | 整文件搬入 |
| `lock_screen.go` |  222 | 整文件搬入 |

#### maintenance

| 文件 | 行数 | 处理 |
| --- | --: | --- |
| `database_maintenance.go` | 784 | 其余搬入；拆出到 pgmodel（包外）：DeleteInBatchesWithinBudget<br>拆出到 auditlog：deleteLogsInIDBatches, logDeleteBatchSize, type logIDRange<br>拆出到 openapi：formatOrphanCount, orphanScanRowLimit |

#### session

| 文件                      | 行数 | 处理       |
| ------------------------- | ---: | ---------- |
| `admin_stream_session.go` |   18 | 整文件搬入 |
| `online.go`               |  529 | 整文件搬入 |
| `session_version.go`      |  213 | 整文件搬入 |

#### menu

| 文件 | 行数 | 处理 |
| --- | --: | --- |
| `menu.go` | 887 | 其余搬入；改挂或拆出到 access：RequireAccessCode, RoleIdsForUserTx, hasPlatformSuperRoleCode, menuTypeButton, roleCodesForIds, roleCodesForIdsModel, roleCodesForIdsTx, roleIdsForUser, roleIdsForUserModel, sMenu.GetAccessCodes, sMenu.HasAnyAccessCode |
| `menu_move.go` | 92 | 整文件搬入 |
| `menu_ownership.go` | 108 | 整文件搬入 |
| `tree_build.go` | 37 | 拆出到 utility/tree（包外，新建）：buildTreeByParent<br>文件删除 |

#### org

| 文件                  | 行数 | 处理       |
| --------------------- | ---: | ---------- |
| `dept.go`             |  475 | 整文件搬入 |
| `dept_capacity.go`    |   34 | 整文件搬入 |
| `employee.go`         |  305 | 整文件搬入 |
| `employee_account.go` |  164 | 整文件搬入 |
| `post.go`             |  172 | 整文件搬入 |

#### auth

| 文件 | 行数 | 处理 |
| --- | --: | --- |
| `admin_ip_allowlist.go` | 34 | 整文件搬入 |
| `auth.go` | 327 | 其余搬入；拆出到 access：AuthSessionExpiredError, accountSessionUnavailableError<br>拆出到 credential：sAuth.HashPassword, sAuth.VerifyPassword |
| `auth_captcha.go` | 75 | 整文件搬入 |
| `auth_mfa.go` | 225 | 其余搬入；拆出到 auditlog：loginMfaFailureKey, loginMfaPendingKey |
| `auth_password_reset.go` | 259 | 整文件搬入 |
| `auth_security.go` | 258 | 全部拆出，文件删除；拆出到 access：AccountEffectiveStatusActive, AccountEffectiveStatusAt, AccountEffectiveStatusDisabled, AccountEffectiveStatusExpired, AccountEffectiveStatusKey, AccountEffectiveStatusNotStarted, RoleEffectiveStatusAt, ValidateRoleValidityWindow, activeAt, effectiveStatusAt, fieldPermissionSet.Allows, fieldPermissionSet.CanEdit, fieldPermissionSet.CanView, fieldPermissionSet.Mode, fieldPermissionSet.policy, fieldPermissionSet.policyFor, newFieldPermissionSet, requestedIDsAllowed, roleValidAt, type fieldPermissionSet, validateAccountValidityWindow<br>拆出到 credential：maxPasswordBytes, passwordPolicyError, passwordPolicyFromContext, sAuth.ValidatePassword, type passwordPolicy, validatePasswordPolicy |
| `auth_unlock.go` | 54 | 整文件搬入 |

#### role

| 文件 | 行数 | 处理 |
| --- | --: | --- |
| `role.go` | 664 | 其余搬入；改挂或拆出到 access：currentFieldPermissionsTx, sRole.CurrentFieldPermissions |
| `role_identity_mapping_guard.go` | 71 | 整文件搬入 |
| `role_members.go` | 188 | 整文件搬入 |
| `role_permissions.go` | 383 | 整文件搬入 |
| `role_scope_preview.go` | 109 | 整文件搬入 |

#### user

| 文件 | 行数 | 处理 |
| --- | --: | --- |
| `account_mfa_reset.go` | 126 | UserService.ResetMfa 随 sUser 留在 user |
| `account_mfa_self.go` | 245 | 整文件搬入 |
| `account_remark.go` | 19 | 整文件搬入 |
| `id_string.go` | 13 | 拆出到 batchids（包外）：stringifyInt64Slice<br>文件删除 |
| `list_filter.go` | 32 | 整文件搬入 |
| `user.go` | 1714 | 其余搬入；拆出到 batchids（包外）：sameInt64Set、containsInt64<br>拆出到 access：platformSuperAdminRoleId, platformSuperAdminRoleIdTx, userHasPlatformSuperAdminRoleTx<br>拆出到 guard：EnsureUserQuotaAvailableTx, LockPlatformSuperAdminRoleTx, ValidatePlatformSuperAdminMutationActor, countEffectivePlatformSuperAdmins, countPermanentPlatformSuperAdmins, effectivePlatformSuperAdminModel, ensureTenantRoleIdsAssignable, isPermanentPlatformSuperAdminAccount, loadUserProtectionState, loadUserRoleIds, lockPlatformSuperAdminRole, platformSuperAdminUserModel, type userProtectionState, userIsEffectivePlatformSuperAdmin, userIsEffectivePlatformSuperAdminTx, validateLastPlatformSuperAdmin, validatePlatformSuperAdminMutationActorTx |
| `user_avatar.go` | 198 | 整文件搬入 |
| `user_import.go` | 367 | 整文件搬入 |
| `user_preferences.go` | 72 | 整文件搬入 |

#### identity

| 文件 | 行数 | 处理 |
| --- | --: | --- |
| `identity_account_scope.go` | 162 | 整文件搬入 |
| `identity_callback.go` | 93 | 整文件搬入 |
| `identity_dispatcher.go` | 187 | 整文件搬入 |
| `identity_employee.go` | 188 | 其余搬入；拆出到 org：LockEmployeeDirectoryTx |
| `identity_federation.go` | 173 | 整文件搬入 |
| `identity_hr.go` | 40 | 整文件搬入 |
| `identity_login.go` | 673 | 其余搬入；拆出到 auditlog：identityLoginFailureKey<br>拆出到 credential：accountAtClientIP, countAttempt, currentPasswordAccountLimit, currentPasswordIPLimit, identityHash, localLoginAccountLimit, localLoginIPLimit, localLoginRate, loginRate, rateEntries, rateEntry.redisKey, type rateEntry |
| `identity_login_name.go` | 51 | 整文件搬入 |
| `identity_organization.go` | 196 | 整文件搬入 |
| `identity_organization_units.go` | 33 | 整文件搬入 |
| `identity_source.go` | 698 | 其余搬入；就地改写（包外）：StrconvIdentity, identityError<br>拆出到 guard：RevokeUserIdentitiesTx, ensureDirectoryProfileTx, ensureDirectoryRolesTx, ensureLocalCredentialTx<br>拆出到 org：identityPage<br>拆出到 session：ValidateAdminIdentityTx |
| `identity_source_delete.go` | 73 | 整文件搬入 |
| `identity_sync.go` | 583 | 整文件搬入 |
| `identity_sync_item.go` | 71 | 整文件搬入 |
| `identity_worker.go` | 224 | 整文件搬入 |

### 3.4 改挂的方法

下面 14 个方法现在挂在 `sRole`、`sMenu`、`sAuth` 上，但做的是「当前操作人的权限读取」或「密码处理」，被十几个包调用。Go 的方法必须和接收者类型在同一个包，不改挂，`access` 就得导入 `role`，而 `role` 又要用 `access`，形成循环。三个接收者都是空结构体（`type sRole struct{}`、`type sMenu struct{}`、`type sAuth struct{}`），没有状态，改成包级函数不改变行为。

| 现在 | 拆分后（我拟的写法，见 8.3） | 包外调用方 |
| --- | --- | --- |
| `Role().CurrentDataScope(ctx)` | `access.CurrentDataScope(ctx)` | agentmanager、content、diagnostic、flowcenter、jobcenter、member、exporttask |
| `Role().CurrentDataScopeTx(ctx, tx)` | `access.CurrentDataScopeTx(ctx, tx)` | content、member、monitor、recycle |
| `Role().ExtraDeptScopeIds(...)` | `access.ExtraDeptScopeIds(...)` | recycle |
| `Role().CurrentFieldPolicy(ctx)` | `access.CurrentFieldPolicy(ctx)` | middleware、`controller/admin/common/session/session_v1_field_access.go`、agentmanager、configcenter、tenant、tenant/backup、recycle |
| `Role().CurrentFieldPermissions(ctx)` | `access.CurrentFieldPermissions(ctx)` | member |
| `Role().FieldPermissionCatalog()` | `access.FieldPermissionCatalog()` | 只在根包内 |
| `sRole.currentDataScope`、`deptAndChildrenIds`、`expandDeptIdsWithChildren` | `access` 包内的未导出函数 | 只在根包内 |
| `Menu().HasAnyAccessCode(ctx, userId, codes)` | `access.HasAnyAccessCode(ctx, userId, codes)` | agentmanager、configcenter、flowcenter、jobcenter、member、notification、exporttask、recycle、middleware |
| `Menu().GetAccessCodes(ctx, userId)` | `access.GetAccessCodes(ctx, userId)` | 只在根包内（登录后取权限码） |
| `Auth().HashPassword(pw)` | `credential.HashPassword(pw)` | member、tenant |
| `Auth().VerifyPassword(hash, pw)` | `credential.VerifyPassword(hash, pw)` | 只在根包内 |
| `Auth().ValidatePassword(ctx, pw)` | `credential.ValidatePassword(ctx, pw)` | member、tenant 的测试 |

同名冲突一处：`field_permission.go` 里有包级变量 `fieldPermissionCatalog`（字段资源清单），`guard`、`role` 要用它，导出后会和改挂来的 `FieldPermissionCatalog()` 撞名。我拟把变量改叫 `FieldPermissionResources`。其余改挂后的名字在根包内都没有同名声明（已用脚本核对）。

改挂以后：`Role()` 只剩角色管理，`Menu()` 只剩菜单管理，`Auth()` 只剩登录相关。

### 3.5 离开 `service/system` 的通用小函数

这些函数和后台账号业务无关，却让好几个子包必须互相依赖，或者让别的服务为一个工具函数导入整个根包。都是我拟的去处：

| 函数 | 现在在 | 去处 | 理由 |
| --- | --- | --- | --- |
| `DeleteInBatchesWithinBudget` | `database_maintenance.go` | `internal/library/pgmodel` | 只是「分批删、到时间就停」的循环控制；agentmanager、configcenter、jobcenter 只为它导入根包 |
| `requireAllRowsAffected` | `dict_builtin.go` | `internal/library/pgmodel`，与已有的 `RequireOne`、`RequireSingleRow` 并列 | `dict`、`gallery`、`org` 三个子包都用 |
| `buildTreeByParent` | `tree_build.go` | 新建 `utility/tree` | `menu`、`org` 都用；泛型函数，无业务 |
| `sameInt64Set`、`stringifyInt64Slice` | `user.go`、`id_string.go` | `utility/batchids`（已有，放 ID 列表工具） | `user`、`role`、`identity` 都用 |
| `containsInt64` | `user.go` | `utility/batchids`，改名 `Contains` | 它对 0 返回 false（ID 0 表示没有），和标准库 `slices.Contains` 不等价，不能直接替换 |
| `identityError(key)` | `identity_source.go` | 调用处直接写 `inputerror.Invalid(key)` | 它的函数体就是这一行；`org`、`auth`、`credential`、`guard` 都在用，留着会让它们依赖 `identity` |
| `StrconvIdentity(id)` | `identity_source.go` | `strconv.FormatInt(id, 10)` | 同上；tenant/backup 也有一处 |

### 3.6 共享的类型和函数放哪里

规则：放在「所有使用方都依赖得到的最低一层」，并且放在概念上拥有它的包里。按这条规则，主要的共享件去处如下：

| 共享件 | 放在 | 用的子包 |
| --- | --- | --- |
| `DataScopeContext`、`DataScopeColumns`、`DataScopeAll/Self/Dept/DeptAndChildren`、`ApplyDataScopeModelCondition`、`CheckCreatorDataScopeAccessTx`、用户/部门的数据范围检查 | `access` | 几乎所有子包 |
| `fieldPermissionSet`（字段权限集合，现在在 `auth_security.go`）、字段目录、`PrepareFieldParams`、`PrepareExportReadContext`、`FieldColumnRef` | `access` | guard、role、user、session、auditlog、member、exporttask |
| 账号与角色是否生效：`AccountEffectiveStatus*`、`RoleEffectiveStatusAt`、`ValidateRoleValidityWindow`、`validateAccountValidityWindow`，以及 `AuthSessionExpiredError`、`accountSessionUnavailableError` | `access`（现在在 `auth_security.go`、`auth.go`） | guard、openapi、session、role、user、middleware |
| 用户的角色与权限码：`RoleIdsForUserTx`、`roleCodesForIdsTx`、`HasAnyAccessCode`、`GetAccessCodes`、`RequireAccessCode`、平台超管角色查询（现在在 `menu.go`、`user.go`） | `access` | guard、menu、auth、role、多个包外服务 |
| `CSVDownload`、`CsvDownloadWriter`、`CSVImportRow`、`ParseCSV*` | `csvio` | access、attachment、user、member、exporttask |
| 密码策略、哈希、历史、过期，`MfaSubject`，登录限流条目 `rateEntry`（现在在 `identity_login.go`），`verifyAttempt`，密码校验并发槽 | `credential` | auth、user、identity、session、member、tenant |
| 操作人授权上限 `fieldCeiling`、`tenantAdminGuard`、平台超管保护（现在在 `user.go`）、目录托管账号保护（现在在 `identity_source.go`）、`ensureTenantRoleIdsAssignable`、`EnsureUserQuotaAvailableTx` | `guard` | menu、session、org、role、user、identity、recycle |
| 会话版本号 `BumpAdminSessionVersionTx`、`CleanupAdminSessionCache`、`SessionVersionsMatch`、`ValidateAdminIdentityTx`（现在在 `identity_source.go`）、`Online()` | `session` | org、auth、role、user、identity、middleware 等 |
| 登录失败计数（整个 `auth_lock.go`）、`LoginAlert*`、`OperationLogTitle` | `auditlog` | auth、user、identity、member、middleware |
| `AttachmentObjectLocator`、对象存储客户端、存储配置读取（`loadStorageConfig` 等，现在在 `storage_config.go`） | `attachment` | storage、gallery、maintenance、user、recycle、backup |
| 开放 API 权限码、`ensureOpenAPICodesGrantable`、托管 API 凭据 | `openapi` | guard、role、maintenance、configcenter、jobcenter |

### 3.7 `init` 注册的去处

根包有 7 个 `init`，拆分后各自跟着所在文件走，只有一个要拆：

- `field_permission_sources.go` 的 `init` 用 `fieldpolicy.RegisterRecordAccess` 登记了三个资源的数据范围检查：`system:user`、`system:dept`、`system:attachment`。其中附件那条调用 `Attachment().authorizeAttachmentTx`，留在 `access` 会让 `access` 导入 `attachment`，形成循环。我拟按「谁拥有资源谁登记」拆成三处：用户那条放 `user` 的 `init`，部门那条放 `org`，附件那条放 `attachment`。`fieldpolicy.RegisterRecordAccess` 的注释本来就写「由拥有资源的服务注册」。被调用的检查函数 `checkUserDataScopeAccessTx`、`checkDeptDataScopeAccess` 留在 `access` 并导出。
- 其余：`mfa_shared.go`（登记二次验证密钥密文列）去 `credential`；`identity_source.go`、`identity_federation.go`、`identity_hr.go`（登记身份源密文列）去 `identity`；`storage_config.go`（登记存储密钥密文列）、`storage_config_backup.go`（设置备份存储守卫）去 `storage`。

注意：注册只在包被链接进可执行文件时生效。主程序 `cmd` 间接导入全部子包，`internal/test/repocheck/field_record_scope_test.go`（链接整个程序）会检查每个资源都登记了，所以主程序不受影响。但单个子包的测试二进制里，没被导入的子包的注册不存在，而 `fieldpolicy.CheckRecordAccess` 对没登记的资源返回 nil（放行）。见第 6 节第 2 条。

### 3.8 要改成导出名的符号

正式代码里，有 181 个未导出的声明会被别的子包用到，要改成导出名（首字母大写）。按子包：`access` 44、`guard` 48、`attachment` 35、`credential` 25、`auditlog` 11、`openapi` 8、`org` 7、`csvio` 2、`session` 1。全名清单见附录 A。

数字来源：脚本把每个声明分到目标子包后，统计「被另一个子包引用、而且名字首字母小写」的声明。`guard` 最多，因为授权上限、内置管理员保护这些检查函数本来就是给角色、用户、菜单、身份源共同调用的，以前在一个包里不用导出。

## 4. 对其他代码的影响

### 4.1 `controller/admin/system`

23 个非测试 controller 文件里有 15 个导入根包，只改导入和调用前缀，不改方法、不改 Req/Res：

| controller 文件                  | 改为导入                                                 |
| -------------------------------- | -------------------------------------------------------- |
| `dept.go`、`post.go`             | `org`（`dept.go` 现在就同时调 `Dept()` 和 `Employee()`） |
| `dict_data.go`、`dict_type.go`   | `dict`                                                   |
| `field_access.go`                | `access`                                                 |
| `gallery.go`、`lock_screen.go`   | `gallery`                                                |
| `identity_source.go`             | `identity`                                               |
| `menu.go`                        | `menu`                                                   |
| `open_api_management.go`         | `openapi`                                                |
| `role.go`、`role_permissions.go` | `role`                                                   |
| `storage_config.go`              | `storage`                                                |
| `user.go`、`user_mfa.go`         | `user`                                                   |

另外 8 个（`config.go`、`deleted_data.go`、`encryption.go`、`export_task.go`、`mapping.go`、`notice.go`、`notification_center.go`、`queue.go`）不导入根包，不动；该目录的 8 个测试文件也不导入根包。

`internal/test/repocheck/controller_structure_test.go` 用 `internal/service/system/post.go` 证明 system 模块三层都在，要改成 `internal/service/system/org/post.go`。

### 4.2 其他 controller

| 文件 | 改为导入 |
| --- | --- |
| `controller/admin/common/attachment/` | `attachment` |
| `controller/admin/common/auth/` | `auth`、`session` |
| `controller/admin/common/auth/auth_v1_password_reset.go` | `auth` |
| `controller/admin/common/auth/auth_v1_identity_callback.go` | `identity` |
| `controller/admin/monitor/loginlog/`、`controller/admin/monitor/operlog/` | `auditlog` |
| `controller/admin/monitor/online/` | `session` |
| `controller/admin/jobcenter/` | `session` |
| `controller/api/attachment/attachment_v1_download.go` | `attachment`（该 controller 包自己也叫 `attachment`，必须用别名，见 4.8） |
| `controller/api/config/` | `openapi` |

### 4.3 `api/admin/system`

不变。不需要 `gf gen ctrl`，`internal/router/admin-openapi.json` 不应有差异。

### 4.4 路由注册

`internal/controller/admin/admin.go` 当时只聚合 controller（2026-12-09 已去掉这层聚合，路由直接引用各模块的控制器包），路由路径、中间件挂载都不变。`internal/cmd/boot.go` 里启动身份源同步工作器的一处 `identity.New().Start(ctx)` 改为导入 `identity`。

### 4.5 中间件和其他服务

| 包 | 拆分后导入的子包（括号里是用到的符号数） |
| --- | --- |
| `middleware` | access(6)、auditlog(2)、auth(2)、credential(2)、openapi(4)、session(6)；其中 `permission.go` 一个文件就用到 access、auth、credential、session |
| `service/member` | access(16)、attachment(5)、auditlog(9)、auth(3)、credential(17)、csvio(13)、session(7)、user(1) |
| `service/system/exporttask` | access(12)、attachment(5)、auditlog(5)、csvio(5)、maintenance(10)、session(2)、user(3) |
| `service/system/recycle` | access(23)、attachment(7)、dict(1)、guard(7)、org(4)、role(2)、session(3) |
| `service/tenant` | access(3)、credential(4)、org(1)、session(2)、user(1) |
| `service/tenant/backup` | access(2)、attachment(3)、dict(1)、identity(3)、openapi(3)、session(1)、storage(6) |
| `service/configcenter` | access(2)、openapi(6)；`DeleteInBatchesWithinBudget` 改用 pgmodel |
| `service/jobcenter` | access(5)、openapi(4)；同上 |
| `service/agentmanager` | access(5)；同上 |
| `service/content`、`diagnostic`、`flowcenter` | 只有 access |
| `service/monitor` | access(3)、session(2) |
| `service/monitor/cron` | attachment(3)、maintenance(4)、storage(1) |
| `service/notification` | access(2)、openapi(1)、session(1)、user(1) |
| `service/dashboard` | session |
| `service/encryption` | credential、guard |
| `service/logforward` | guard |
| `service/queueops` | attachment |
| `internal/boot` | identity |

### 4.6 测试

**归属规则**：测试放进它主要测的那个子包；它还用到的别的子包，只能是不反过来依赖它的包（否则测试二进制出现导入循环）。按这条规则逐个算过，180 个测试文件都能找到落脚处，分布是：identity 26、attachment 22、user 33、role 20、auditlog 10、menu 10、auth 8、access 6、dict 5、org 5、openapi 5、storage 4、maintenance 3、session 2、gallery 2、credential 2、guard 1、csvio 1，根测试包 14（另有 `main_test.go`）。逐文件清单见附录 B。

**要多做的事**：

1. **跨包用到未导出符号**：47 个测试文件用到了别的子包的未导出符号，共 90 个。其中 57 个本来就在 3.8 的正式导出清单里，搬完自然可用；另外 33 个只有测试用。我的建议是把相应断言拆到符号所在的子包里测，拆不开再导出。附录 B 逐文件列出了这 33 个。
2. **共用测试夹具**：8 个测试辅助函数被 5～15 个测试文件共用，拆分后这些测试分散在不同子包，要把辅助函数挪到 `internal/test/bizfixture`（已有，96 个测试文件在用）：`insertScopedRole`（15 个文件用）、`setRoleFieldPermissions`（12）、`insertGrantEffectUser`（11）、`actorRoleID`（10）、`insertDeptTree`（8）、`setActorDept`（7）、`insertRoleWithMenus`（5）、`loginContextFromIP`（5）。只被 1～4 个文件用的辅助函数随测试走，必要时复制。
3. **按路径读源码的测试**：29 个测试按相对路径读源码或递归扫描目录，搬家后路径要改，清单见附录 C。其中三个最危险，改错了不会失败、只会少检查：`oper_log_module_test.go` 用 `WalkDir("../..")` 收集所有操作对象类型，搬进 `auditlog` 后 `../..` 从 `internal/` 变成 `internal/service/`，controller、middleware 里的调用就扫不到了；`object_storage_test.go` 用 `Glob("*.go")` 检查对象存储请求都走防 SSRF 的客户端，搬家后只扫 `attachment`，`storage` 里新增的调用会漏检；`empty_result_test.go` 用 `WalkDir(".")`，留在根目录才覆盖全部子包。
4. **`TestMain`**：每个有连库测试的子包都要放一份 `main_test.go`（`func TestMain(m *testing.M) { pgtest.Main(m) }`）。漏放会被 `internal/test/pgtest/main_contract_test.go` 查出来。
5. **测试导出钩子**：`export_test.go` 里给外部测试包用的 `TestEncodeAttachmentObjectLocator`、`TestClaimAttachmentDeleteQueueItem` 等，随 `attachment` 走。

**根测试包**：拆分后根目录 `internal/service/system/` 只剩 `_test.go` 文件（`package system`），放三类测试：

- 扫描整个 `internal/service` 的结构契约：`goframe_structure_test.go`、`orm_contract_test.go`、`empty_result_test.go`；
- 同时读好几个子包源码的契约：`account_validity_contract_test.go`、`orm_usage_test.go`、`relationship_mutation_contract_test.go`、`role_relationship_integrity_test.go`、`dept_leader_lock_test.go`、`long_io_transaction_contract_test.go`、`data_lifecycle_contract_test.go`、`content_member_structure_test.go`；
- 只读 SQL 的：`init_sql_test.go`、`seed_text_test.go`；以及外部测试包 `field_guard_status_external_pg_test.go`。
- 补记（2026-12-09）：上面这些检查全仓规则的测试后来挪到了 `internal/test/repocheck`：`service_structure_test.go`（原 `goframe_structure_test.go`）、`orm_contract_test.go`、`system_orm_usage_test.go`（原 `orm_usage_test.go`）、`init_sql_schema_test.go`（原 `init_sql_test.go`）、`seed_text_test.go`，以及 `empty_result_test.go` 里的 ORM 扫描检查（`orm_scan_test.go`，扩到整个 service）。
- 补记（2026-12-09）：读好几个包源码的契约也挪到了 `internal/test/repocheck`：`account_validity_contract_test.go`、`content_member_structure_test.go`、`relationship_mutation_contract_test.go`（扫描扩到整个 service）、`role_protection_test.go` 的源码检查（`role_protection_contract_test.go`）、`data_lifecycle_contract_test.go` 的保留清理检查（`data_lifecycle_contract_test.go`）。只读一个包源码的检查回到所在包：`role_relationship_integrity_test.go` 拆到 `role/role_relationship_integrity_test.go`、`menu/menu_relationship_integrity_test.go`；`long_io_transaction_contract_test.go` 里备份、代码生成、Agent 安装包三项分别到 `service/tenant/backup/tenant_backup_transaction_contract_test.go`、`service/devtool/gen_transaction_contract_test.go`、`service/agentmanager/package_transaction_contract_test.go`（两个 CSV 导出检查留在根目录）；`data_lifecycle_contract_test.go` 的会员公告检查到 `service/member/member_notice_test.go`；`role_protection_test.go` 的单元测试到 `role/role_protection_test.go`、`guard/super_admin_protection_test.go`；`database_maintenance_test.go` 里的租户删除、恢复检查到 `service/tenant/tenant_delete_archive_test.go`、`service/tenant/backup/tenant_backup_transaction_contract_test.go`。
- 补记（2026-12-09）：之后又把各包里「读源码、用字符串检查」的测试换成了连库或运行时的行为测试，换完就删掉了源码检查。整个文件删掉的有：`role_relationship_integrity_test.go`（role、menu 两份）、`dept_leader_lock_test.go`、`long_io_transaction_contract_test.go`、`attachment_sign_transaction_contract_test.go`、`auth_session_contract_test.go`、`member_avatar_test.go`、`member_notice_test.go`、`member_register_info_test.go`、`tenant_backup_transaction_contract_test.go`、`tenant_delete_archive_test.go`、`package_transaction_contract_test.go`、`site_contract_test.go`、`dashboard_tenant_scope_contract_test.go`、`gen_transaction_contract_test.go`、`monitor_host_storage_test.go`、`notification_dispatch_test.go`、`boot_test.go`、`tenant_scope_soft_delete_test.go`、`tenant_list_contract_test.go`；`member_session_test.go`、`attachment_batch_sign_test.go` 等文件里只删了读源码的那几个函数。对应的规则改由各包的 `*_pg_test.go` 守着（例如部门负责人与删用户的行锁在 `service/system/user/dept_leader_pg_test.go`，导出分页复核在 `service/system/csv_export_pg_test.go` 和 `service/system/user/user_pg_test.go`）；只约束写法、行为观察不到的几条随之删除；启动时开启运行配置刷新、业务上下文不依赖 HTTP 传输层这两条结构约束挪到了 `internal/test/repocheck`。上面表格和附录里这些文件名保留作拆分时的记录。

Go 允许目录里只有测试文件，`go build ./...` 会跳过它，`go test`、`go vet` 照常跑。这一点在第 8 步要实际验证一次。

### 4.7 文档和脚本

要随搬家改路径的地方：

- `docs/vogo/development/backend-service-boundaries.md`「业务归属」表里 `service/system` 一行，改成子包清单（最后一步）。
- `docs/vogo/features/tenant/saas-architecture.md:18`、`docs/vogo/design/2026-09-08-field-permissions/design.md:17`、`docs/vogo/design/2026-09-08-field-permissions/role-permissions.md:117-118`、`docs/vogo/design/2026-09-08-member-social-login.md:20`、`docs/vogo/development/dictionaries.md:40`：链接到具体文件，改成子包路径。
- `docs/vogo/history/2026-09-08-api-management-acceptance.md:25`、`docs/vogo/history/2026-09-29-runtime-reliability-validation.md:68,73`：命令里的 `./internal/service/system` 改成 `./internal/service/system/...`。
- `apps/server/hack/permission-regression/main.go:26`：写死了 `./internal/service/system`，要跑的测试会分散到 role、openapi、access、user，改成 `./internal/service/system/...`。
- `api/admin/input_bounds_test.go:112,118`、`internal/library/i18n/coverage_test.go:28-39`、`internal/library/accountmfa/totp.go:2`：说明文字里的路径。
- `docs/vogo/design/` 下的历史方案不改（根目录 AGENTS.md：历史执行步骤不自动成为当前流程）。

### 4.8 导入别名

`user`、`role`、`menu`、`session`、`auth`、`attachment` 这些包名容易和局部变量、controller 包名撞上。我拟沿用现有的 `systemconfig "vogo/internal/service/system/config"` 写法，统一用 `system` 加子包名作别名：`systemaccess`、`systemuser`、`systemrole`……子包内部互相导入也用同样的别名。

### 4.9 防止再堆回根包

根包变大的原因是新功能一直往根目录加文件：2026-12-02 时根包是 82 个文件、22,541 行，12-03 到 12-08 有 49 个提交改动 `service/system`，在根目录新加了 28 个文件（二次验证、找回密码、分片上传、登录提醒、密码历史等，其中 2 个后来又删掉），到现在 106 个文件、25,873 行。没有任何检查拦着，所以拆完还会再堆回去。我拟在第 8 步加两条：

- 结构测试：`internal/service/system/` 根目录不得有非测试的 `.go` 文件，写法照现有的 `TestServicesHaveModuleOwnershipAndNoRootFacade`（它管 `internal/service` 根目录）。注意它会拦住代码生成器把模块 `system` 的代码写到根目录（第 6 节第 5 条），要先定生成器怎么处理。
- `apps/server/AGENTS.md`「分层与生成代码」加一句：`service/system` 的新功能放进对应子包，找不到合适子包时先提出新子包，不放根目录。

## 5. 迁移步骤

总原则：第 0 步在根包里把每个声明挪到它目标子包对应的文件，做完以后每个文件只属于一个子包；第 1～8 步按依赖从下往上，每步把几个子包整目录搬出去。每搬出一个子包，根包剩下的代码改为导入它（剩下的都在它上面，不会成环）；包外调用方同一步改导入；对应测试同一步搬走。

### 每步都跑的验证命令

在 `apps/server/` 下：

```bash
go build ./...
```

```bash
go vet ./...
```

```bash
go test ./internal/service/system/... ./internal/middleware/... ./internal/controller/... ./internal/router/... ./internal/cmd/...
```

上面这条 `go test` 的包列表后面，再追加该步「受影响的包外服务」（下表最后一列）。

连库测试：根包大部分测试是 `*_pg_test.go`，不开数据库会跳过，等于没测。每步都要设 `VOGO_RUN_DB_TESTS=1`，`VOGO_PG_INTEGRATION_DSN` 指向一次性测试库 `vogo_deleted_test_<名字>`（不能指向开发库），`VOGO_REDIS_INTEGRATION_ADDR` 指向测试 Redis，加 `-p=1 -count=1`，对同一组包再跑一遍。

另外每步复跑一次 2.1 的分析脚本，确认没有子包间的环、每个文件只属于一个子包。

### 步骤表

| 步 | 内容 | 本步完成后的状态 | 受影响的包外服务（`go test` 要加上） |
| --- | --- | --- | --- |
| 0a | 通用小函数离开根包（3.5）：新建 `utility/tree`；`pgmodel`、`batchids` 加函数；`identityError`、`StrconvIdentity` 就地改写 | 根包少 8 个工具函数 | `./internal/library/pgmodel/... ./utility/... ./internal/service/agentmanager/... ./internal/service/configcenter/... ./internal/service/jobcenter/... ./internal/service/tenant/backup/...` |
| 0b | 改挂 14 个方法（3.4），先在根包里变成包级函数，包外调用方同步改（第 2 步搬出 `access` 时这些调用方只再改一次导入前缀） | `Role()`、`Menu()`、`Auth()` 只剩各自业务方法 | 3.4 表里列的全部包外调用方 |
| 0c | 按 3.3 拆其余标了「拆出」的 14 个文件（`id_string.go`、`tree_build.go` 在 0a 已删，`field_permission_sources.go` 在 0d 处理）：把列出的声明挪到目标子包对应的文件（新文件名我拟，例如 `access_status.go`、`field_permission_set.go`、`super_admin_protection.go`、`directory_guard.go`、`login_rate.go`、`storage_store.go`），重命名 `fieldPermissionCatalog` | 复跑脚本：每个文件只属于一个子包 | 无（只在根包内） |
| 0d | 拆 `field_permission_sources.go` 的三条登记（3.7） | 登记跟着资源所在文件 | `./internal/cmd/...` |
| 0e | 8 个共用测试夹具挪到 `bizfixture`（4.6） | 测试不再跨文件共用这 8 个函数 | `./internal/test/...` |
| 1 | 搬出 `csvio`、`credential` | 2 个子包 | `./internal/service/member/... ./internal/service/tenant/... ./internal/service/encryption/...` |
| 2 | 搬出 `access` | 3 个子包；包外十几个服务改为只导入 `access` | `./internal/service/...`（这一步受影响的服务太多，直接全跑） |
| 3 | 搬出 `openapi`、`guard`、`auditlog`、`dict` | 7 个子包 | `./internal/service/configcenter/... ./internal/service/jobcenter/... ./internal/service/notification/... ./internal/service/encryption/... ./internal/service/logforward/... ./internal/service/member/... ./internal/service/tenant/...` |
| 4 | 搬出 `attachment`、`storage`、`gallery`、`maintenance` | 11 个子包 | `./internal/service/member/... ./internal/service/monitor/... ./internal/service/queueops/... ./internal/service/tenant/...` |
| 5 | 搬出 `session`、`menu` | 13 个子包 | `./internal/service/member/... ./internal/service/monitor/... ./internal/service/notification/... ./internal/service/dashboard/... ./internal/service/tenant/...` |
| 6 | 搬出 `org`、`auth` | 15 个子包 | `./internal/service/member/... ./internal/service/tenant/...` |
| 7 | 搬出 `role`、`user` | 17 个子包 | `./internal/service/member/... ./internal/service/notification/... ./internal/service/tenant/...` |
| 8 | 搬出 `identity`；根目录只剩根测试包；改 `controller_structure_test.go`、`docs/vogo/development/backend-service-boundaries.md`、4.7 列的文档与脚本；加 4.9 的防回流检查 | 18 个子包，根目录无正式代码 | 全量，见下 |

每步内的搬家动作：`git mv` 文件到子包目录 → 改 `package` 声明 → 按附录 A 把被别的子包用到的名字改成导出名 → 根包剩余代码、包外调用方改导入（别名见 4.8）→ 搬对应测试（附录 B）、补 `main_test.go`、改源码路径（附录 C）→ 跑上面的命令。文件内容只改 `package`、导出名和导入，改动量远小于文件一半，git 的改名检测能认出，`git log --follow` 可以追到原来的历史。只做 `git mv` 不改内容的提交编译不过，所以不单独提交。

### 最后一步的全量验证

```bash
go test ./...
```

```bash
VOGO_PG_INTEGRATION_RESET=1 bash scripts/vogo/ci/test-postgres.sh
```

（指向一次性测试库和测试 Redis，见 `docs/vogo/development/product-ci.md`。）

```bash
go run ./hack/permission-regression test ./internal/service/system/... ./internal/service/configcenter ./internal/service/jobcenter -run '^TestManagedAPI|^TestRoleWorkspace|^TestConfigClientEnforcesFresh|^TestTriggerRechecksRole' -count=1 -v
```

```bash
go run ./hack/tools/gen-api-contract && git diff --exit-code -- ../../docs/vogo/generated internal/router/admin-openapi.json
```

```bash
git diff --check
```

另外人工核对附录 C 里那三个「改错不会失败」的扫描测试，搬家前后找到的条目数一致。

## 6. 风险

1. **扫描类测试静默变弱**：相对路径扫描的测试搬家后范围变了，仍然通过（4.6 第 3 条）。按文件名读源码的测试也有同类问题：「源码里不应出现某段文字」这种反向断言，读错文件（比如被检查的函数已经挪到别的子包）时照样通过。措施：搬之前记下每个扫描测试找到的条目数，搬完对比，或者在测试里加「找到的条目数不少于 N」的断言；反向断言逐条确认读的是含被检查函数的文件（附录 C）。
2. **登记在单包测试里缺失**：`CheckRecordAccess` 对没登记的资源放行，所以在 `access` 的测试里断言附件字段守卫的数据范围，会因为 `attachment` 没被导入而直接通过。这类断言要放在 `attachment` 或根测试包里。主程序有 `internal/cmd/field_record_access_test.go` 兜底。
3. **导出面变大**：181 个名字改成导出，`guard` 一个包 48 个。子包对外暴露的函数比现在多（现在包内随便调，不显眼）。可以在拆完后逐包收紧，不在本方案范围。
4. **测试搬家工作量大**：47 个测试要拆断言或导出符号，29 个改源码路径，8 个夹具要下沉。这部分工作量我只按符号统计过，没有逐个读测试（见 7.5）。
5. **代码生成器**：模块名填 `system` 时，生成器会把 `generated_<表名>.go` 写到 `internal/service/system/` 根目录，生成的 controller 导入根包，等于根目录又出现正式代码。不影响编译，但和「根目录只留测试」不一致。是否要改生成器，留作后续（见 8.6）。
6. **并行开发冲突**：搬家期间别的分支改了根包文件，合并时 rename 检测可能失败、变成大段冲突。建议挑没有其他分支在改 `service/system` 的时候做，每步尽快合入。
7. **不开数据库的验证不算数**：根包 180 个测试里大部分是 `*_pg_test.go`，没设 `VOGO_RUN_DB_TESTS` 时会跳过。每一步都要连一次性库跑，环境缺失时要明说没验证。
8. **改挂方法涉及 20 多个包**：调用方改动面大，但旧方法删掉后编译器能找出全部遗漏，风险主要是提交体积。

## 7. 没想清楚的地方

1. **`session` 是否再拆**：会话版本号是很底层的能力，现在因为和「踢下线」写在同一个服务里，被抬到了 `guard` 之上。要是以后有层号低于 `guard` 的包需要会话版本号，就得把在线列表、踢下线拆成单独的 `online`。现在没有这样的需要，我没拆。
2. **`guard` 是否太杂**：授权上限、内置管理员保护、平台超管保护、目录托管保护、配额都在里面，导出 48 个。可以再分成「授权上限」和「账号保护」两个包，但两者互相调用多，我没有试算。
3. **`attachment` 仍有约 4,256 行**：对象存储驱动、定位器、存储配置读取可以再拆一层，但 `storage_migration.go` 直接用附件服务的内部方法（`openAttachmentTarget` 等）较多，没细算。
4. **模块对不齐**：登录日志、操作日志、在线用户的 controller 在 `controller/admin/monitor`，service 却在 `service/system`；登录、附件、身份源登录的 controller 在 `controller/admin/common`。这违反「api/controller/service 模块一一对应」，但拆包前就是这样，本方案不处理。
5. **测试拆分量是估的**：附录 B 的「只有测试用的 33 个符号」是按引用统计的，没读测试代码；有些断言可能依赖内部状态，拆不开只能导出。
6. **脚本看不到的依赖**：接口动态分派（如 `onlineRedis`、`attachmentStorageDriver`、`AccountSecurityNotifier`）、反射、SQL 字符串。接口的实现和构造点都在同一个子包里，我判断没有遗漏，但没有逐个人工核对。
7. **数据范围相关命名**：搬进 `access` 以后，`access.DataScopeAll` 之类的名字有点重复，可以改短（`access.ScopeAll`）。我建议不改名，减少改动面；要改的话在第 2 步一起改。

## 8. 需要你定的事

以下各项都是我拟的，你没有表态过。你已经定的只有两条：拆的是 `service/system` 根包而不是 `internal` 顶层目录（背景说明里你看过分析后的结论）；不做历史兼容、不留转发层（根目录 AGENTS.md）。

### 8.1 子包名字

| 子包 | 我拟的名字 | 别的候选 | 我的理由 |
| --- | --- | --- | --- |
| CSV 工具 | `csvio` | `csvfile`、`csvutil` | 管导入和导出两头 |
| 密码与二次验证 | `credential` | `password`、`secret` | 包含密码和 MFA 两类凭据 |
| 当前操作人的权限读取 | `access` | `permission`、`scope` | 数据范围、字段权限、权限码都是「能访问什么」 |
| 开放 API | `openapi` | `apiaccess` | 与现有文件前缀 `open_api_` 一致 |
| 账号与授权变更守卫 | `guard` | `grant`、`protect` | 里面全是「变更前先检查」的函数 |
| 登录日志与操作日志 | `auditlog` | `syslog`、`logs` | `operlog` 已被 `internal/library/operlog` 占用 |
| 字典 | `dict` | — |  |
| 附件 | `attachment` | `file` |  |
| 存储配置 | `storage` | `objectstorage` |  |
| 图库与锁屏 | `gallery` | — |  |
| 定时维护 | `maintenance` | `retention` | 不只清理保留期，还有孤儿扫描、租户清除 |
| 后台会话 | `session` | `online`、`adminsession` | 已有 `service/member/sessioncache`，名字相近，介意可以用 `adminsession` |
| 菜单 | `menu` | — |  |
| 部门、岗位、员工 | `org` | `organization` | 见 8.2 |
| 登录 | `auth` | `login` |  |
| 角色 | `role` | — |  |
| 用户 | `user` | `account` |  |
| 身份源 | `identity` | `idp`、`directory` |  |

**要你回答**：这些名字是否照用，哪些要换。

### 8.2 三处合并

**a）部门、岗位、员工合成 `org`。** 部门 `dept*.go` 509 行、岗位 `post.go` 172 行、员工 `employee*.go` 469 行。员工依赖部门；部门的 controller（`controller/admin/system/dept/`）现在就同时调用部门服务和员工服务。分成三个包也没有环（依赖是 `employee → dept`），只是多两个很小的包。我建议合成一个 `org`。

**b）登录日志、操作日志合成 `auditlog`。** 两者加起来约 857 行，都只依赖 `access`，前端都在「监控」菜单下。分开的话操作日志不能叫 `operlog`（`internal/library/operlog` 已存在，是业务写操作日志用的入口），要另起名。我建议合成。

**c）附件和存储配置分两个包。** `attachment` 约 4,256 行，`storage` 约 1,150 行。分开时，存储配置的「读取」部分（`loadStorageConfig` 等 12 个声明）要从 `storage_config.go` 挪到 `attachment`，因为上传下载要读配置；存储配置的增删改、迁移、探测留在 `storage`。合成一个包约 5,400 行，是拆分后最大的包，但不用拆 `storage_config.go`。我建议分开：两者各有 controller，备份只用 `storage`。

**要你回答**：三处各自合还是分。

### 8.3 权限读取函数的写法

**背景**：3.4 的 9 个数据范围、字段权限方法和 2 个权限码方法要离开 `Role()`、`Menu()`。调用方现在写 `systemservice.Role().CurrentDataScope(ctx)`，有十几个包。

**选项**：

- **A. 包级函数（我建议）**：`systemaccess.CurrentDataScope(ctx)`、`systemaccess.HasAnyAccessCode(ctx, userId, codes)`。好处是短，和 `access` 里已经是包级函数的 `ApplyDataScopeModelCondition`、`CheckCreatorDataScopeAccessTx` 风格一致。
- **B. 新单例**：`systemaccess.Access().CurrentDataScope(ctx)`。好处是和项目里「服务都用 `X()` 单例」的习惯一致；坏处是多一层，而且空结构体单例本身不带任何状态。

密码函数（`credential.HashPassword` 等）同理，我建议也用包级函数。

**要你回答**：A 还是 B。

### 8.4 拆完后根目录

**背景**：18 个子包都搬出去以后，`internal/service/system/` 下还有 14 个测试文件找不到单一子包：它们扫描整个 `internal/service`，或同时读好几个子包的源码（清单见 4.6）。

**选项**：

- **A. 根目录只留这些测试（我建议）**：根目录成为「system 模块的跨子包契约测试」所在地。`goframe_structure_test.go` 等测试按文件层级算目录，留在原位不用改路径；`empty_result_test.go` 从 `.` 往下扫，留在根目录仍覆盖全部子包。
- **B. 根目录彻底清空**：把这些测试拆到各子包，或挪到新建的 `internal/service/system/systemtest`。拆到子包会让每个契约测试只看自己那一块，跨子包的约束（比如「角色和用户的关系写入都在一个事务里」）就没人看了。

**要你回答**：A 还是 B。

### 8.5 提交粒度

**背景**：第 5 节一共 13 个小步（0a～0e、1～8）。每步都能编译和通过测试。

**选项**：

- **A. 每小步一个提交（我建议）**：13 个提交，每个都能编译、通过测试。好处是每个提交好审、出问题好回退；搬家提交里文件内容改动小，`git log --follow` 能追到文件历史。
- **B. 合并成三四个提交**（例如第 0 步一个、1～4 一个、5～8 一个）。提交少，但每个提交几千行改动，难审。

**要你回答**：A 还是 B；以及是否需要我在动手前先开分支、开 PR 的方式（一个 PR 还是每步一个 PR）。

### 8.6 可以以后再定的

- 代码生成器在模块名为 `system` 时写到哪里（第 6 节第 5 条）。
- 登录日志、操作日志、在线用户的 service 是否搬到 `service/monitor` 下，让模块对齐（7.4）。
- `guard`、`session` 是否再拆（7.1、7.2）。

## 9. 实际执行结果（2026-12-08）

用户 2026-12-08 让我「先按你的建议拆出来」：第 8 节各项都按建议执行（18 个子包和名字照用；部门岗位员工合成 `org`、两种日志合成 `auditlog`、附件和存储分开；权限读取写成包级函数；根目录只留测试；每小步一个提交）。文件名前缀没有去掉。基线变基到 `feat/goframe` 的 `1e1eb792f` 之后执行。

### 9.1 结果

18 个子包都按第 3 节建好，子包间没有导入循环；`service/system` 根目录已经没有正式代码，新加的结构测试 `TestSystemRootKeepsOnlyCrossPackageTests` 会拦住以后放回根目录的业务文件（代码生成器带 `vogo:generated` 标记的 `generated_*.go` 不拦）。

| 子包        | 正式文件 | 测试文件 |  行数 |
| ----------- | -------: | -------: | ----: |
| csvio       |        1 |        1 |   447 |
| credential  |       10 |        3 |   887 |
| access      |       11 |        6 | 2,130 |
| openapi     |        5 |        7 | 1,117 |
| guard       |        7 |        2 | 1,699 |
| auditlog    |        7 |       11 |   874 |
| dict        |        6 |        6 | 1,068 |
| attachment  |       13 |       23 | 4,285 |
| storage     |        5 |        5 | 1,155 |
| gallery     |        2 |        3 |   499 |
| maintenance |        1 |        3 |   716 |
| session     |        3 |        3 |   781 |
| menu        |        3 |       10 |   960 |
| org         |        5 |        7 | 1,187 |
| auth        |        6 |        5 |   960 |
| role        |        5 |       17 | 1,376 |
| user        |        8 |       29 | 2,557 |
| identity    |       15 |       25 | 3,307 |
| 根目录      |        0 |       32 |     — |

行数比 25,873 多出约 140 行，来自新增的导入别名行和 `init` 拆分。

### 9.2 和方案不一样的地方

1. **根测试包比预计的大**：方案估 14 个测试文件，实际 31 个（另有 `main_test.go`）。多出来的 17 个是跨 3 个以上子包、并且互相借用辅助函数的集成测试：登录与二次验证、图形验证码、找回密码（`auth_*`、`account_mfa_admin`、`user_lock_reset`、`verify_rate`）、授权影响与角色有效期（`role_grant_effects`、`role_validity_grant`）、租户管理员锁（`tenant_admin_guard`、`tenant_grant_lock`）、角色保护、自锁、空结果、字段守卫按资源检查数据范围（`field_permission_guard_scope`）。最后一个必须放根目录：它依赖用户、部门、会员各自包里登记的数据范围检查，放进 `access` 时这些包不会被链接，检查被直接放行（第 6 节第 2 条说的风险，实际出现了）。
2. **导出的名字**：工具一共把 237 个未导出名改成导出名（含字段和方法），比方案估的 181 个多，因为测试也要跨包访问。其中顶层名字 216 个：171 个被别的子包的正式代码使用；22 个只被其他子包的测试使用；22 个只被根测试包使用；1 个（`capAccountLifetimeSeconds`）收尾时改回了未导出。
3. **只为测试导出的可替换变量**：`systemauth.VerifyLoginCaptcha`、`systemauth.VerifyPasswordResetCaptcha`、`systemauth.AdminPasswordResetDeliver`、`systemuser.RegisteredAccountSecurityNotifier` 原来是包内变量，测试替换它们来模拟验证码和通知。根测试包里的集成测试要替换，只能导出。正式代码不该改它们，但编译器拦不住。
4. **`containsInt64`**：方案写换成 `slices.Contains`，实际它对 0 返回 false，不等价，改为 `batchids.Contains` 并保留语义。
5. **测试辅助函数**：方案只列了 8 个共用夹具，实际挪进 `bizfixture` 的有 15 个（另加 `DeleteLoginAlertNotices`、`InsertGalleryActor`、`InsertTestAttachment`、`BuiltinPlatformAdminRoleID`、`FindDeptByName`、`HoursFromNow`、`SetRoleValidity`）。`open_api_grant_pg_test` 改为直接构造角色权限快照，不再调角色包的加载函数，因此和开放 API 夹具一起放进 `openapi`。
6. **导出的字段**：`AttachmentUploadSource` 的 `Name`、`Size`、`MimeType`、`GeneratedByServer`、`Relocating`、`Open`，`CSVDownload.Path`，`CsvDownloadWriter` 的 `SelectRow`、`ValidateFields`。都是内存里的结构体（含函数字段），不做 `Scan`、不做 JSON 序列化，导出不改变行为。

### 9.3 顺带查出的问题

- **CI 身份源容量演练**：`.github/workflows/ci.yml` 写的是 `go test ./internal/service/system -run '^TestIdentityDispatcherCapacityPostgres$'`，测试搬进 `identity` 后这一步会显示通过但一个用例都不跑，已改为 `./internal/service/system/identity`。
- **扫描范围**：`oper_log_module_test` 的 `WalkDir("../..")` 改成 `../../..`，仍扫整个 `internal/`；`objectstore.Open(` 的扫描挪到 `internal/test/repocheck/object_storage_client_test.go`，扫整个 `internal/`。
- **原有的偶发失败**：`TestStorageConfigKeepsSecretsAndGuardsUsedConfigsPostgres` 断言密文里不含明文 `SK`，随机密文碰巧含 `SK` 时会失败（约 3～4% 的概率），与拆包无关，没有改。
- **`hack/permission-regression`**：它按 `manifest/config` 里的库连数据库，本地会连到开发库，这次没有运行，改用一次性库跑了同一组 `-run` 测试。

### 9.4 验证

验证过程见 [`service/system` 拆包验证记录](../history/2026-12-08-service-system-split-validation.md)。

## 附录 A：要改成导出名的符号

按目标子包列出现在的名字（`类型.方法` 表示方法）。改名时首字母大写；和已有导出名撞名的只有 3.4 提到的 `fieldPermissionCatalog` 一处。共 181 个。

- **access**（44）：`accountSessionUnavailableError`、`activeAt`、`actorEffectiveMenusTx`、`bindDataScopeTransaction`、`checkDeptDataScopeAccess`、`checkUserDataScopeAccess`、`checkUserDataScopeAccessTx`、`currentFieldPermissionsTx`、`dataScopeAllowsDept`、`dataScopeRank`、`deptTreesInScope`、`effectiveMenuIdsTx`、`ensureDeptTreesInScope`、`ensureRoleDeptIdsWithinLimit`、`ensureTenantDeptIdsAssignable`、`ensureTenantDeptIdsAssignableTx`、`fieldPermissionCatalog`、`fieldPermissionEditable`、`fieldPermissionHidden`、`fieldPermissionInputError`、`fieldPermissionReadonly`、`fieldPermissionSet`、`hasPlatformSuperRoleCode`、`int64Args`、`isProtectedPlatformAuthCode`、`loadRoleDeptIds`、`loadUserDeptScopeIds`、`localizeFieldResources`、`menuTypeButton`、`mergeFieldPermissionSets`、`newFieldPermissionSet`、`platformSuperAdminRoleId`、`platformSuperAdminRoleIdTx`、`replaceRoleDeptIdsTx`、`requestedIDsAllowed`、`roleCodesForIds`、`roleCodesForIdsTx`、`roleIdsForUser`、`sRole.deptAndChildrenIds`、`sRole.expandDeptIdsWithChildren`、`userEffectiveRolesTx`、`userHasAnyAccessCodeTx`、`userHasPlatformSuperAdminRoleTx`、`validateAccountValidityWindow`
- **attachment**（35）：`attachmentDispositionDownload`、`attachmentDownloadContentType`、`attachmentDriverFor`、`attachmentLocatorSnapshotsTx`、`attachmentLocatorVersion`、`attachmentReadStream`、`attachmentSignTarget`、`attachmentStorageDriver`、`attachmentUploadSource`、`canonicalAttachmentPath`、`credentialsForStorage`、`decodeStorageConfig`、`deleteAttachmentObjectByLocatorOutsideTransaction`、`deleteAttachmentsTx`、`encodeAttachmentObjectLocator`、`isObjectExceedsSinglePut`、`loadStorageConfig`、`markStorageConfigInUseTx`、`objectStorageError`、`openObjectStore`、`openObjectStoreWith`、`presignObjectDownload`、`sAttachment.openAttachmentTarget`、`sameStorageLocation`、`saveAttachmentSource`、`storageConfig`、`storageConfigRow`、`storageCredentialRef`、`storageMigrationTextParams`、`storageProbeReasonMaxRunes`、`storageSecretPurpose`、`storageSecretTenant`、`storedAttachmentObject`、`systemAttachmentDeleterID`、`withAttachmentTenantTransaction`
- **auditlog**（11）：`accountLoginFailuresTx`、`adminUserLockedAt`、`identityLoginFailureKey`、`loginCredentialFailureKey`、`loginFailureLockedTx`、`loginFailureWindowStartTx`、`loginMfaFailureKey`、`loginMfaPendingKey`、`operationLogTitleParams`、`sameLoginSource`、`whereLockCountingLoginFailures`
- **credential**（25）：`accountAtClientIP`、`accountMfaCodeError`、`accountMfaRate`、`accountMfaSetupRequired`、`accountMfaState`、`accountMfaState.enabled`、`accountMfaState.localAccount`、`accountMfaState.recoveryHashes`、`clearedAccountMfaColumns`、`currentPasswordRate`、`hashManagedPassword`、`hashRecoveryCodes`、`identityHash`、`loadAccountMfaStateTx`、`localLoginIPLimit`、`localLoginRate`、`loginPasswordSlots`、`loginRate`、`matchAccountTotp`、`passwordVerifySlots.acquire`、`recoveryCodesJSON`、`updateAccountMfaTx`、`verifyAccountMfaCodeTx`、`verifyAttempt.fail`、`verifyAttempt.settle`
- **csvio**（2）：`parseCSVOptionalTime`、`prepareCSVDownload`
- **guard**（48）：`actorGrantableMenusTx`、`actorIsBuiltinAdminTx`、`actorUnheldMenusTx`、`addedInt64s`、`countPermanentPlatformSuperAdmins`、`ensureAccountManageableTx`、`ensureAccountWithinActorScopeTx`、`ensureAddedRolesGrantableTx`、`ensureAuthCodeGrantableTx`、`ensureBuiltinAdminRolesManageableTx`、`ensureDirectoryProfileTx`、`ensureDirectoryRolesTx`、`ensureFieldLoosenWithinActorTx`、`ensureGrantedAccountFieldsTx`、`ensureLocalCredentialTx`、`ensureMenusGrantableTx`、`ensureMenusManageableTx`、`ensureOwnAdminRoleKeptTx`、`ensureOwnDeptChangeAllowedTx`、`ensureRoleDataScopeChangeAssignable`、`ensureRoleFieldEditWithinActorTx`、`ensureRoleFieldsWithinActorTx`、`ensureRoleGrantsWithinActorTx`、`ensureRoleManageableTx`、`ensureRolesGrantableTx`、`ensureRolesRetirementWithinActorTx`、`ensureTenantRoleIdsAssignable`、`ensureUserDeptScopeChangeAssignableTx`、`ensureUserExistsTx`、`ensureUserRoleChangeGrantableTx`、`fieldModesLoosened`、`guardTenantAdminsTx`、`isPermanentPlatformSuperAdminAccount`、`loadUserProtectionState`、`loadUserRoleIds`、`lockPlatformSuperAdminRole`、`lockTenantGrantTx`、`memberFieldSnapshot`、`roleEditMayLoosenMembers`、`roleGainsEffectiveTime`、`roleGrantsAfterEdit`、`roleLosesEffectiveTime`、`snapshotAccountFieldsTx`、`snapshotRoleMemberFieldsTx`、`tenantAdminGuard`、`tenantAdminGuard.ensureRemainTx`、`userProtectionState`、`validateLastPlatformSuperAdmin`
- **openapi**（8）：`ensureOpenAPICodesGrantable`、`formatOrphanCount`、`managedRoleAPIsTx`、`openAPIBusinessPermissions`、`orphanScanRowLimit`、`scanManagedAPILocatorsTx`、`validateNewManagedAPIGrants`、`validateOpenAPIPermissions`
- **org**（7）：`applyEmployeeDataScope`、`bindEmployeeAccountTx`、`employeeVisibleDepts`、`ensureAccountDeptChangeAllowedTx`、`ensureNotDeptLeaderTx`、`identityPage`、`scopedVisibleDeptIds`
- **session**（1）：`ensureAdminSessionVersionTx`

## 附录 B：测试文件去向

「建议去向」按 4.6 的归属规则算出；「要处理的事」为空表示整文件搬过去、改包名即可。共 180 个。

| 测试文件 | 建议去向 | 要处理的事 |
| --- | --- | --- |
| `account_dormant_manage_pg_test.go` | user |  |
| `account_field_timeline_test.go` | guard | 用到其他子包未导出的 4 个符号，其中 1 个只有测试用：access.defaultFieldPermissionMode（建议把相应断言拆到所属子包，拆不开再导出） |
| `account_field_visibility_pg_test.go` | role |  |
| `account_mfa_admin_pg_test.go` | user | 用到其他子包未导出的 6 个符号，其中 1 个只有测试用：session.sessionPrincipalAdmin（建议把相应断言拆到所属子包，拆不开再导出） |
| `account_remark_pg_test.go` | user |  |
| `account_scope_pg_test.go` | user |  |
| `account_validity_contract_test.go` | 根测试包（后挪到 internal/test/repocheck） | 读 auth.go、user.go、online.go、role.go、menu.go 与包外文件的源码，路径改成子包路径；按路径读源码，见附录 C |
| `admin_ip_allowlist_pg_test.go` | auth |  |
| `admin_protection_pg_test.go` | user | 用到其他子包未导出的 2 个符号，其中 1 个只有测试用：identity.ensureIdentityMappingRolesGrantableTx（建议把相应断言拆到所属子包，拆不开再导出） |
| `attachment_antivirus_test.go` | attachment | 按路径读源码，见附录 C |
| `attachment_archive_limit_pg_test.go` | attachment |  |
| `attachment_archive_test.go` | attachment |  |
| `attachment_batch_sign_test.go` | attachment | 按路径读源码，见附录 C |
| `attachment_chunk_operlog_pg_test.go` | attachment |  |
| `attachment_chunk_pg_test.go` | attachment |  |
| `attachment_generated_size_test.go` | attachment |  |
| `attachment_generated_test.go` | attachment | 按路径读源码，见附录 C |
| `attachment_lifecycle_external_test.go` | attachment（外部测试包） | 连同 export_test.go 里给它用的 Test* 导出钩子一起搬 |
| `attachment_list_pg_test.go` | attachment |  |
| `attachment_preview_test.go` | attachment |  |
| `attachment_purge_history_pg_test.go` | attachment |  |
| `attachment_purge_pg_test.go` | attachment |  |
| `attachment_rename_pg_test.go` | attachment |  |
| `attachment_sign_transaction_contract_test.go` | attachment | 读 attachment.go 源码；按路径读源码，见附录 C |
| `attachment_test.go` | attachment | 按路径读源码，见附录 C |
| `attachment_transfer_test.go` | attachment |  |
| `attachment_upload_reclaim_pg_test.go` | attachment |  |
| `attachment_usage_pg_test.go` | attachment |  |
| `auth_captcha_mode_pg_test.go` | auth |  |
| `auth_captcha_pg_test.go` | auth |  |
| `auth_disclosure_pg_test.go` | identity | 用到其他子包未导出的 5 个符号，其中 2 个只有测试用：credential.type passwordPolicy, credential.validatePasswordPolicy（建议把相应断言拆到所属子包，拆不开再导出） |
| `auth_lock_integration_test.go` | user | 用到其他子包未导出的 3 个符号，其中 2 个只有测试用：credential.localLoginAccountLimit, session.sessionPrincipalAdmin（建议把相应断言拆到所属子包，拆不开再导出） |
| `auth_mfa_pg_test.go` | auth | 用到其他子包未导出的 9 个符号，其中 1 个只有测试用：session.sessionPrincipalAdmin（建议把相应断言拆到所属子包，拆不开再导出） |
| `auth_password_reset_pg_test.go` | auth | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `auth_password_slots_test.go` | user | 用到其他子包未导出的 7 个符号，其中 5 个只有测试用：credential.managedPasswordPerTenant, credential.managedPasswordTotal, credential.newPasswordVerifySlots, credential.newTenantPasswordSlots, credential.tenantPasswordSlots.acquire（建议把相应断言拆到所属子包，拆不开再导出） |
| `auth_security_test.go` | auth | 用到其他子包未导出的 12 个符号，其中 4 个只有测试用：access.roleValidAt, credential.type passwordPolicy, credential.validatePasswordPolicy, user.validateManualUserLock（建议把相应断言拆到所属子包，拆不开再导出） |
| `auth_session_contract_test.go` | auth | 读 auth.go 源码（会员部分在 service/member/member_session_test.go）；按路径读源码，见附录 C |
| `auth_test.go` | auditlog |  |
| `auth_unlock_pg_test.go` | auth | 用到其他子包未导出的 1 个符号，其中 1 个只有测试用：credential.currentPasswordAccountLimit（建议把相应断言拆到所属子包，拆不开再导出） |
| `content_member_structure_test.go` | 根测试包（后挪到 internal/test/repocheck） | 检查 content、member 两个包，与 system 子域无关；按路径读源码，见附录 C |
| `csv_session_guard_test.go` | session |  |
| `csv_test.go` | csvio |  |
| `current_config_contract_test.go` | attachment |  |
| `data_lifecycle_contract_test.go` | 根测试包（后拆到 service/member、internal/test/repocheck） | 读 member、configcenter、cron、exporttask 源码；按路径读源码，见附录 C |
| `data_scope_coverage_test.go` | access |  |
| `data_scope_grant_pg_test.go` | role | 用到其他子包未导出的 2 个符号，其中 1 个只有测试用：user.replaceUserDeptScopeIdsTx（建议把相应断言拆到所属子包，拆不开再导出） |
| `data_scope_test.go` | access |  |
| `database_maintenance_test.go` | maintenance（租户删除、恢复两项后挪到 service/tenant、service/tenant/backup） | 按路径读源码，见附录 C |
| `dept_capacity_pg_test.go` | identity |  |
| `dept_leader_lock_test.go` | 根测试包 | 读 dept.go（去 org）和 user.go（去 user）两处源码；也可拆成两半；按路径读源码，见附录 C |
| `dept_leader_pg_test.go` | user |  |
| `dept_leader_scope_pg_test.go` | org |  |
| `dept_scope_pg_test.go` | org |  |
| `dict_builtin_pg_test.go` | dict |  |
| `dict_import_limit_test.go` | dict |  |
| `dict_options_pg_test.go` | dict |  |
| `dict_transfer_pg_test.go` | dict | 按路径读源码，见附录 C |
| `dict_type_rename_pg_test.go` | dict |  |
| `edit_duplicate_code_pg_test.go` | role |  |
| `employee_directory_fields_pg_test.go` | org |  |
| `employee_pg_test.go` | user | 用到其他子包未导出的 2 个符号，其中 2 个只有测试用：session.ensureSessionVersionTx, session.sessionPrincipalAdmin（建议把相应断言拆到所属子包，拆不开再导出） |
| `employee_scope_pg_test.go` | user |  |
| `employee_self_scope_departments_pg_test.go` | identity |  |
| `empty_result_pg_test.go` | maintenance | 用到其他子包未导出的 9 个符号，其中 6 个只有测试用：attachment.sAttachment.claimAttachmentDeleteQueueItem, attachment.type attachmentDeleteQueueItem, menu.loadMenuMutationStateTx, role.loadRoleProtectionStateTx, session.bumpSessionVersionTx, session.sessionPrincipalAdmin（建议把相应断言拆到所属子包，拆不开再导出） |
| `empty_result_test.go` | 根测试包 | 从 "." 递归扫描，留在根目录仍覆盖全部子包；按路径读源码，见附录 C |
| `export_retention_pg_test.go` | maintenance | 按路径读源码，见附录 C |
| `export_test.go` | attachment |  |
| `field_guard_status_external_pg_test.go` | 根测试包（外部测试包） | 只用 access 的导出常量和 bizfixture |
| `field_permission_grant_pg_test.go` | user |  |
| `field_permission_guard_pg_test.go` | access |  |
| `field_permission_guard_scope_pg_test.go` | access |  |
| `field_permission_guard_test.go` | access |  |
| `gallery_pg_test.go` | gallery |  |
| `gallery_test.go` | gallery | 按路径读源码，见附录 C |
| `goframe_structure_test.go` | 根测试包 | 扫描整个 internal/service；currentTestDir 按文件层级算，留在根目录不用改；按路径读源码，见附录 C |
| `identity_callback_pg_test.go` | identity | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `identity_capacity_pg_test.go` | identity |  |
| `identity_dispatcher_pg_test.go` | identity |  |
| `identity_dispatcher_test.go` | identity |  |
| `identity_enterprise_pg_test.go` | identity | 用到其他子包未导出的 2 个符号，其中 2 个只有测试用：session.ensureSessionVersionTx, session.sessionPrincipalAdmin（建议把相应断言拆到所属子包，拆不开再导出） |
| `identity_federation_pg_test.go` | identity | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `identity_federation_test.go` | identity |  |
| `identity_login_gate_pg_test.go` | identity | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `identity_login_name_test.go` | identity |  |
| `identity_mapped_role_pg_test.go` | role |  |
| `identity_mapping_deleted_role_pg_test.go` | identity |  |
| `identity_organization_pg_test.go` | identity | 用到其他子包未导出的 2 个符号，其中 2 个只有测试用：session.ensureSessionVersionTx, session.sessionPrincipalAdmin（建议把相应断言拆到所属子包，拆不开再导出） |
| `identity_scope_guard_pg_test.go` | identity | 用到其他子包未导出的 2 个符号，都已在正式代码的导出清单里 |
| `identity_secret_inherit_test.go` | identity |  |
| `identity_source_delete_pg_test.go` | identity |  |
| `identity_source_pg_test.go` | identity | 用到其他子包未导出的 7 个符号，其中 3 个只有测试用：org.ensureManualDeptTx, session.ensureSessionVersionTx, session.sessionPrincipalAdmin（建议把相应断言拆到所属子包，拆不开再导出） |
| `identity_source_status_pg_test.go` | identity | 用到其他子包未导出的 2 个符号，其中 2 个只有测试用：session.ensureSessionVersionTx, session.sessionPrincipalAdmin（建议把相应断言拆到所属子包，拆不开再导出） |
| `identity_sync_item_test.go` | identity |  |
| `identity_sync_order_pg_test.go` | identity |  |
| `identity_sync_scope_pg_test.go` | identity |  |
| `identity_takeover_pg_test.go` | identity |  |
| `identity_ticket_cleanup_pg_test.go` | identity | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `init_sql_test.go` | 根测试包 | 只读 manifest/sql；按路径读源码，见附录 C |
| `last_login_pg_test.go` | user | 用到其他子包未导出的 1 个符号，其中 1 个只有测试用：credential.localLoginAccountLimit（建议把相应断言拆到所属子包，拆不开再导出） |
| `list_filter_actor_pg_test.go` | role |  |
| `list_filter_complete_pg_test.go` | user |  |
| `list_filter_pg_test.go` | user |  |
| `list_filter_test.go` | user | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `log_delete_batches_pg_test.go` | auditlog |  |
| `log_scope_pg_test.go` | auditlog |  |
| `login_alert_pg_test.go` | auditlog |  |
| `login_alert_test.go` | auditlog |  |
| `login_log_lock_pg_test.go` | auditlog |  |
| `login_rate_pg_test.go` | identity | 用到其他子包未导出的 6 个符号，其中 1 个只有测试用：credential.currentPasswordAccountLimit（建议把相应断言拆到所属子包，拆不开再导出） |
| `long_io_transaction_contract_test.go` | 根测试包（备份、代码生成、Agent 安装包三项后挪到 service/tenant/backup、service/devtool、service/agentmanager） | 读多个服务的源码，其中 field_permission_export.go、user.go 的路径要改；按路径读源码，见附录 C |
| `main_test.go` | 根测试包，另外每个有连库测试的子包各放一份 | pgtest 的契约测试会查出漏放的包 |
| `menu_access_pg_test.go` | menu | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `menu_baseline_test.go` | menu |  |
| `menu_hierarchy_pg_test.go` | menu | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `menu_ownership_pg_test.go` | menu | 用到其他子包未导出的 3 个符号，其中 1 个只有测试用：guard.builtinRoleIdsByCodeTx（建议把相应断言拆到所属子包，拆不开再导出） |
| `menu_sort_pg_test.go` | menu |  |
| `menu_test.go` | menu | 用到其他子包未导出的 2 个符号，都已在正式代码的导出清单里 |
| `menu_unique_pg_test.go` | menu | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `mfa_shared_test.go` | credential |  |
| `object_storage_test.go` | attachment | object_storage.go 去 attachment；`objectstore.Open(` 的扫描在 `internal/test/repocheck/object_storage_client_test.go`，扫整个 `internal/`；按路径读源码，见附录 C |
| `online_test.go` | session | 按路径读源码，见附录 C |
| `open_api_catalog_text_test.go` | openapi |  |
| `open_api_credential_test.go` | openapi |  |
| `open_api_grant_pg_test.go` | role | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `open_api_management_pg_test.go` | openapi |  |
| `open_api_management_test.go` | openapi |  |
| `open_api_permission_test.go` | openapi |  |
| `oper_log_module_pg_test.go` | auditlog |  |
| `oper_log_module_test.go` | auditlog | 按路径读源码，见附录 C |
| `oper_log_target_pg_test.go` | auditlog |  |
| `oper_log_tenant_activity_pg_test.go` | auditlog |  |
| `orm_contract_test.go` | 根测试包 | 扫描整个 internal/service；按路径读源码，见附录 C |
| `orm_usage_test.go` | 根测试包 | 读 dept/login_log/menu/oper_log/oper_log_tenant_activity/role/user 源码，路径改成子包路径；按路径读源码，见附录 C |
| `password_expiry_pg_test.go` | user |  |
| `password_history_pg_test.go` | user |  |
| `password_history_test.go` | credential |  |
| `permission_outside_tx_pg_test.go` | user |  |
| `platform_permission_test.go` | access |  |
| `post_pg_test.go` | org |  |
| `post_status_pg_test.go` | org |  |
| `relationship_mutation_contract_test.go` | 根测试包（后挪到 internal/test/repocheck，扫整个 service） | 读 role.go、user.go 源码；也可拆成 role、user 各一份；按路径读源码，见附录 C |
| `role_dept_ids_limit_pg_test.go` | role | 用到其他子包未导出的 2 个符号，其中 1 个只有测试用：access.maxRoleDeptIds（建议把相应断言拆到所属子包，拆不开再导出） |
| `role_dormant_grant_pg_test.go` | role |  |
| `role_dormant_loosen_pg_test.go` | role |  |
| `role_expiring_grant_pg_test.go` | role |  |
| `role_grant_effects_pg_test.go` | identity |  |
| `role_members_pg_test.go` | role | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `role_permissions_grant_test.go` | role |  |
| `role_permissions_pg_test.go` | role |  |
| `role_permissions_site_test.go` | role |  |
| `role_protection_test.go` | role、guard（源码检查部分后挪到 internal/test/repocheck） | 用到其他子包未导出的 4 个符号，都已在正式代码的导出清单里；按路径读源码，见附录 C |
| `role_relationship_integrity_test.go` | 根测试包（后拆到 role、menu） | 读 role.go、menu.go 源码；也可拆成 role、menu 各一份；按路径读源码，见附录 C |
| `role_scope_escalation_pg_test.go` | role | 用到其他子包未导出的 2 个符号，都已在正式代码的导出清单里 |
| `role_scope_preview_pg_test.go` | role |  |
| `role_validity_grant_pg_test.go` | role |  |
| `role_workspace_dept_scope_pg_test.go` | role |  |
| `seed_text_pg_test.go` | menu |  |
| `seed_text_test.go` | 根测试包 | 对照 shared.sql 与 i18n |
| `self_lockout_pg_test.go` | menu |  |
| `session_revocation_transaction_contract_test.go` | user | 读 user.go 与 ../member/member.go，相对路径多一层 ../；按路径读源码，见附录 C |
| `storage_config_backup_pg_test.go` | storage | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `storage_config_pg_test.go` | storage | 用到其他子包未导出的 11 个符号，其中 4 个只有测试用：attachment.attachmentStorageDriver.Plan, attachment.defaultStorageConfig, attachment.resolveStorageCredentials, attachment.type storageCredentials（建议把相应断言拆到所属子包，拆不开再导出）；按路径读源码，见附录 C |
| `storage_migration_pg_test.go` | storage | 用到其他子包未导出的 5 个符号，都已在正式代码的导出清单里 |
| `storage_probe_test.go` | storage | 用到其他子包未导出的 3 个符号，其中 1 个只有测试用：attachment.storageErrorDetail（建议把相应断言拆到所属子包，拆不开再导出） |
| `tenant_admin_guard_pg_test.go` | user | 用到其他子包未导出的 1 个符号，其中 1 个只有测试用：guard.tenantGrantLockKey（建议把相应断言拆到所属子包，拆不开再导出） |
| `tenant_grant_lock_pg_test.go` | role | 用到其他子包未导出的 1 个符号，其中 1 个只有测试用：guard.tenantGrantLockKey（建议把相应断言拆到所属子包，拆不开再导出） |
| `tree_build_test.go` | menu | 用到其他子包未导出的 1 个符号，其中 1 个只有测试用：org.buildVisibleDeptTree（建议把相应断言拆到所属子包，拆不开再导出） |
| `user_avatar_pg_test.go` | user |  |
| `user_avatar_test.go` | user |  |
| `user_batch_pg_test.go` | user | 用到其他子包未导出的 2 个符号，其中 2 个只有测试用：session.ensureSessionVersionTx, session.sessionPrincipalAdmin（建议把相应断言拆到所属子包，拆不开再导出）；按路径读源码，见附录 C |
| `user_csv_roundtrip_pg_test.go` | user | 用到其他子包未导出的 1 个符号，都已在正式代码的导出清单里 |
| `user_dept_scope_pg_test.go` | user | 用到其他子包未导出的 2 个符号，都已在正式代码的导出清单里 |
| `user_import_length_test.go` | user |  |
| `user_import_limit_test.go` | user |  |
| `user_import_pg_test.go` | user |  |
| `user_list_names_pg_test.go` | user |  |
| `user_lock_reset_pg_test.go` | user | 用到其他子包未导出的 8 个符号，其中 5 个只有测试用：credential.managedPasswordSlots, credential.newPasswordVerifySlots, credential.newTenantPasswordSlots, credential.tenantPasswordSlots.acquire, credential.type passwordVerifySlots（建议把相应断言拆到所属子包，拆不开再导出） |
| `user_preferences_pg_test.go` | user |  |
| `user_preferences_test.go` | user |  |
| `verify_rate_pg_test.go` | user | 用到其他子包未导出的 1 个符号，其中 1 个只有测试用：credential.currentPasswordAccountLimit（建议把相应断言拆到所属子包，拆不开再导出） |

## 附录 C：按路径读源码或扫描目录的测试

29 个。「读的路径」是现在的相对路径（相对 `internal/service/system/`）。搬家后路径以测试所在子包目录为起点，多一层 `../`。

**改的时候要特别看两件事**：一是被检查的函数如果在第 0 步挪到了别的文件或子包（比如 `user.go` 里的平台超管保护挪到 `guard`），测试要改成读新位置；二是「源码里不应出现某段文字」这类反向断言，读错文件时会照样通过，要逐条确认读的是对的文件。

| 测试 | 读的路径 | 建议去向 | 要改什么 |
| --- | --- | --- | --- |
| `oper_log_module_test.go` | `WalkDir("../..")`（即 `internal/`） | auditlog | 改成 `../../..`，仍指 `internal/`；改错不会失败，只会少收集操作对象类型 |
| `object_storage_test.go` | `object_storage.go` | attachment | `objectstore.Open(` 的扫描已挪到 `internal/test/repocheck/object_storage_client_test.go`，扫整个 `internal/` |
| `empty_result_test.go` | `WalkDir(".")` | 根测试包 | 留在根目录不用改；搬走就会少扫 |
| `goframe_structure_test.go` | 整个 `internal/service` 和 `internal/` | 根测试包 | 留在根目录不用改 |
| `orm_contract_test.go` | 整个 `internal/service` | 根测试包 | 留在根目录不用改 |
| `orm_usage_test.go` | `dept.go`、`login_log.go`、`menu.go`、`oper_log.go`、`oper_log_tenant_activity.go`、`role.go`、`user.go` | 根测试包 | 改成 `org/dept.go`、`auditlog/…`、`menu/menu.go`、`role/role.go`、`user/user.go` |
| `account_validity_contract_test.go` | `auth.go`、`user.go`、`online.go`、`role.go`、`menu.go`、`exporttask/export_task.go`，以及 cmd、middleware、api、model、controller 的文件 | 根测试包（后挪到 internal/test/repocheck） | 子包路径；检查的「账号是否生效」逻辑有一部分挪到了 `access`（`auth_security.go` 拆出的部分），要确认读的仍是含被检查代码的文件 |
| `role_protection_test.go` | `menu.go`、`role.go`、`user.go`（借用 `account_validity_contract_test.go` 的 `readAccountValiditySource`） | 源码检查部分放根测试包（后挪到 internal/test/repocheck），其余随 role、guard | 拆成两半；`user.go` 里的平台超管保护已挪到 `guard` |
| `relationship_mutation_contract_test.go` | `role.go`、`user.go` | 根测试包（后挪到 internal/test/repocheck，扫整个 service） | 子包路径 |
| `role_relationship_integrity_test.go` | `role.go`、`menu.go` | 根测试包（后拆到 role、menu） | 子包路径 |
| `dept_leader_lock_test.go` | `dept.go`、`user.go` | 根测试包 | 子包路径 |
| `long_io_transaction_contract_test.go` | `field_permission_export.go`、`session_version.go`、`user.go`、`exporttask/export_task.go`，以及 tenant/backup、devtool、agentmanager、monitor、member、tenancy、controller、model 的文件 | 根测试包（备份、代码生成、Agent 安装包三项后挪到 service/tenant/backup、service/devtool、service/agentmanager） | 子包路径（`access/`、`session/`、`user/`） |
| `data_lifecycle_contract_test.go` | member、configcenter、cron 的文件，`exporttask/export_task.go` | 根测试包（后拆到 service/member、internal/test/repocheck） | 留在根目录不用改 |
| `content_member_structure_test.go` | `../content/cms.go`、`../member/member.go` | 根测试包（后挪到 internal/test/repocheck） | 留在根目录不用改 |
| `init_sql_test.go` | `../../../manifest/sql/*.sql` | 根测试包 | 留在根目录不用改 |
| `session_revocation_transaction_contract_test.go` | `user.go`、`../member/member.go` | user | `../member` 改成 `../../member` |
| `auth_session_contract_test.go` | `auth.go` | auth | 读 `member.go`、`member_session.go` 的部分已挪到 `service/member/member_session_test.go` |
| `attachment_batch_sign_test.go` | `attachment.go`、`attachment_secure.go` | attachment | 读 `member.go` 的部分已挪到 `service/member/member_avatar_test.go` |
| `attachment_sign_transaction_contract_test.go` | `attachment.go` | attachment | 读 `data_scope.go` 的部分已挪到 `service/system/access/data_scope_test.go` |
| `attachment_test.go`、`attachment_generated_test.go` | `attachment.go` | attachment | 同目录，不用改 |
| `attachment_antivirus_test.go` | 测试自己建的临时目录 | attachment | 不用改 |
| `online_test.go` | `online.go`、`session_version.go`、`user.go` | session | `user.go` 改成 `../user/user.go` |
| `user_batch_pg_test.go` | `user.go` | user | 同目录，不用改 |
| `storage_config_pg_test.go` | `storage_config.go` | storage | 被检查的配置读取部分已挪到 `attachment`，确认检查的是哪段 |
| `gallery_test.go` | `gallery.go` | gallery | 同目录，不用改 |
| `dict_transfer_pg_test.go` | `dict_transfer.go` | dict | 同目录，不用改 |
| `database_maintenance_test.go` | `exporttask/export_task.go`、`../tenant/tenant.go`、`../tenant/backup/tenant_backup.go` | maintenance（租户删除、恢复两项后挪到 service/tenant、service/tenant/backup） | 多一层 `../` |
| `export_retention_pg_test.go` | `exporttask/export_task.go` | maintenance | 改成 `../exporttask/export_task.go` |
