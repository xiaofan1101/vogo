# antd 提示和确认框跟随主题与文字方向

状态：已实施（2026-12-20，提交 `62b3fc077`、`0d3816cea`、`a945cd318`），Claude 验收通过，结果见「验收（Claude）」末尾。2026-12-20 用户要求把这个问题写进方案，并定了 D1：统一设置全局配置（做法一）。其余分析、取舍和步骤是我（Claude）拟的，用户没有单独表态。问题按 ant-design-vue 4.2.6 源码推断，还没在浏览器里实测，第 1 阶段先复现。2026-12-20 codex 执行第 1 阶段前核对源码，指出 §1.2 两处不准（`message`、`notification` 的方向已自动同步；`ConfigProvider.config()` 不接受新版主题和方向），已据此更正 §1.2、§4、§5、§6。随后 codex 的复现测试表明，其中「`message`、`notification` 的方向已自动同步」这条更正不成立，§1.2 已再次按实测更正。2026-12-20 用户要求 codex 一次开发完、由 Claude 验收，方案里不再设中途审阅关口，做不成时的备选预先写在 §3、§4（见「执行约定」）。

## 执行约定

codex 按本方案**一次开发完全部阶段**，中途不停下等人审；全部完成后由 Claude 按第 2 节「完成标准」验收（见「验收」一节），有问题再返工。

- **遇到问题自己处理并记录，不停：** 方案的背景或源码分析和代码现状不符；复现、实测、对比的结果和预期不同；方案没写到的细节；某个做法照写行不通。处理原则：守住已定决策（D 项）和完成标准，选最接近的做法继续；方案写了备选的，按备选。
- **只有两种情况停下：** 继续下去会违反 [AGENTS.md](../../../AGENTS.md) 的硬性规则（例如要写开发库 `vogo`、改常驻开发服务、推送远程、新增数据库外键、手改 `dao/do/entity`）；或者缺少开发所需的环境，根本写不下去。测试环境缺失不算，照常开发，在执行记录里写明哪些没验证。
- **执行记录：** 在本文末尾「执行记录」一节逐条写：和方案不一致的地方（现象、证据、怎么处理的、理由）；自己做的选择；没跑或没通过的检查及原因；需要验收时特别注意的地方。
- **提交：** 每个阶段单独提交，阶段之间不停顿，不推送。
- **验收方式：** 验收由用户把结果转给 Claude 做，codex 不要自己调用 Claude Code 或其他工具来验收。

## 1. 背景

### 1.1 现状

下文路径相对 `web/apps/web-antd-vogo/src/`，数量不含测试：

| 调用 | 次数 | 文件数 |
| --- | --- | --- |
| `message.success/error/warning/info/loading…` | 335 | 141 |
| `Modal.confirm/info/success/error/warning…`（静态方法） | 88 | 60 |
| `notification.*` | 4 | 3 |

其中 9 个是组件以外的 `.ts` 文件，例如 [request.ts](../../../web/apps/web-antd-vogo/src/api/request.ts) 的统一报错、[access.ts](../../../web/apps/web-antd-vogo/src/router/access.ts) 生成路由时的加载提示。另有 40 个测试文件在模拟这些方法。

[app.vue](../../../web/apps/web-antd-vogo/src/app.vue) 用 `ConfigProvider` 设置了语言、文字方向（阿拉伯语从右往左）和主题（暗色、紧凑），外面包了 antd 的 `<App>`，但没有任何地方调用 `App.useApp()`。

### 1.2 为什么可能有问题（源码依据）

ant-design-vue 4.2.6：

- **三个静态方法都各自包一层 `ConfigProvider`**：`message`、`notification` 在 `vc-notification/Notification.js` 第 239 行，`Modal.confirm` 等在 `modal/confirm.js`。这一层的属性来自 `globalConfigForApi`，而 `globalConfigForApi` 只有 `ConfigProvider.config()` 设置过的内容和页面 `ConfigProvider` 同步过来的语言（`config-provider/index.js` 第 127 行），没有方向和主题。项目没有调用 `ConfigProvider.config()`。
- **页面 `ConfigProvider` 的 `watchEffect` 不够用**：它在方向变化时调用 `message.config({ rtl })`、`notification.config({ rtl })`（第 260 行起），但上面那层 `ConfigProvider` 的方向默认是从左往右。codex 2026-12-20 的复现测试：按 `app.vue` 同样的设置渲染后，`message`、`notification` 都没有 RTL 类名，问题成立；三者的暗色主题类名都和页面一致，暗色效果以浏览器截图为准。
- **`ConfigProvider.config()` 的类型只接受旧版主题**：类型里的 `theme` 只有 6 个颜色字段（`config-provider/context.d.ts` 的 `Theme`，antd 3 的写法），传入后调用 `registerTheme` 生成旧式 CSS 变量；`app.vue` 用的 `algorithm`、`token` 和 `direction` 都不在类型里。运行时会把传入的对象原样展开给上面那层 `ConfigProvider`，能不能生效、会不会多生成旧式样式，要实测。

