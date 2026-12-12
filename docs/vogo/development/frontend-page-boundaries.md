# 后台页面职责拆分

## 会员列表

`src/views/member/list/index.vue` 负责筛选、分页、选中行、权限入口及列表刷新。独立交互位于同目录的 `components/`：

- `member-editor.vue`：新增/编辑资料、头像选择和裁剪、上传及对象 URL 释放。
- `points-dialog.vue`：积分表单、提交状态及现有请求幂等标识的持有与完成清理。
- `balance-dialog.vue`：余额调整表单与提交。
- `password-dialog.vue`：重置密码。
- `group-dialog.vue`：批量分组，成功后由页面清理选中行并刷新。

页面通过组件暴露的 `open` 传入当前记录；组件通过明确的属性和刷新回调协作，不共享整页的可写状态。字段权限仍由页面提供，各组件保留原有字段标记；API、共享类型、i18n 与后端业务契约不变。

## Agent 配置

`src/views/agent-manager/configuration/index.vue` 保留列表、权限、筛选和批量操作。`components/` 中的配置编辑器负责 CA 选择和证书有效期；CA 编辑器负责证书表单；网关证书面板负责状态读取、证书替换及关闭后私钥清理；安装包弹窗负责就绪检查、目标选择和下载回执。

网关面板只在平台管理员可访问的标签页内挂载，打开标签页时加载状态。各弹窗独立持有提交状态，不互相影响；API、共享类型、后端、SQL 和 i18n 未变更。既有结构契约检查同步覆盖新的组件文件。

## 配置中心

`src/views/config-center/config/index.vue` 保留列表、权限入口、批量选择和刷新协调；`use-config-workspace.ts` 只负责应用、环境、集群、命名空间的选中状态、路由与数据加载。原有两千余行页面拆为约七百四十行的协调页面，未将全部逻辑搬进单个 composable。

`components/` 的应用、环境、集群、命名空间和配置项编辑器，以及发布、同步、导入、共享命名空间和搜索弹窗，各自持有表单和提交状态。`use-config-save.ts` 复用保存与删除反馈；页面布局及两列表单样式保留 scoped 作用域。字段权限标记、配置密文保留、发布草稿版本与审批状态、同步只修改草稿的语义均保持不变；API、共享类型、后端、SQL 和 i18n 无需调整。

2026-09-27 拆分这三个页面时的验证过程见 [后台页面拆分验证记录](../history/2026-09-27-admin-page-split-validation.md)。
