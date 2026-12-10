# 角色权限正式应用验收

> 2026-09-10 更新：本文为 9 月 8 日验收记录。旧数组字段别名转换已删除，当前只接受字段目录中的编码，未知编码会被拒绝。

日期：2026-09-08。对象为已登录的本地后台 `http://127.0.0.1:8888/admin/#/system/role`，使用当前主应用构建及 Go Server；5678 端口的设计原型不作为本次验收对象。下面的浏览器检查已通过，服务端校验使用真实 PostgreSQL 事务回滚测试补充。

后续修正：用户指出字段权限业务资源的平铺方式与已批准设计不一致。现已改为十个可折叠模块并校正资源顺序，补齐已配置标记；本次导航的截图、交互和验证结果见 [业务资源导航验收](2026-09-08-field-resource-navigation-acceptance.md)。以下原验收记录保留历史检查范围。

## 实际交互

| 范围           | 验收行为与结果                                                                                                                                                    |
| -------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 基本信息及保护 | 新角色草稿可填写名称和编码、切换永久 / 指定有效期。超级管理员角色受保护的授权控件禁用，无变更时保存禁用。                                                         |
| 功能权限       | 搜索“新增用户”，选择操作自动带上页面入口；撤销入口清空其操作，撤销上一步恢复。批量授予查看保留原有新增许可，搜索切到其他页面时取消旧选择。                        |
| 数据权限       | 本人范围与部门及子部门范围分别计算；选择技术部门后预览为 1 个部门。草稿范围与真实账号当前合并范围分别展示，不把草稿当成已生效授权。                               |
| 字段权限       | 搜索邮箱并在草稿中改为只读，数量及“仅已调整”筛选同步更新。部门“负责人”合并后只有 `leader` 一行，变更预览只产生一项，逐项撤销恢复默认。                            |
| API 权限       | 目录只列配置读取、原始配置、订阅与任务触发四项对外接口。搜索 POST 仅返回任务触发；详情包含凭证、资源范围及角色校验说明。后台管理接口未混入 API 目录。             |
| 跨页签草稿     | 基本信息及四类权限共 11 项变更，预览按 5 组展示；撤销单项后为 10 项，撤销上一步恢复 11 项。返回触发未保存提示，继续编辑保留草稿，放弃全部后归零。                 |
| 收尾           | 新增草稿没有保存成角色；管理员及普通角色的验收改动均已撤销。角色列表仍为原 3 条，修改时间未变化。恢复浏览器原始尺寸，主题恢复并保持“跟随系统”，页面无未保存变更。 |

浏览器使用有权管理角色的账号检查不同角色配置，没有冒充普通用户登录。真实越权、保存事务和撤权效果由下面的服务端回归验证；没有为了验收修改真实角色、签发凭证或改变既有 API 绑定。

## 视觉检查与修复

采用 1440 × 900 桌面、1024 × 768 平板、390 × 844 手机 CSS 视口。截图直接保存浏览器返回的原始 JPEG，并裁定截取区域为实际视口；未进行图像修补。

| 发现                                                       | 修复及复查结果                                                                                                                                  |
| ---------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| 数据预览内的复选框被外层 label 样式影响，文字与方框错位。  | 选择器限定为预览区域的直接子标签，复选框恢复行内对齐。                                                                                          |
| 手机保存区落在视口外，标题和返回图标受挤压，页签空间不足。 | 工作区内部滚动，底部操作区留在视口内；返回按钮固定尺寸，图标宽度实测 14px，五个页签完整显示。                                                   |
| 平板仍保留过宽资源侧栏，字段内容拥挤。                     | 1250px 以下使用资源选择器；1024px 下表格宽度与容器一致，没有横向溢出。                                                                          |
| 部分资源名直接使用长表注释，部分字段只有英文标识。         | 77 个资源使用明确中英文业务名称，补齐 170 项字段中文标签，标识仍单独显示。                                                                      |
| 根数组输出把 `.leader` 等传输路径误作为独立业务字段。      | 修正生成器并统一输入 / 输出字段；最终 77 个资源、1788 个字段、295 条受保护路由、38 条专用路由、92 张表的清单保持一致。45 个旧标识保留兼容映射。 |

[布局度量记录](screenshots/role-permission-acceptance/production/metrics.json) 中，16 个场景的文档宽度均等于视口宽度；底部操作区均位于视口内。桌面保存区底边 863px，平板 735px，手机 821px。字段、功能、数据和 API 内容均已实际检查。