已确认的表现：阿拉伯语下，`message`、`notification` 从左往右排（复现测试）。待确认：确认框的方向，三者在浏览器里的暗色效果。语言没有问题。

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
| 组件外、挂载前的调用 | 天然覆盖 | 应用挂载前 `App.useApp()` 还拿不到：路由在 `app.mount` 之前安装（[bootstrap.ts](../../../web/apps/web-antd-vogo/src/bootstrap.ts) 第 79 行和第 96 行），首次导航时 `access.ts` 的提示会落空，要另加挂载前的兜底 |
| 官方立场 | 官方为静态方法提供的全局配置接口 | 官方推荐的组件内用法 |

推荐做法一的理由：问题出在静态方法读不到主题和方向，官方为此提供了全局配置接口。做法一一次覆盖全部调用，包括组件外和挂载前的。做法二要改约 200 个文件，挂载前的调用仍要另外兜底，等于两套写法并存。

**更正后的前提和预定备选**：做法一要靠 `ConfigProvider.config()` 把新版主题和方向传给静态方法，而它的类型不接受这两项（§1.2）。为了不在中途停下，按下面的顺序处理（备选是我拟的，用户没有单独表态）：

1. 运行时把新版主题和 `direction` 传给 `ConfigProvider.config()`，类型转换集中在一处小函数并注明原因；如果因此多生成旧式 CSS 变量，一并消除。三者的方向和主题都生效，就用这个做法。
2. 某一项经全局配置仍不生效时，只对这一项改用 antd 官方的 `App.useApp()`（即做法二），范围限于受影响的那类调用，挂载前的调用仍走第 1 步的全局配置。

## 4. 做法要点

以下按 §3「预定备选」的第 1 步写；第 1 步对某一项不生效时，那一项按第 2 步处理。

- 在 `app.vue` 的 `tokenTheme`、`direction` 计算之后加一个 `watchEffect`，调用 `ConfigProvider.config()` 传入主题和方向；`bootstrap.ts` 在 `app.use(router)` 之前，按当前偏好先调用一次。
- `ConfigProvider.config()` 的类型没有 `direction`（已核实），新版主题也不在类型里。实测运行时生效时，在一处小函数里集中做类型转换并写明原因；如果会多生成旧式 CSS 变量，要一并处理。确认框的方向如果无法经全局配置传入，改由 `Modal.confirm` 的 `direction` 参数统一传入：项目已有确认框的封装就改封装，没有就加一个小工具函数，并用 lint 规则禁止直接调用 `Modal.confirm`。
- `message`、`notification` 在暗色模式下如果确实是亮色，而全局配置又管不到它们，按 §3「预定备选」第 2 步处理。
- 在[前端开发规范](../development/frontend.md)第 11 节「报错与提示」写明：主题和方向由 `app.vue` 统一设置，页面直接用 `message`、`Modal.confirm`。

## 5. 执行顺序

每个阶段单独提交，阶段之间不停顿，不推送。完成标准写的是这一阶段做完时代码应有的状态。

