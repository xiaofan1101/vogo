# 主应用前端规则

本文件补充仓库根规则，适用于 `apps/web-antd-vogo/` 及其使用的前端共享包；下面的 `src/` 路径指主应用，共享包沿用自身目录结构。

- 使用 Vue 3、TypeScript、Vben Admin、Ant Design Vue 现有模式；Vue 文件用 `<script setup lang="ts">`，组件声明 `defineOptions({ name: 'Xxx' })`。
- 测试放在被测代码所在目录的 `__tests__` 里：页面测试放 `views/<模块>/<页面>/__tests__/`，`api`、`store`、`utils`、`layouts` 等目录的测试放各自的 `__tests__/`；只有跨多个模块的页面约定检查（列宽、状态列、列表展示等）放 `views/__tests__/`。
- API 函数放 `src/api/`，命名为 `xxxApi`，类型与函数放同文件或同模块。接口变化同步 API、类型和页面调用，不做后端未实现的假功能。
- 路由放 `src/router/routes/modules/`，路径和菜单命名与后端菜单、权限一致；UI 调整后用浏览器或截图验证关键页面。
- 界面文字用 `$t`，中英文语言文件都要写，不在模板里写死中文或中文标点（列表连接用 `joinList`，「标签：」「标签：值」「文字（说明）」分别用 `utils/list-text.ts` 的 `labelText`、`labelValue`、`withNote`）。时间显示用 `@vben/utils` 的 `formatDateTime`（表格列用 `utils/date-time-cell.ts` 的 `renderDateTimeCell`），不用 `toLocaleString`；日期时间选择器按带时区偏移的 RFC 3339（`YYYY-MM-DDTHH:mm:ssZ`）收发，区间筛选用 `utils/list-filters.ts` 换算。「今天」「现在」按界面时区取：用 `utils/interface-time.ts` 的 `interfaceNow`、`parseInterfaceTime`，不用 `dayjs()`；选择器的界面时区换算由 `adapter/date-picker-timezone.ts` 统一处理（bootstrap 安装），页面测试挂真实选择器时要调用 `setupDatePickerTimezone()`。后端返回的报错和后端定义的名称、说明已按界面语言翻译，直接显示 `message` 等字段；需要按错误分支处理时判断 `reason`，不按提示文字判断，也不在前端再翻译后端的文字或编码（内置菜单标题、内置字典标签也由后端按界面语言返回）。缓存后端返回的文字要按语言分开；切换语言时内置菜单标题按新语言重新取（`router/menu-titles.ts`），当前页面会重新加载。`navigation.json` 只放前端自己声明的路由和页面标题。

## 运行与验证

以下命令在仓库根目录执行，优先本地开发循环：

- 开发：`pnpm dev:antd-vogo`。
- 主应用代码：`pnpm -F @vben/web-antd-vogo run typecheck`；跨工作区类型变化用 `pnpm check:type`。
- 行为回归：`pnpm exec vitest run --dom <相关测试文件>`；影响共享包或需要全量回归时用 `pnpm test:unit`。
- 构建验证按需用 `pnpm build:antd-vogo`。`pnpm build:vogo`、`pnpm package:vogo` 只用于明确要求的整套发布构建与打包。
