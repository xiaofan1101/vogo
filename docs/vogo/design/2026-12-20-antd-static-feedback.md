# antd 提示和确认框跟随主题与文字方向

状态：未实施。2026-12-20 用户要求把这个问题写进方案，并定了 D1：统一设置全局配置（做法一）。其余分析、取舍和步骤是我（Claude）拟的，用户没有单独表态。问题按 ant-design-vue 4.2.6 源码推断，还没在浏览器里实测，第 1 阶段先复现。2026-12-20 codex 执行第 1 阶段前核对源码，指出 §1.2 两处不准（`message`、`notification` 的方向已自动同步；`ConfigProvider.config()` 不接受新版主题和方向），已据此更正 §1.2、§4、§5、§6。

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

- **`message`、`notification` 的方向没有问题**：页面上的 `ConfigProvider` 组件有一段 `watchEffect`，方向变化时自动调用 `message.config({ rtl })`、`notification.config({ rtl })`（`config-provider/index.js` 第 260 行起）。原稿漏看了这一段，已更正。
- **`Modal.confirm` 等静态方法的方向和主题**：它们用 `globalConfigForApi` 包一层 `ConfigProvider`（`modal/confirm.js`）。`globalConfigForApi` 的内容来自 `ConfigProvider.config()`。页面上的 `ConfigProvider` 组件只把语言同步过去（第 127 行），方向和主题不同步，项目也没有调用 `ConfigProvider.config()`。
- **`message`、`notification` 的主题**：两者的静态方法不经过 `ConfigProvider`，暗色模式下是否仍按默认亮色渲染，待实测。
- **`ConfigProvider.config()` 不接受新版主题和方向**：类型里的 `theme` 只有 6 个颜色字段（`config-provider/context.d.ts` 的 `Theme`，antd 3 的写法），传入后调用 `registerTheme` 生成旧式 CSS 变量；`app.vue` 用的 `algorithm`、`token` 和 `direction` 都不在类型里。运行时会把传入的对象原样展开给静态 `Modal` 外层的 `ConfigProvider`，能不能生效、会不会多生成旧式样式，要实测。

可能的表现：阿拉伯语下，确认框仍从左往右排；暗色模式下，确认框（可能还有提示、通知）仍是亮色。语言没有问题。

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

**更正后的前提**：做法一要靠 `ConfigProvider.config()` 把新版主题和方向传给静态方法，而它的类型不接受这两项（§1.2）。做法一能不能成立，由第 1 阶段实测决定；不成立就停下，请用户重新定 D1（备选做法二）。

## 4. 做法要点

以下以第 1 阶段实测做法一可行为前提：

- `message`、`notification` 的方向已由 `ConfigProvider` 自动同步，不用再调用它们的 `config()`。
- 在 `app.vue` 的 `tokenTheme`、`direction` 计算之后加一个 `watchEffect`，调用 `ConfigProvider.config()` 传入主题和方向；`bootstrap.ts` 在 `app.use(router)` 之前，按当前偏好先调用一次。
- `ConfigProvider.config()` 的类型没有 `direction`（已核实），新版主题也不在类型里。实测运行时生效时，在一处小函数里集中做类型转换并写明原因；如果会多生成旧式 CSS 变量，要一并处理。确认框的方向如果无法经全局配置传入，改由 `Modal.confirm` 的 `direction` 参数统一传入：项目已有确认框的封装就改封装，没有就加一个小工具函数，并用 lint 规则禁止直接调用 `Modal.confirm`。
- `message`、`notification` 在暗色模式下如果确实是亮色，而全局配置又管不到它们，停下请用户定。
- 在[前端开发规范](../development/frontend.md)第 11 节「报错与提示」写明：主题和方向由 `app.vue` 统一设置，页面直接用 `message`、`Modal.confirm`。

## 5. 执行顺序

每个阶段单独提交，完成后停下汇报，不推送。