| 阶段 | 内容 | 完成标准 |
| --- | --- | --- |
| 1 | 复现：挂载 `app.vue` 同样的 `ConfigProvider`（方向从右往左、暗色），调用 `message.success`、`Modal.confirm`、`notification.open`。断言三者都带 `-rtl` 类名、主题和页面一致；浏览器里切到阿拉伯语和暗色模式，三者各截图。另外实测：把当前的新版主题（含 `algorithm`、`token`）和 `direction` 传给 `ConfigProvider.config()` 后，静态 `Modal` 是否跟随主题和方向，`registerTheme` 是否生成多余的旧式 CSS 变量 | 复现测试写好并提交；实测结论（哪些问题复现了、全局配置对哪几项生效）写进执行记录。复现不出来的问题不修，在执行记录里写明 |
| 2 | 按 §3「预定备选」修改；补规范 | 第 1 阶段复现出的问题，对应测试全部通过；`vue-tsc`、lint、相关测试通过 |
| 3 | 浏览器核对：阿拉伯语和暗色模式下，各截一张提示、确认框、通知；切换语言和主题后再截一次 | 第 2 节四条全部满足 |

## 6. 风险

- **按源码推断**：这份方案两次按源码推断出错（先漏看自动同步方向的代码，再误以为它已生效），都由复现测试纠正。所以以第 1 阶段的实测为准。
- **做法一可能做不成**：`ConfigProvider.config()` 的类型只接受旧版颜色主题，新版主题和方向能否经它传给静态方法要实测；不成立的那一项按 §3 预定备选改用 `App.useApp()`，改动面会变大。
- **暗色主题的断言**：happy-dom 不计算 antd 的 CSS-in-JS 样式，测试里只能断言主题对应的类名或 token，暗色效果以浏览器截图为准。
- **静态方法本身的局限**：做法一只让静态方法跟随全局的主题和方向。以后如果出现页面局部用另一套 `ConfigProvider`（比如某个区域单独用亮色），静态方法仍只认全局设置；目前项目没有这种用法。

## 验收（Claude）

codex 全部阶段完成后，由 Claude 验收：

1. 逐条核对第 2 节完成标准。
2. 重新运行复现测试、`vue-tsc`、lint 和相关测试。
3. 浏览器里切到阿拉伯语和暗色模式，三种提示各截图；切换语言、主题后再截一次。
4. 读执行记录，逐条判断处理是否合理，特别是 §3 预定备选用到了哪一步。

不合格的列成返工清单交给 codex，修完再验。

**2026-12-20 验收结果：通过，无返工。**

- 第 2 节四条逐条核对：阿拉伯语下三者都有从右往左的类名（`message` 的 `ant-message-rtl` 按 antd 设计在内层 `ant-message-custom-content` 上），不刷新页面切回英语后新弹出的三者都从左往右；暗色下三者背景都是 `#242424`，浅色下都是白底；挂载前调用由复现测试和 codex 的浏览器记录覆盖。
- 重跑：主应用 `__tests__`、`components`、`views/dev/gen` 共 26 个测试文件 280 个用例通过（含 [静态提示测试](../../../web/apps/web-antd-vogo/src/__tests__/static-feedback.test.ts) 的 10 个用例）；主应用类型检查、oxlint、ESLint、oxfmt、Stylelint 通过。
- 代码：按 §3 预定备选第 1 步实现，没有用到第 2 步。类型转换集中在 [antd-config.ts](../../../web/apps/web-antd-vogo/src/adapter/antd-config.ts) 一处；应用里只有表单抽屉和只读字段两处局部 `ConfigProvider`，都已传入方向；`app.vue` 里为「从阿拉伯语切回时已打开的通知」补的一条样式有注释说明。
- 浏览器：Claude 在本机开发服务器的登录页，切到阿拉伯语暗色和英语浅色各核对一次，结论与执行记录第 3 阶段一致。
- 「待办」里两条（带按钮的通知在从右往左时按钮仍靠右、两个组件重复注册的告警）是范围外的已有问题，保留待办。

**2026-12-20 两条待办的复核：通过，无返工**（提交 `ac584ee67`、`3176b405d`）。

- 通知按钮：本机开发服务器登录页，用页面加载的 `notification.open` 传入按钮实测四种情况。阿拉伯语新建、英语切到阿拉伯语时，按钮距通知左边缘 24 px；英语新建、阿拉伯语切到英语时，距右边缘 24 px。
- 重复注册：重新加载登录页，控制台没有 `AFormItem`、`ATable` 的重复注册告警。注册测试用原生 antd 的安装结果对照，只有这两个组件换成项目封装，其余组件名、全局方法和原生表格指令都在。字段权限测试被合并的那个用例并入表格用例，断言从 19 处增至 23 处，没有削弱。
- 重跑：`adapter`、`composables`、`components`、`__tests__`、生成器页面、会员、用户、套餐页面共 57 个测试文件 404 个用例通过；主应用类型检查和改动文件的 oxlint、ESLint、oxfmt、Stylelint 通过。
- 注意：`antd-components.ts` 依赖 antd 4.2.6 安装时逐个调用 `use` 的写法，升级 antd 后由注册测试把关。