| 页面 | 桌面浅色                                                                              | 桌面深色                                                                             | 窄屏                                                                                                                                                                                                                                                                  |
| ---- | ------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 功能 | [截图](screenshots/role-permission-acceptance/production/functions-desktop-light.jpg) | [截图](screenshots/role-permission-acceptance/production/functions-desktop-dark.jpg) | [手机](screenshots/role-permission-acceptance/production/functions-mobile-light.jpg)                                                                                                                                                                                  |
| 数据 | [截图](screenshots/role-permission-acceptance/production/data-desktop-light.jpg)      | [截图](screenshots/role-permission-acceptance/production/data-desktop-dark.jpg)      | [手机浅色](screenshots/role-permission-acceptance/production/data-mobile-light.jpg)、[手机深色](screenshots/role-permission-acceptance/production/data-mobile-dark.jpg)                                                                                               |
| 字段 | [截图](screenshots/role-permission-acceptance/production/fields-desktop-light.jpg)    | [截图](screenshots/role-permission-acceptance/production/fields-desktop-dark.jpg)    | [手机浅色](screenshots/role-permission-acceptance/production/fields-mobile-light.jpg)、[手机深色](screenshots/role-permission-acceptance/production/fields-mobile-dark.jpg)、[平板合并字段](screenshots/role-permission-acceptance/production/fields-tablet-dark.jpg) |
| API  | [截图](screenshots/role-permission-acceptance/production/api-desktop-light.jpg)       | [截图](screenshots/role-permission-acceptance/production/api-desktop-dark.jpg)       | [手机浅色](screenshots/role-permission-acceptance/production/api-mobile-light.jpg)、[手机深色](screenshots/role-permission-acceptance/production/api-mobile-dark.jpg)                                                                                                 |

最后一次重新载入后，控制台没有 error。仍有既有 StorageManager 空前缀 warning；本次没有改动存储组件或调用其清理方法。

## 测试与构建

- 先增加复现：根数组字段不得包含空路径段；旧 `.leader:hidden` 必须约束规范字段。修复前测试失败，修复后通过。
- `go test ./...` 通过；涵盖字段目录、旧规则归一化、隐藏 / 只读限制、多角色合并、未登记别名拒绝及省略 / 清空语义。
- 真实 PostgreSQL 8 项事务回滚回归通过：旧字段配置读取及规范保存、四类权限原子保存和过期版本、API 跨租户 / 有效期 / 撤销、只读字段和 HTTP DTO 绑定、只读配额、导出撤权、配置客户端权限及凭证范围、任务触发前重新验证旧认证身份。
- `pnpm -F @vben/web-antd-vogo run typecheck` 通过。
- `pnpm exec vitest run --dom --maxWorkers=2` 指定 `permission-draft.test.ts`、`field-permission-matrix.test.ts`、`system-role.test.ts`、`role-validity.test.ts`，4 个文件 11 个测试通过；上一轮完整前端回归的 48 个文件、185 个测试结果见接入记录。
- `python3 apps/server/hack/tools/field-catalog/field_catalog.py --check`、`pnpm build:antd-vogo`、嵌入前端的 Server 构建通过。启动后 `/admin/`、`/api/v1/health` 均为 200，并再次从已登录浏览器检查新目录。
- `git diff --check` 通过。没有提交代码。

PostgreSQL 测试使用项目现有回滚夹具，不执行 CI 清库流程。完整 CI 的专用数据库全套集成回归仍需在 CI 执行。未进行英文长文案的完整浏览器验收、多人真实并发编辑或真实第三方调用；并发冲突及外部入口权限边界已由自动化回归覆盖。

## 跨层同步与主动补充的逻辑

前端修改限于布局；后端同步字段目录、别名归一化、角色读取 / 保存与多角色有效规则。资源中英文及字段中文目录同步更新；本次未改变 HTTP 参数结构、共享类型或数据库结构，因此不新增迁移和 DAO 生成。注释、测试及正式接入记录同步更新。

主动补充的逻辑：兼容旧数组字段标识，避免合并重复展示项后丢失已有限制。旧、新标识按隐藏、只读、可编辑的严格顺序合并，只接受目录登记的别名。权限语义复核点是：旧投影上的只读或隐藏会统一限制相同业务字段，可能收紧编辑能力；不会自动放宽权限，也不批量修改真实角色记录。未新增其他业务功能。

## 角色抽屉专项验证（菜单树调整前）

浏览器使用真实角色管理组件和独立模拟请求，目录包含 466 个菜单节点、63 个页面。没有使用真实账号保存角色或访问真实业务数据；本次结果不代替已登录账号的联调验收。

- 右侧打开、默认基本信息、重新打开恢复默认页签，关闭后列表原 DOM 保留。桌面 1600 × 1000 的抽屉宽 1440px；手机 390 × 844 无横向溢出，保存栏可见且底边为 844px。
- 功能权限实际只挂载 10 个页面卡片，跨页勾选和页签内筛选状态保留，搜索覆盖尚未渲染的页面；同次打开切换页签只请求一次工作区。桌面和手机各打开一次，总计两次工作区请求；业务写入次数为零，控制台无 error。
- 遮罩和 Esc 触发未保存提示，继续编辑保留草稿，确认放弃后关闭。自动化回归另验证：仅保存基本信息时，未打开页签中的菜单、数据、字段、API 权限及版本字段仍完整提交。
- 10 个相关测试文件、38 项测试通过，覆盖抽屉生命周期、授权算法、目录索引、分页选择和国际化。
- `pnpm -F @vben/web-antd-vogo run typecheck`、`pnpm build:antd-vogo`、受影响文件的 ESLint / Stylelint 及 `git diff --check` 通过。构建仍提示既有公共资源超过 2000 kB；本地 Node 22.16.0 低于 engines 要求，完整 CI 仍需使用仓库规定版本。没有重新打包或重启本地 Go 服务，本轮未执行后端与数据库测试。