| 阶段 | 内容 | 完成标准 |
| --- | --- | --- |
| 1 | 复现：挂载 `app.vue` 同样的 `ConfigProvider`（方向从右往左、暗色），调用 `message.success`、`Modal.confirm`、`notification.open`。断言 `Modal` 确认框带 `-rtl` 类名；`message`、`notification` 的方向顺带确认已正确；浏览器里切到阿拉伯语和暗色模式，三者各截图。另外实测：把当前的新版主题（含 `algorithm`、`token`）和 `direction` 传给 `ConfigProvider.config()` 后，静态 `Modal` 是否跟随主题和方向，`registerTheme` 是否生成多余的旧式 CSS 变量 | **结束后停下汇报**：哪些问题复现了、全局配置能不能生效。都复现不出来，本方案作废；全局配置不能生效，请用户重新定 D1 |
| 2 | 按做法一修改；补规范 | 第 1 阶段的测试通过；`vue-tsc`、lint、相关测试通过 |
| 3 | 浏览器核对：阿拉伯语和暗色模式下，各截一张提示、确认框、通知；切换语言和主题后再截一次 | 第 2 节四条全部满足 |

## 6. 风险

- **按源码推断**：原稿漏看了 `ConfigProvider` 自动同步方向的那段代码，已更正；剩下的推断仍可能不准（比如样式另有全局覆盖），所以第 1 阶段是门槛。
- **做法一可能做不成**：`ConfigProvider.config()` 的类型只接受旧版颜色主题，新版主题和方向能否经它传给静态方法，要实测；不成立时 D1 要重新定。
- **暗色主题的断言**：happy-dom 不计算 antd 的 CSS-in-JS 样式，测试里只能断言主题对应的类名或 token，暗色效果以浏览器截图为准。
- **静态方法本身的局限**：做法一只让静态方法跟随全局的主题和方向。以后如果出现页面局部用另一套 `ConfigProvider`（比如某个区域单独用亮色），静态方法仍只认全局设置；目前项目没有这种用法。

## 执行记录

### 第 1 阶段 · 2026-12-20

- 在 `10cb69087` 的主应用上运行 [静态提示测试](../../../apps/web-antd-vogo/src/__tests__/static-feedback.test.ts)。挂载 `app.vue`，用固定的浮层背景 token 代替 happy-dom 未加载的 CSS 变量。按 `message.success`、`Modal.confirm`、`notification.open` 的顺序调用，三个 RTL 类名断言均失败，三个主题类名断言均通过。保留失败断言供修复后复测。相关设计 token 测试、主应用类型检查和新增测试的 lint 均通过。
- Chrome 登录页切到阿拉伯语和暗色，调用页面所用的静态 API 分别截图。三者均缺少 antd 的 RTL 类，但从 `<html dir="rtl">` 继承了方向，文字和图标实际从右往左排。三者背景都是 `#242424`，与页面的 `colorBgElevated` 一致。未复现普通内容排反或暗色下白底。登录页的两个公共接口返回 502，使用未登录页面验证，未操作业务数据。
- 在浏览器里把页面的 `theme`（暗色算法和 15 个 token）与 `direction` 原样传给 `ConfigProvider.config()`。按上述顺序重建后，分别出现 `ant-message-rtl`、`ant-modal-wrap-rtl`、`ant-notification-rtl`。另在没有页面主题、文档方向为 LTR 的独立页面对照，静态确认框从白底 LTR 变为 `#242424` RTL，图标从左移到右侧。重复调用后仍只有一个动态样式节点，内容为 `:root {}`，没有旧式 CSS 变量。
- 通知受调用顺序影响。在独立页面只挂载 `ConfigProvider` 和 `App`，首个通知有 RTL 类，销毁重建后丢失。仅设置全局配置且未挂载时，首个通知缺 RTL 类，第二次才有。两处都设置后，两次均有 RTL 类。`notification/index.js` 第 112–115 行在创建静态实例之前就计算方向类名，验收时应单独检查首次调用。

### 第 2 阶段 · 2026-12-20