## 执行记录

codex 开发时填写，格式见「执行约定」。

### 第 1 阶段 · 2026-12-20

- 在 `10cb69087` 的主应用上运行 [静态提示测试](../../../web/apps/web-antd-vogo/src/__tests__/static-feedback.test.ts)。挂载 `app.vue`，用固定的浮层背景 token 代替 happy-dom 未加载的 CSS 变量。按 `message.success`、`Modal.confirm`、`notification.open` 的顺序调用，三个 RTL 类名断言均失败，三个主题类名断言均通过。保留失败断言供修复后复测。相关设计 token 测试、主应用类型检查和新增测试的 lint 均通过。
- Chrome 登录页切到阿拉伯语和暗色，调用页面所用的静态 API 分别截图。三者均缺少 antd 的 RTL 类，但从 `<html dir="rtl">` 继承了方向，文字和图标实际从右往左排。三者背景都是 `#242424`，与页面的 `colorBgElevated` 一致。未复现普通内容排反或暗色下白底。登录页的两个公共接口返回 502，使用未登录页面验证，未操作业务数据。
- 在浏览器里把页面的 `theme`（暗色算法和 15 个 token）与 `direction` 原样传给 `ConfigProvider.config()`。按上述顺序重建后，分别出现 `ant-message-rtl`、`ant-modal-wrap-rtl`、`ant-notification-rtl`。另在没有页面主题、文档方向为 LTR 的独立页面对照，静态确认框从白底 LTR 变为 `#242424` RTL，图标从左移到右侧。重复调用后仍只有一个动态样式节点，内容为 `:root {}`，没有旧式 CSS 变量。
- 通知受调用顺序影响。在独立页面只挂载 `ConfigProvider` 和 `App`，首个通知有 RTL 类，销毁重建后丢失。仅设置全局配置且未挂载时，首个通知缺 RTL 类，第二次才有。两处都设置后，两次均有 RTL 类。`notification/index.js` 第 112–115 行在创建静态实例之前就计算方向类名，验收时应单独检查首次调用。

### 第 2 阶段 · 2026-12-20

