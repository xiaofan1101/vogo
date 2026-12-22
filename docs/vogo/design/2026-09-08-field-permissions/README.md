# 角色权限设计预览

正式接入后的现状见 [角色权限](../../features/security/role-permissions.md)，登录后的实际页面验收见 [角色权限验收记录](../../history/2026-09-08-role-permission-acceptance.md)；本目录中的 HTML 原型继续作为设计快照保留。

本目录包含字段、功能、数据与开放 API 权限的设计方案和可操作原型。没有接入后台 API，不会修改数据库、凭证或真实角色授权。

- [角色权限工作区方案](role-permissions.md)：功能、数据、开放 API 的交互、现有能力、拟定策略和接入边界。
- [字段权限完整方案](design.md)：全资源覆盖、权限语义、后端执行、兼容方式和完成条件。
- [全表清单](inventory.md)与[完整列定义](inventory.json)：92 张表、1,401 个列定义，仅有结构元数据。
- [功能与 API 目录](permission-catalog.json)：65 个页面、375 项操作、4 个外部集成入口，来源见[只读生成脚本](build-permission-catalog.py)。
- [本次设计检查](../../history/2026-09-07-role-permission-prototype-acceptance.md)与[上一版字段检查](../../history/2026-09-07-field-permission-prototype-acceptance.md)：交互结果、视觉对照、截图和未验证项。

## 打开原型

在仓库根目录运行：

```sh
python3 -m http.server 5678 --bind 127.0.0.1 --directory docs/vogo/design/field-permissions
```

本次交付时本地服务已启动，可直接打开[功能权限](http://127.0.0.1:5678/#features)、[数据权限](http://127.0.0.1:5678/#scope)、[字段权限](http://127.0.0.1:5678/#fields)、[API 权限](http://127.0.0.1:5678/#api)。手动启动的服务可用 `Ctrl+C` 结束。

## 可体验的操作

1. 功能权限：按模块查找页面和操作；授予查看、全部授权或撤销；页面入口与操作联动，租户角色不能授予平台页面。
2. 数据权限：四种基础范围、补充部门及子部门、切换示例账号、查看哪些记录能看到以及原因。
3. 字段权限：按模块、资源、字段名定位；筛选敏感和自定义字段，批量设置访问方式或恢复默认。系统固定字段不可选，业务生成字段不能提升为可编辑。
4. API 权限：按开放服务查看接口，搜索名称 / 方法 / 路径 / 权限码，单项或批量授权，查看凭证与资源范围。后台管理接口不进入此目录。
5. 跨页签修改后统一预览，按四类权限核对旧值和新值，逐项撤销、撤销上一步、放弃或保存演示。
6. 体验空结果、深浅主题、窄屏导航和固定底部保存区。字段模式和数据范围支持方向键。

批量按钮常驻，筛选或切换列表时清空勾选；记录离开筛选结果时清理不可见选择。保存仅更新当前内存基线，刷新恢复演示初始值。原型不发起业务 API 调用。

## 设计数据与正式授权的区别

字段左侧 75 个主要资源示例来自 51 张业务资源表和 24 张只读记录表。关联、从属及内部表在清单中说明归属，不作为独立任意可编辑的表。字段名称、可编辑能力和敏感标签部分由结构推导，正式目录须逐 API 核定输入、输出、派生值及实际操作，不能复制为生产权限策略。

功能目录来自当前初始化 SQL，不能代替实际数据库菜单与路由覆盖检查。API 路由确实存在，但 `openapi:*` 角色规则及外部凭证绑定是新增设计，尚未实现。示例组织、账号和记录都是虚构数据，预览只解释当前角色规则。

图标来自项目已安装的 Iconify Lucide 图标集，未使用远程资源。原型文案为中文；生产中英文、加载失败、并发保存、权限回收和真实越权请求验收属于正式接入工作。

## 静态检查

```sh
python3 docs/vogo/design/2026-09-08-field-permissions/build-permission-catalog.py
node --check docs/vogo/design/2026-09-08-field-permissions/preview.js
node --check docs/vogo/design/2026-09-08-field-permissions/authorization.js
web/node_modules/.bin/eslint -c web/eslint.config.mjs docs/vogo/design/2026-09-08-field-permissions/preview.js docs/vogo/design/2026-09-08-field-permissions/authorization.js
web/node_modules/.bin/oxfmt --check docs/vogo/design/2026-09-08-field-permissions/index.html docs/vogo/design/2026-09-08-field-permissions/preview.css docs/vogo/design/2026-09-08-field-permissions/authorization.css docs/vogo/design/2026-09-08-field-permissions/preview.js docs/vogo/design/2026-09-08-field-permissions/authorization.js
git diff --check
```

浏览器检查使用 Codex 内置浏览器。未运行正式前端构建、服务端授权或真实凭证集成回归：本次没有修改运行时代码，不以设计验证替代生产授权验收。