截图：[桌面基本信息](screenshots/role-permission-acceptance/role-drawer/role-drawer-desktop-basic.png)、[桌面功能权限](screenshots/role-permission-acceptance/role-drawer/role-drawer-desktop-functions.png)、[手机基本信息](screenshots/role-permission-acceptance/role-drawer/role-drawer-mobile-basic-dark.png)、[手机功能权限](screenshots/role-permission-acceptance/role-drawer/role-drawer-mobile-functions-dark.png)、[手机分页与保存栏](screenshots/role-permission-acceptance/role-drawer/role-drawer-mobile-pagination-dark.png)。布局及请求记录见 [验收度量](screenshots/role-permission-acceptance/role-drawer/role-drawer-metrics.json)。

## 功能权限菜单树调整

本次调整使用现有菜单目录的 `pid` / `type`，保留后端返回的 `sort, id` 顺序及菜单标题本地化。没有修改后台接口、共享请求类型、授权算法、租户边界或 SQL；中英文文案、组件测试、索引测试及抽屉状态测试同步更新。窄屏使用同一菜单树的分组选择器，并提供“加入批量选择”。

浏览器在隔离预览中运行真实 `RoleEdit` 与功能权限组件，使用已有设计快照转换的 63 个页面作为模拟目录；不读取或保存真实角色。验证结果：

- 桌面 1280 × 720 的浅色及深色布局，左侧显示目录及页面，右侧仅有 1 个页面面板；用户管理页只挂载其 12 项操作。
- 切换页面和批量勾选不会产生授权变更；执行“授予查看”后仅更新抽屉草稿。操作码搜索保留上级目录，切换基本信息再回来仍保留搜索和草稿，同次打开目录读取 1 次、业务写入 0 次。
- 手机 390 × 844 的中文、英文深色布局均无页面或操作区横向溢出；菜单选择器可选择组内页面，批量目标保留，底部操作栏底边为 844px。
- 浏览器 error 日志为空。新增行为测试覆盖嵌套菜单归属、搜索展开、跨页面选择、禁用页面、入口与操作依赖、撤销后筛选结果更新；原有惰性加载与跨页签草稿保留继续回归。
- `pnpm test:unit`：132 个测试文件、776 项测试通过。主应用类型检查、受影响文件的 ESLint / Stylelint 及 `git diff --check` 通过；全量测试仍有既有图标网络解析和 Sortable mock 提示。本轮没有执行生产构建或后端测试，Node 版本提示沿用前述环境限制。

主动补充的逻辑：搜索自动展开匹配路径，便于从完整菜单中定位页面；全选旁显示可授权页面数，便于核对跨目录的批量范围。仅改变导航和提示，不自动授权；复核点是筛选与全选显示的页面范围，相关行为由组件测试覆盖。

这里验证的是实际组件与模拟目录的交互；生产账号的保存、后端鉴权与数据库行为没有重新执行，不把本次浏览器结果作为这些链路的新增验收结论。原型目录继续保留历史设计快照，最新运行方式以本节及主应用组件为准。

## 正式接入的验证清单

- [x] 真实目录、四页签、统一草稿/预览/撤销、并发保存保护。
- [x] 前端 48 个测试文件、185 个测试通过，含实际 Ant Design 只读/隐藏控件与跨账号异步响应隔离。
- [x] 主应用 `pnpm -F @vben/web-antd-vogo run typecheck`。
- [x] 后端 `go test ./...`；涉及 HTTP 的测试在允许本地监听端口的环境运行。
- [x] PostgreSQL 事务回滚回归：四类权限原子保存、过期版本、跨租户/角色有效期/撤销、只读字段及 HTTP DTO 绑定、只读配额、导出撤权、配置客户端新旧凭证和资源范围、任务旧认证身份及令牌轮换。
- [x] 字段目录、API 契约、权限矩阵生成和 `git diff --check`。
- [x] `pnpm build:antd-vogo`、内嵌前端的 Server 构建；最新版本地后台 `/admin/` 与 `/api/v1/health` 均返回 200。
- [x] 登录后的实际页面深浅色、桌面 / 平板 / 手机及操作验收；修复布局、资源文案和数组字段重复项，见上文。

完整 CI 的专用 PostgreSQL 全套集成回归仍以 CI 为准。本地没有执行会重置数据库的 CI 初始化流程。当前 Node 22.16.0 低于仓库 engines 要求，pnpm 给出版本提示；类型与单元测试已通过，CI 应继续使用仓库规定版本。
