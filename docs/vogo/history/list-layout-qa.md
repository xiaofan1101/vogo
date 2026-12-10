# 通知与流程列表布局验收

日期：2026-09-08。本轮以系统管理的角色列表为布局基准，调整通知中心与流程中心的列表搜索区域。

## 修改范围

- 我的通知、通知投递、通用模板、短信明细：标题、搜索表单、操作栏及表格密度与系统管理一致。搜索栏上下各保留 16px，左右对齐表格；消息模板和短信明细改用相同的行内表单与公共工具栏。
- 我的待办、流程实例、流程定义，以及同类列表“发起流程”“流程体检”：复用相同间距，搜索在左、操作在右，空间不足时自然换行；委托设置移入右侧操作栏。
- 公共工具栏限制筛选项与时间选择器的最大宽度，防止窄屏溢出；流程更多筛选弹层按视口约束宽度。原有搜索字段、时间精度、分页、批量操作、权限条件和请求参数保持不变。
- 通知公告、短信模板和短信变量原本已使用系统管理的 `BusinessDataView` 布局，继续复用现有实现。渠道配置为独立卡片列表，本轮不调整其结构。

## 验证结果

浏览器加载主应用实际组件，业务 API 使用隔离响应；没有登录真实账号、发送通知或写入业务数据。本轮截图不作为通知投递、流程审批等业务联调结果。

- 修改前实测：系统角色列表搜索控件到表格间距为 16px，我的通知、通用模板及流程实例均为 0px。
- 修改后：9 个通知/流程列表视图和系统角色基准页，在 1600、1024、390px 三种宽度下共 30 个场景通过；控件不重叠，文档不横向溢出。表格与搜索区保留 16px；有说明提示条的页面另保留提示条自身高度和间距。
- 9 个目标视图的回车搜索和重置均捕获到正确的查询参数；手机流程更多筛选弹层及时间控件均位于视口内。所有浏览器场景的脚本错误和业务写入均为 0。
- `pnpm exec vitest run --dom` 指定 `notification-center.test.ts`、`flow-center.test.ts`、`flow-api-contract.test.ts`、`business-data-view.test.ts`、`list-more-filters.test.ts`、`locale-completeness.test.ts`：6 个文件、29 项通过，包含站内通知详情/批量操作与流程权限行为。
- `pnpm -F @vben/web-antd-vogo run typecheck`、受影响 Vue 文件的 ESLint、公共工具栏的 Stylelint，以及 `git diff --check` 通过。

本轮仅修改前端布局并补齐中英文筛选标签，无后端、共享 API 类型或 SQL 变更。未执行后端/数据库回归，未重新打包或重启 8888 的 Go 服务；开发版通过热更新验收。没有额外主动逻辑。

## 页面证据

- 我的通知：[修改前](screenshots/list-layout/list-layout-before-inbox-1600.png)、[桌面修改后](screenshots/list-layout/list-layout-after-inbox-1600.png)、[手机深色](screenshots/list-layout/list-layout-after-inbox-390.png)。
- 通用模板：[桌面](screenshots/list-layout/list-layout-after-templates-1600.png)。短信明细：[桌面](screenshots/list-layout/list-layout-after-smslog-1600.png)。
- 流程实例：[桌面](screenshots/list-layout/list-layout-after-instances-1600.png)、[手机](screenshots/list-layout/list-layout-after-instances-390.png)。
- 布局测量：[修改前](screenshots/list-layout/list-layout-before-metrics.json)、[30 个场景](screenshots/list-layout/list-layout-after-metrics.json)。
