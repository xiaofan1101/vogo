# 主应用前端规则

本文件补充仓库根规则，适用于 `apps/web-antd-vogo/` 及其使用的前端共享包；下面的 `src/` 路径指主应用，共享包沿用自身目录结构。

- 使用 Vue 3、TypeScript、Vben Admin、Ant Design Vue 现有模式；Vue 文件用 `<script setup lang="ts">`，组件声明 `defineOptions({ name: 'Xxx' })`。
- API 函数放 `src/api/`，命名为 `xxxApi`，类型与函数放同文件或同模块。接口变化同步 API、类型和页面调用，不做后端未实现的假功能。
- 路由放 `src/router/routes/modules/`，路径和菜单命名与后端菜单、权限一致；UI 调整后用浏览器或截图验证关键页面。

## 运行与验证

以下命令在仓库根目录执行，优先本地开发循环：

- 开发：`pnpm dev:antd-vogo`。
- 主应用代码：`pnpm -F @vben/web-antd-vogo run typecheck`；跨工作区类型变化用 `pnpm check:type`。
- 行为回归：`pnpm exec vitest run --dom <相关测试文件>`；影响共享包或需要全量回归时用 `pnpm test:unit`。
- 构建验证按需用 `pnpm build:antd-vogo`。`pnpm build:vogo`、`pnpm package:vogo` 只用于明确要求的整套发布构建与打包。