- 按 §3 第 1 步实现。[antd-config.ts](../../../apps/web-antd-vogo/src/adapter/antd-config.ts) 让启动入口与根组件共用方向、主题算法和 token，集中处理 antd 4.2.6 的类型差异。安装路由前调用一次，根组件挂载时开始跟随语言、深浅色和紧凑模式。保留 `message.config` 和 `notification.config`，使首个静态实例在读取 RTL 配置时就拿到正确方向。
- §6 关于局部配置的推断有出入。表单抽屉和只读字段各有一层 `ConfigProvider`，渲染后首个通知的 RTL 测试失败。两处显式传入页面方向后通过，原有控件尺寸和只读判断不变。[前端规范第 11 节](../development/frontend.md#11-报错与提示) 已补充用法。
- 仅设置全局配置后，新弹层能跟随切换，但从阿拉伯语切回英文时，已显示的通知容器会保留创建时的 RTL 类。独立试用 §3 第 2 步，`App.useApp().notification` 缺少 RTL 类，切换主题后存量通知还出现透明背景。最终保留第 1 步，在 [app.vue](../../../apps/web-antd-vogo/src/app.vue) 为该应用下的旧通知补充 LTR 样式。Chrome 复核时，未读通知保留，切换方向和主题均生效。没有替换静态调用或改动已显示的文案。
- 主应用类型检查、oxlint、ESLint、oxfmt 和 Stylelint 通过。主应用及设计 token 回归共 249 个文件、1,318 项。四个 worker 并行时，语言包结构检查与生成器第 2 组控件保存测试分别超过默认的 5 秒限制，其余 1,316 项通过。单 worker 原超时限制复跑这两个文件，73 项全部通过。没有调整测试超时或跳过用例。

### 第 3 阶段 · 2026-12-20

基于 `0d3816cea`，在 Chrome（1440 × 900）同一登录页调用应用实际加载的 `notification.open`、`message.success` 和 `Modal.confirm`。每组先触发通知，单独截图。用工具栏从阿拉伯语暗色切到英语浅色。登录页没有紧凑模式入口，使用应用的 `updatePreferences` 开启紧凑模式。未手动设置 antd 全局配置。

| 界面 | 方向与浮层背景 | 提示 | 确认框 | 通知 |
| --- | --- | --- | --- | --- |
| 阿拉伯语暗色 | RTL，`#242424` | [42 px](../history/screenshots/antd-static-feedback/ar-dark-message.jpg) | [138 px](../history/screenshots/antd-static-feedback/ar-dark-modal.jpg) | [96 px](../history/screenshots/antd-static-feedback/ar-dark-notification.jpg) |
| 英语浅色 | LTR，`#ffffff` | [40 px](../history/screenshots/antd-static-feedback/en-light-message.jpg) | [138 px](../history/screenshots/antd-static-feedback/en-light-modal.jpg) | [94 px](../history/screenshots/antd-static-feedback/en-light-notification.jpg) |
| 英语浅色紧凑 | LTR，`#ffffff` | [35 px](../history/screenshots/antd-static-feedback/en-compact-message.jpg) | [114 px](../history/screenshots/antd-static-feedback/en-compact-modal.jpg) | [78 px](../history/screenshots/antd-static-feedback/en-compact-notification.jpg) |

- 表内链接标注浮层实测高度。三者的主题类名与页面一致，背景与 `colorBgElevated` 一致，阿拉伯语下都有 RTL 类，英语下均无。英语文案不变时，紧凑模式让三者字号从 14 px 变成 12 px，高度均减小。动态样式只有空的 `:root` 规则，没有旧式变量。
- 保持三者打开，分别从英语、阿拉伯语出发往返切换，核对 6 组状态。原节点均保留，方向、背景和字号跟随页面。阿拉伯语时提示和确认框的图标在右、通知关闭按钮在左，英语时相反。验收已显示的通知时要看实际方向和按钮位置，容器可能保留初始方向类名。
- 另开页面延迟加载路由安装后的 Motion 插件，确认根应用尚未挂载。依次调用首条通知、`message.loading`、`message.error` 和确认框，均启用 RTL，浮层背景为 `#242424`，主题类名与随后挂载的页面一致。
- 本地后端 `127.0.0.1:8888` 拒绝连接，登录页两个公共请求返回 502。验证覆盖真实静态 API 和挂载时机，未验证登录后的完整业务流程。按前端改动范围运行第 2 阶段所列检查和浏览器核对，未运行完整 CI。三个阶段开发完成，待 Claude 验收。

## 待办

- 带操作按钮的通知即使有 `ant-notification-rtl`，按钮仍靠右。Chrome 中 `notification/style/index.js` 的两条同优先级规则都命中，后面的 `float: right` 覆盖了 `float: left`。当前业务通知未传 `btn`，留待单独核对。
- 登录页启动时 Vue 提示 `AFormItem` 和 `ATable` 重复注册。现有封装会替换 antd 同名组件，另行评估是否需要消除告警。
