# antd 提示和确认框跟随主题与文字方向

状态：未实施。2026-12-20 用户要求把这个问题写进方案，并定了 D1：统一设置全局配置（做法一）。其余分析、取舍和步骤是我（Claude）拟的，用户没有单独表态。问题按 ant-design-vue 4.2.6 源码推断，还没在浏览器里实测，第 1 阶段先复现。

## 1. 背景

### 1.1 现状

下文路径相对 `apps/web-antd-vogo/src/`，数量不含测试：

| 调用 | 次数 | 文件数 |
| --- | --- | --- |
| `message.success/error/warning/info/loading…` | 335 | 141 |
| `Modal.confirm/info/success/error/warning…`（静态方法） | 88 | 60 |
| `notification.*` | 4 | 3 |

其中 9 个是组件以外的 `.ts` 文件，例如 [request.ts](../../../apps/web-antd-vogo/src/api/request.ts) 的统一报错、[access.ts](../../../apps/web-antd-vogo/src/router/access.ts) 生成路由时的加载提示。另有 40 个测试文件在模拟这些方法。

[app.vue](../../../apps/web-antd-vogo/src/app.vue) 用 `ConfigProvider` 设置了语言、文字方向（阿拉伯语从右往左）和主题（暗色、紧凑），外面包了 antd 的 `<App>`，但没有任何地方调用 `App.useApp()`。

### 1.2 为什么可能有问题（源码依据）

ant-design-vue 4.2.6：

- `message`、`notification` 的静态方法自己渲染到 `body`，从右往左只看模块内的 `rtl` 变量，要调用 `message.config({ rtl: true })` 才会改。项目里没有调用。
- `Modal.confirm` 等静态方法用 `globalConfigForApi` 包一层 `ConfigProvider`（`modal/confirm.js`）。`globalConfigForApi` 的内容来自 `ConfigProvider.config()`。页面上的 `ConfigProvider` 组件只把**语言**同步过去（`config-provider/index.js` 第 127 行），**主题和方向不同步**，项目也没有调用 `ConfigProvider.config()`。

可能的表现：阿拉伯语下，提示和确认框仍是从左往右排；暗色模式下，确认框仍是亮色。语言没有问题。

### 1.3 官方怎么说

- ant-design-vue 4 的 `App` 组件提供 `App.useApp()`，取得能读到上下文（主题、方向、语言）的 `message`、`modal`、`notification`。官方推荐组件里这样用。
- 静态方法要跟随全局设置，官方提供 `ConfigProvider.config()`（主题等）和 `message.config()`、`notification.config()`（`rtl` 等）。

## 2. 目标与完成标准

1. 阿拉伯语下，`message`、`notification`、`Modal` 确认框都从右往左排；切换语言后立即生效。
2. 暗色、紧凑主题下，三者的样式和页面一致；切换主题后立即生效。
3. 有测试证明前两条；浏览器里截图核对阿拉伯语和暗色模式。
4. 组件外的调用（统一报错、生成路由时的提示）同样满足，包括应用挂载前的那几次调用。

## 3. 要你定的事

### D1：用哪种做法（用户已定：做法一）

用户 2026-12-20 定：做法一，统一设置全局配置。下面保留当时的对比。

| | 做法一（采用）：统一设置全局配置 | 做法二：改用 `App.useApp()` |
| --- | --- | --- |
| 怎么做 | 在 `app.vue` 监听主题和方向，变化时调用 `ConfigProvider.config({ theme, direction })`、`message.config({ rtl })`、`notification.config({ rtl })`；启动时在路由安装前先调用一次 | 在 `<App>` 里放一个组件取 `App.useApp()`，把三个对象存进 `#/utils/feedback.ts`；全部调用改为从这里取；加 lint 规则禁止直接用静态方法 |
| 改动量 | 1–2 个文件 | 约 200 个文件和 40 个测试文件的模拟 |
| 组件外、挂载前的调用 | 天然覆盖 | 应用挂载前 `App.useApp()` 还拿不到：路由在 `app.mount` 之前安装（[bootstrap.ts](../../../apps/web-antd-vogo/src/bootstrap.ts) 第 79 行和第 96 行），首次导航时 `access.ts` 的提示会落空，要另加挂载前的兜底 |
| 官方立场 | 官方为静态方法提供的全局配置接口 | 官方推荐的组件内用法 |

推荐做法一的理由：问题出在静态方法读不到主题和方向，官方为此提供了全局配置接口。做法一一次覆盖全部调用，包括组件外和挂载前的。做法二要改约 200 个文件，挂载前的调用仍要另外兜底，等于两套写法并存。

## 4. 做法要点

- 在 `app.vue` 的 `tokenTheme`、`direction` 计算之后加一个 `watchEffect`，调用上述三个配置接口；`bootstrap.ts` 在 `app.use(router)` 之前，按当前偏好先调用一次。
- `ConfigProvider.config()` 的类型声明里有没有 `direction`，第 1 阶段核实。没有的话，确认框的方向改由 `Modal.confirm` 的 `direction` 参数统一传入：项目已有确认框的封装就改封装，没有就加一个小工具函数，并用 lint 规则禁止直接调用 `Modal.confirm`。
- 在[前端开发规范](../development/frontend.md)第 11 节「报错与提示」写明：主题和方向由 `app.vue` 统一设置，页面直接用 `message`、`Modal.confirm`。

## 5. 执行顺序

每个阶段单独提交，完成后停下汇报，不推送。

| 阶段 | 内容 | 完成标准 |
| --- | --- | --- |
| 1 | 复现：挂载 `app.vue` 同样的 `ConfigProvider`（方向从右往左、暗色），调用 `message.success`、`Modal.confirm`、`notification.open`，断言渲染结果带 `-rtl` 类名、暗色样式；浏览器里切到阿拉伯语和暗色模式截图 | 测试失败、截图能看到问题，才继续；**复现不出来就停下汇报**，本方案作废 |
| 2 | 按做法一修改；补规范 | 第 1 阶段的测试通过；`vue-tsc`、lint、相关测试通过 |
| 3 | 浏览器核对：阿拉伯语和暗色模式下，各截一张提示、确认框、通知；切换语言和主题后再截一次 | 第 2 节四条全部满足 |

## 6. 风险

- **按源码推断**：第 1 阶段可能复现不出来（比如样式另有全局覆盖），所以第 1 阶段是门槛。
- **暗色主题的断言**：happy-dom 不计算 antd 的 CSS-in-JS 样式，测试里只能断言主题对应的类名或 token，暗色效果以浏览器截图为准。
- **静态方法本身的局限**：做法一只让静态方法跟随全局的主题和方向。以后如果出现页面局部用另一套 `ConfigProvider`（比如某个区域单独用亮色），静态方法仍只认全局设置；目前项目没有这种用法。

## 待办

当前没有。