- 按 §3 第 1 步实现。[antd-config.ts](../../../web/apps/web-antd-vogo/src/adapter/antd-config.ts) 让启动入口与根组件共用方向、主题算法和 token，集中处理 antd 4.2.6 的类型差异。安装路由前调用一次，根组件挂载时开始跟随语言、深浅色和紧凑模式。保留 `message.config` 和 `notification.config`，使首个静态实例在读取 RTL 配置时就拿到正确方向。
- §6 关于局部配置的推断有出入。表单抽屉和只读字段各有一层 `ConfigProvider`，渲染后首个通知的 RTL 测试失败。两处显式传入页面方向后通过，原有控件尺寸和只读判断不变。[前端规范第 11 节](../development/frontend.md#11-报错与提示) 已补充用法。
- 仅设置全局配置后，新弹层能跟随切换，但从阿拉伯语切回英文时，已显示的通知容器会保留创建时的 RTL 类。独立试用 §3 第 2 步，`App.useApp().notification` 缺少 RTL 类，切换主题后存量通知还出现透明背景。最终保留第 1 步，在 [app.vue](../../../web/apps/web-antd-vogo/src/app.vue) 为该应用下的旧通知补充 LTR 样式。Chrome 复核时，未读通知保留，切换方向和主题均生效。没有替换静态调用或改动已显示的文案。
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

### 待办 1 · 通知操作按钮 · 2026-12-20

- 在 Chrome 登录页用页面加载的 `notification.open` 传入 `btn` 和 `duration: 0`。新建阿拉伯语通知和从英语切换到阿拉伯语时，按钮都距右侧约 25 px。antd 4.2.6 的默认右浮动覆盖了同优先级的 RTL 规则。
- [app.vue](../../../web/apps/web-antd-vogo/src/app.vue) 将按钮设为 `float: inline-end`，跟随通知的实际方向。首次验证时发现根组件挂载前样式还未命中，将限定范围的 `.vogo-app` 移至 [入口 HTML](../../../web/apps/web-antd-vogo/index.html) 的挂载容器。没有给业务通知增加按钮。
- Playwright 按按钮和通知的实际边界核对。[阿拉伯语修复前](../history/screenshots/antd-static-feedback/notification-action-before-rtl.jpg)靠右，[修复后](../history/screenshots/antd-static-feedback/notification-action-after-rtl.jpg)距左侧 25 px，[英语](../history/screenshots/antd-static-feedback/notification-action-after-ltr.jpg)距右侧 24 px。双向切换时保留同一按钮，位置正确。延迟加载 Motion 后，根组件挂载前的首条阿拉伯语通知也靠左。静态提示 10 项测试、Stylelint 和格式检查通过。

### 待办 2 · 表单项和表格注册 · 2026-12-20

- Chrome 登录页和 Vitest 都重现了两条 Vue 告警。原入口先安装全量 antd，再以相同名称注册项目封装。[新注册入口](../../../web/apps/web-antd-vogo/src/adapter/antd-components.ts) 只在调用 `Antd.install` 时跳过 `Form` 和 `Table` 两个插件，单独注册它们附带的 7 个组件。`AFormItem` 和 `ATable` 各注册一次，使用原有封装。没有屏蔽告警、修改 Vue 注册方法或改动权限判断。
- [注册测试](../../../web/apps/web-antd-vogo/src/adapter/__tests__/antd-components.test.ts) 用原生 antd 安装结果对照，检查无告警、所有名称均可用、只有这两个组件使用项目封装，核对全局方法和原生表格指令。升级 antd 时特别留意这两个插件是否增加了子组件。
- [字段权限测试](../../../web/apps/web-antd-vogo/src/composables/__tests__/field-access.test.ts) 覆盖两种标签写法、隐藏、只读、可编辑、查询项和隐藏列内容。[表格测试](../../../web/apps/web-antd-vogo/src/components/__tests__/resizable-table.test.ts) 增加鼠标拖动、滚动宽度及回调断言。原先重复安装的 8 个测试文件共用应用注册入口，回归包括排序、分页、插槽、勾选、导出、会员页及生成页面。
- Chrome 重新加载登录页后，Vue 告警从 2 条降至 0 条。在隔离页沿用真实应用上下文挂载样例，普通输入框可见，权限未加载时受限输入框和数据未显示。拖动列宽从 200 px 到 254 px，回调给出同一宽度和正确的列，操作列按钮可点击。再次核对待办 1 的 5 种场景，全部通过。
- 重点回归 15 个文件、103 项通过。在 `web/` 运行 `pnpm exec vitest run --dom --maxWorkers=2 apps/web-antd-vogo/src packages/effects/hooks/src/__tests__/use-design-tokens.test.ts`，250 个文件、1,321 项全部通过。主应用类型检查和改动文件的 oxlint、ESLint、oxfmt、Stylelint 通过。登录页两个公共接口仍返回 502，未验证登录后的真实业务流程，未运行完整 CI。

### 两条待办的验收交接（Claude）

原三个阶段的验收结论保持不变。待办 1 的提交是 `ac584ee67`，待办 2 的提交包含本段记录。Claude Code 只读验收请求因 OAuth 认证失败（HTTP 401）未完成，两条待办均待复核。

请从 `a3c18a34c` 开始核对这两次提交，按以上记录复测阿拉伯语和英语的通知按钮、切换时已打开的通知、启动告警，以及字段隐藏、只读、查询、拖动列宽、排序与导出。以下命令在仓库根目录执行。

```sh
pnpm exec vitest run --dom --maxWorkers=2 apps/web-antd-vogo/src/adapter/__tests__/antd-components.test.ts apps/web-antd-vogo/src/composables/__tests__/field-access.test.ts apps/web-antd-vogo/src/components/__tests__ apps/web-antd-vogo/src/__tests__/static-feedback.test.ts
pnpm -F @vben/web-antd-vogo run typecheck
```

## 待办

- [x] 带操作按钮的通知跟随文字方向对齐。见执行记录「待办 1」，2026-12-20 Claude 复核通过。
- [x] 消除 `AFormItem` 和 `ATable` 重复注册告警，保留字段权限和表格行为。见执行记录「待办 2」，2026-12-20 Claude 复核通过。
