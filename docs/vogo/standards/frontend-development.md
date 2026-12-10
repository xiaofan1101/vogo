# 前端开发规范

适用于主应用 `apps/web-antd-vogo/` 及其使用的前端共享包。下文 `src/` 指主应用的 `apps/web-antd-vogo/src/`；共享包沿用自身目录结构。修改前端代码前，读本页与任务相关的章节。

新页面照第 4、5 节的参考实现写，不自创新的写法。现有页面里与本页不一致的写法不作为新代码的依据；代码生成器的前端模板（`apps/server/internal/service/devtool/tpl/frontend`）也按本页，生成结果与本页不一致时改模板。

相关规范：后端接口与权限见[后端开发规范](backend-development.md)；列表筛选见[业务列表筛选](list-page-search.md)；页面拆分见[后台页面职责拆分](frontend-page-boundaries.md)；字典见[字典约定](dictionaries.md)；格式化、lint、提交检查见[规范](../../src/guide/project/standard.md)。

## 1. 技术栈与目录

Vue 3 + TypeScript + Vben Admin + Ant Design Vue。业务页面直接用全局注册的 `<a-*>` 组件加项目自己的封装组件（第 15 节），不用 Vben 的 `useVbenVxeGrid`、`useVbenForm`、`useVbenModal`、`useVbenDrawer`，也不引入其他 UI 库。

```text
src/
├── api/<领域>/<资源>.ts     接口函数和类型；request.ts 是请求客户端；core/ 放登录、菜单、审计、字段权限等通用接口
├── views/<领域>/<页面>/     index.vue 列表页，edit.vue 等弹窗；页面大时拆 components/、use-xxx.ts
├── views/_core/            登录、个人中心、收件箱、403
├── router/                 routes/modules/<领域>.ts 前端路由；access.ts 按后端菜单生成路由；guard.ts 守卫
├── store/                  只放全局状态（auth.ts）；其余用 @vben/stores
├── composables/            跨页面的组合函数（字典、字段权限、批量勾选等）
├── components/             项目通用组件
├── utils/                  无状态工具（时间、列表筛选、文案拼接、审计列、CSV、下载）
├── adapter/                Vben 组件适配和日期选择器时区；业务页不直接用
├── layouts/                布局、锁屏
└── locales/langs/{zh-CN,en-US}/<模块>.json   语言包，两种语言结构一致
```

## 2. 页面与路由

- 路由由后端菜单驱动（`accessMode: 'backend'`）：菜单的 name、path、component 都来自 `apps/server/manifest/sql/shared.sql` 的 `admin_menu` 种子，`router/access.ts` 用 `import.meta.glob('../views/**/*.vue')` 找组件。新增页面要在后端加菜单行（`component` 写 `#/views/<领域>/<页面>/index.vue`）。
- `src/router/routes/modules/<领域>.ts` 同步写一份路由镜像：`name` 等于后端菜单 name，也等于页面 `defineOptions({ name })`（keep-alive 依赖这一点）；`path` 等于后端菜单 path；`meta.title` 写 `navigation.<Name>`，中英文都登记（`router/__tests__/navigation-locale.test.ts` 检查）。name、path 与后端菜单一致，只挂在一个路由上的页面 `defineOptions` 名字等于路由名，由 `router/__tests__/route-mirror.test.ts` 检查。`navigation.json` 只放前端自己声明的路由和页面标题。
- Vue 文件用 `<script setup>` + TypeScript，组件声明 `defineOptions({ name: 'Xxx' })`；块顺序 script、template、style（eslint 检查）。
- `index.vue` 只负责筛选、分页、选中行、权限入口和刷新；独立的编辑器、弹窗拆成同目录文件或 `components/`，各自持有表单和提交状态，通过 `v-model:open` 和刷新回调协作。细则见[后台页面职责拆分](frontend-page-boundaries.md)。

## 3. API 文件

- 一律用 `#/api/request` 的 `requestClient`。它已解开响应的 `code/data`，接口失败时统一弹出后端返回的 `message`，页面不用再 catch 后提示。
- 函数写成 `export async function xxxApi(...)`，类型放同文件的 `export namespace XxxApi { Item; ListParams; EditParams }`，列表返回类型写 `{ items: XxxApi.Item[]; total: number }`。
- 分页参数 `page`、`pageSize`；ID 一律是 `string`（`api/__tests__/api-id-precision.test.ts` 禁止 `id: number`）；删除和改状态按 `ids: string[]` 批量传，改状态调专门的 `/status` 接口（`status-apis.test.ts`）。
- 接口变化同步 API、类型和页面调用，不做后端未实现的假功能。

参考 `src/api/system/post.ts`：

```ts
export namespace PostApi {
  export interface Item extends AuditInfo {
    id: string;
    name: string;
    code: string;
    status: number;
    sort: number;
    remark: string;
  }
  export interface ListParams {
    code?: string;
    createdFrom?: string;
    createdTo?: string;
    page?: number;
    pageSize?: number;
    name?: string;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    name: string;
    code: string;
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取岗位列表 */
export async function getPostListApi(params: PostApi.ListParams) {
  return requestClient.get<{ items: PostApi.Item[]; total: number }>('/admin/post/list', {
    params,
  });
}

/** 设置岗位状态 */
export async function setPostStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/post/status', { ids, status });
}
```

## 4. 列表页：参考实现

新的管理列表照岗位管理 `src/views/system/post/index.vue` 写：

- 外框用 `BusinessDataView`（标题、`#search`、`#actions` 插槽，自动提供「导出」按钮；传 `resource` 后出现回收站入口）。
- 搜索栏写在 `#search` 插槽的 `<a-form layout="inline">` 里，查询项带 `data-field="<字段>" data-field-query`（字段权限按它隐藏）；其余条件放进 `ListMoreFilters`（`completeListFilterFields('<资源>', ...)` + `buildListFilterParams`）。
- 列定义写在 `index.vue` 的 `const columns = computed(() => [...])`，切换语言时标题会更新；每列写像素 `width`，末尾接 `...createAuditColumns()` 和操作列。
- 表格是 `<a-table :scroll="{ x: 'max-content' }" :row-selection row-key="id">`，分页用 `reactive({ current, pageSize, total })`。
- 批量操作用 `useTableBatchSelection` + `<TableBatchActions>`；状态列用 `<TableStatusSwitch>`。
- 单条删除用 `Modal.confirm`，`onOk` 里依次调接口、`clearBatchSelection()`、`message.success`、重新加载。
- 查询和重置回到第 1 页并清空勾选；页面末尾调用 `useFieldAccess('<资源码>')`。

代码生成器生成的列表页（`tpl/frontend/index.vue.tpl`）同样按本节写：`BusinessDataView` 传 `resource="<资源码>"` 和回收站列表显示的列 `:fields`（与后端回收站资源的列一致），查询项带 `data-field`，「更多筛选」是 `completeListFilterFields('<资源码>', [创建时间区间])`，末尾调用 `useFieldAccess('<资源码>')`。搜索栏按查询方式生成控件：区间是 `HistoryRangePicker`（时间用 `setFilterDateRange`、日期用 `setFilterCalendarRange` 换算成起止参数）或最小值、最大值两个数字输入框，`IN`、`NOT IN` 是多选（绑定字典时是字典多选，否则可输入多个值），布尔是是、否下拉，绑定字典的单值是 `DictSelect`（各类型支持的查询方式见后端规范第 4 节）。资源码是 `<模块>:<表名>`，表名里的下划线换成连字符，后端的权限码、回收站资源、「更多筛选」目录和字段权限目录都用它（见[后端开发规范](backend-development.md)第 4 节「代码生成的模块」）。生成的列表页的行为测试是 `views/dev/gen/__tests__/generated-list-page.test.ts`，挂载由后端测试保持最新的 golden 页面（同目录的 `generated-list/`）。

```ts
const columns = computed(() => [
  { dataIndex: 'name', title: $t('system.texts.postName'), width: 220 },
  { dataIndex: 'code', title: $t('system.texts.postCode'), width: 180 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 100 },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 200 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<PostApi.Item>({
  deleteRequest: deletePostApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setPostStatusApi(ids, enabled ? 1 : 2),
});
```

```vue
<template v-if="column.dataIndex === 'status'">
  <TableStatusSwitch
    v-access:code="'system:post:edit'"
    :checked="record.status === 1"
    :request="(checked: boolean) => handleStatusChange(record, checked)"
  />
</template>
```

## 5. 编辑弹窗：参考实现

照 `src/views/system/post/edit.vue` 写：

- 打开状态用 `const open = defineModel<boolean>('open', { default: false })`，父页面写 `<PostEdit v-model:open="editOpen" :record="editRecord" @success="loadData" />`；不用 `defineExpose({ open })` 再由父页面调方法。
- 初值：列表项包含全部可编辑字段时直接用列表行；不包含时按 id 调后端的 `detail` 接口，并丢弃弹窗已换成别的记录后才回来的结果（见代码生成器模板 `edit.vue.tpl` 的 `openCount`）。取不到数据就关闭弹窗，不能拿空表单提交。
- 校验规则写成 `computed`，提示文字来自本模块语言包。
- 提交时 `validateFields()` 放进带 `catch` 的 `try`，校验失败直接返回（`views/__tests__/form-validation-failure.test.ts` 检查）。

```ts
const rules = computed(() => ({
  code: [{ message: $t('system.texts.enterAPostCode'), required: true, trigger: 'blur' }],
  name: [{ message: $t('system.texts.enterAPostName'), required: true, trigger: 'blur' }],
}));

async function handleOk() {
  try {
    await formRef.value?.validateFields();
  } catch {
    // 校验失败时表单已在字段下方提示，不再继续保存。
    return;
  }
  try {
    confirmLoading.value = true;
    await editPostApi(formState.value);
    message.success($t('system.texts.operationSuccessful'));
    open.value = false;
    emit('success');
  } finally {
    confirmLoading.value = false;
  }
}
```

## 6. 列表约定（测试检查）

`src/views/__tests__` 的测试扫描所有页面：

| 约定                                                                                                                                                                                                                                              | 测试                                                                    |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| 每个列定义写像素 `width`（50～360）；每个 `<a-table>` 有 `:scroll=` 或 `table-layout="fixed"`                                                                                                                                                     | `table-column-widths.test.ts`                                           |
| 可修改的管理列表有审计四列（`...createAuditColumns()`）；末尾列顺序固定为 `status, sort, createdByName, createdAt, updatedByName, updatedAt`（操作列除外）；不显示 `createdBy`、`updatedBy`、`deletedAt`、`deletedBy`；有排序字段的表显示 sort 列 | `list-display-consistency.test.ts`                                      |
| 可编辑的二值状态列用 `<TableStatusSwitch>`；日志、只读、多状态列表不用                                                                                                                                                                            | `status-column-consistency.test.ts`                                     |
| 普通管理表同时有 `<TableBatchActions>` 和 `:row-selection`；树表、只读表、状态机表没有批量操作；单条删除后清空勾选                                                                                                                                | `batch-operation-consistency.test.ts`                                   |
| `validate()`、`validateFields()` 放在带 `catch` 的 `try` 里，或链式接 `.catch`                                                                                                                                                                    | `form-validation-failure.test.ts`                                       |
| 模板里的时间格式化后显示，不用 `toLocaleString`；流水、日志类列表的时间列标题按具体业务事件命名                                                                                                                                                   | `template-time-display.test.ts`、`operational-timestamp-labels.test.ts` |

查询用的时间范围选择器用 `HistoryRangePicker`，或绑定 `utils/date-picker-presets.ts` 里与类型匹配的快捷项（`utils/__tests__/date-picker-presets.test.ts`）。

## 7. 权限

- 模板里用 `v-access:code="'<领域>:<资源>:<动作>'"`，脚本里用 `useAccess().hasAccessByCodes([...])`；不用 `AccessControl` 组件和 `v-access:role`。
- 权限码与后端 `permission.go`、菜单按钮行一致：列表 `:list`、新增 `:add`、编辑和改状态 `:edit`、删除 `:delete`。按钮所用的权限码有测试逐个核对（如 `views/system/__tests__/system-button-access.test.ts`）。
- 前端隐藏只是体验，后端必须有权限校验。
- 需要字段权限的页面调用 `useFieldAccess('<资源码>')`；表单项写 `data-field`（或 `name`），全局替换的 `AFormItem` 会按字段权限隐藏或置为只读。

## 8. 字典

- 状态、性别等固定值的标签和下拉用 `DictTag`、`DictSelect`（`src/components/dict-tag.vue`、`dict-select.vue`，需要显式 import），绑定 `sys_` 开头的平台内置字典：

  ```vue
  <DictTag type="sys_common_status" :value="record.status" />
  <DictSelect v-model:value="formState.gender" type="sys_user_gender" value-type="number" />
  ```

- 脚本里取选项用 `useDictOptions`；字典修改后调用 `invalidateDictOptions()`。缓存按语言分开。
- 引用的字典编码必须是存在的平台内置字典，细则见[字典约定](dictionaries.md)。

## 9. 文字与语言

- 界面文字用 `$t`，中英文语言文件都要写，结构一致；不在模板和脚本里写死中文或中文标点（`locales/__tests__/locale-completeness.test.ts` 检查，注释和样式除外）。
- 列表连接用 `joinList`；「标签：」「标签：值」「文字（说明）」分别用 `utils/list-text.ts` 的 `labelText`、`labelValue`、`withNote`。
- 新模块的键按层级命名：`<模块>.<页面>.<键>`（如 `operations.logForward.title`），不再往 `system.texts.*` 这种平铺的键里加。通用按钮和提示复用已有的 `common.*`、`ui.*`。
- 后端返回的报错和后端定义的名称、说明已按界面语言翻译，直接显示 `message` 等字段；需要按错误分支处理时判断 `reason`，不按提示文字判断，也不在前端再翻译后端的文字或编码（内置菜单标题、内置字典标签也由后端按界面语言返回）。
- 缓存后端返回的文字要按语言分开；切换语言时内置菜单标题按新语言重新取（`router/menu-titles.ts`），当前页面会重新加载。
- 文案里的 vue-i18n 特殊字符（`@`、`|` 等）写成字面插值 `{'@'}`。

## 10. 时间

- 显示用 `@vben/utils` 的 `formatDateTime`，表格列用 `utils/date-time-cell.ts` 的 `renderDateTimeCell`；不用 `toLocaleString`。
- 日期时间选择器按带时区偏移的 RFC 3339（`YYYY-MM-DDTHH:mm:ssZ`）收发，区间筛选用 `utils/list-filters.ts` 换算。
- 「今天」「现在」按界面时区取：用 `utils/interface-time.ts` 的 `interfaceNow`、`parseInterfaceTime`，不用 `dayjs()`（`views/__tests__/template-time-display.test.ts` 检查）。
- 选择器的界面时区换算由 `adapter/date-picker-timezone.ts` 统一处理（bootstrap 安装）；页面测试挂真实选择器时要调用 `setupDatePickerTimezone()`。

## 11. 报错与提示

- 接口失败由请求层统一提示，页面不 catch 后重复提示；需要失败后恢复界面状态时 catch 并留空注释说明。
- 成功提示用 `message.success`，文案来自语言包。
- 删除、清除等不可恢复的操作用 `Modal.confirm` 二次确认。

## 12. 导入、导出、上传与新窗口

- 导出当前页或勾选行：`BusinessDataView` 自带，页面不用写。
- 导出全部：`createExportTaskApi('<类型>', { ...buildListFilterParams(extraFilters), ... })` 建异步任务后跳到 `/system/export-task`（见 `views/system/user/index.vue`）。
- 下载：`requestClient.download<Blob>`，再用 `@vben/utils` 的 `downloadFileFromBlob` 保存；对象存储返回签名地址时用 `utils/stored-file-download.ts`。
- 导入：`<a-upload :before-upload="handleImport" :show-upload-list="false" accept=".csv,text/csv">`，`handleImport` 返回 `false` 并自己调 FormData 接口；失败明细可用 `downloadCsv` 下载报告。
- 上传：表单内单文件 `<a-upload :file-list :max-count="1">`；头像用 `components/avatar-upload.vue`；大文件分片上传见 `views/system/attachment/chunked-upload.ts`。
- 新窗口只用 `@vben/utils` 的 `openWindow`，不直接 `window.open`（`utils/__tests__/window-open-noopener.test.ts`）。

## 13. 状态管理

- 页面私有状态写在 `index.vue` 的 `ref`、`reactive` 里，搜索条件变量统一叫 `searchForm`。
- 页面太大时，在同目录写 `use-xxx.ts` 拆出选中状态、路由或数据加载，不把全部逻辑塞进一个组合函数。
- 子组件通过 props、`v-model:open` 和刷新回调协作，不共享整页的可写状态。
- 不新建 Pinia store，除非状态确实跨页面共享；全局用户和权限状态用 `@vben/stores`。

## 14. 样式

- 以 Tailwind 原子类为主；组件样式写 `<style scoped>`，长样式外置为 `<style scoped src="./xxx.css">`，类名用 BEM（参考 `components/list-page-toolbar.vue`）。
- 不写非 scoped 的样式；颜色优先用 Ant Design 的 token 或 Tailwind 类；控件定宽这类一次性尺寸可以用 `style`。
- stylelint 检查属性顺序；oxlint 检查 Tailwind 类名顺序。

## 15. 通用组件与工具

| 组件或工具                                                               | 用途                                                    |
| ------------------------------------------------------------------------ | ------------------------------------------------------- |
| `components/business-data-view.vue`                                      | 列表页外框：标题、搜索、操作区、导出、回收站入口        |
| `components/list-more-filters.vue`                                       | 「更多筛选」面板                                        |
| `components/list-page-toolbar.vue`                                       | 搜索区和操作区两栏布局                                  |
| `components/table-status-switch.vue`                                     | 列表状态开关，自带加载、字段权限和失败回滚              |
| `components/table-batch-actions.vue`                                     | 批量启用、停用、删除栏，带权限码判断                    |
| `components/dict-tag.vue`、`dict-select.vue`                             | 字典标签、字典下拉                                      |
| `components/user-select.vue`                                             | 远程搜索选择用户                                        |
| `components/history-range-picker.vue`                                    | 历史时间范围选择器，自带快捷项                          |
| `components/avatar-upload.vue`                                           | 头像裁剪上传                                            |
| `components/resizable-table/`                                            | 全局替换 `ATable`：按字段权限隐藏列、拖动列宽、注册导出 |
| `components/field-aware-controls.ts`                                     | 全局替换 `AFormItem`：按字段权限隐藏或置为只读          |
| `composables/use-table-batch-selection.ts`                               | 批量勾选与批量操作                                      |
| `composables/use-field-access.ts`                                        | 字段权限                                                |
| `composables/use-dict-options.ts`                                        | 字典选项与缓存                                          |
| `utils/audit-columns.ts`                                                 | 审计四列                                                |
| `utils/list-filters.ts`、`complete-list-filter-fields.ts`                | 列表筛选参数与字段                                      |
| `utils/list-text.ts`                                                     | `joinList`、`labelText`、`labelValue`、`withNote`       |
| `utils/interface-time.ts`、`date-time-cell.ts`、`date-picker-presets.ts` | 界面时区时间、时间列、选择器快捷项                      |
| `utils/csv.ts`、`stored-file-download.ts`                                | CSV 下载、签名地址下载                                  |

## 16. 测试

- 测试放在被测代码所在目录的 `__tests__` 里：页面测试放 `views/<模块>/<页面>/__tests__/`，`api`、`store`、`utils`、`layouts` 等目录的测试放各自的 `__tests__/`；只有跨多个模块的页面约定检查（列宽、状态列、列表展示等）放 `views/__tests__/`。
- 测行为：挂载组件、操作界面、断言接口调用和显示结果。不写读源码字符串复述实现的测试；检查旧名字、空转的测试直接删。
- 新增全页面的约定检查时加到 `views/__tests__/`，并让它对现有页面全部通过。

## 17. 工具链

- 提交时 lefthook 依次运行 oxlint、oxfmt、eslint、stylelint（只针对暂存文件）和 `pnpm check:type`；commit-msg 运行 commitlint。
- 禁止 `console.log`（只允许 `console.warn`、`console.error`），业务日志不输出到控制台。
- 改了 `internal/lint-configs/eslint-config/src` 后在该目录运行 `pnpm exec tsdown` 重建 `dist`，否则新规则不生效；再用一个临时违规文件确认规则确实报错。

## 18. 运行与验证

以下命令在仓库根目录执行，优先本地开发循环：

- 开发：`pnpm dev:antd-vogo`。
- 主应用代码：`pnpm -F @vben/web-antd-vogo run typecheck`；跨工作区类型变化用 `pnpm check:type`。
- 行为回归：`pnpm exec vitest run --dom <相关测试文件>`；影响共享包或需要全量回归时用 `pnpm test:unit`。
- 构建验证按需用 `pnpm build:antd-vogo`。`pnpm build:vogo`、`pnpm package:vogo` 只用于明确要求的整套发布构建与打包。
- UI 调整后用浏览器或截图验证关键页面。

## 19. 新增页面检查清单

1. 后端接口、权限码、菜单和按钮行已按[后端开发规范](backend-development.md)第 17 节完成。
2. `src/api/<领域>/<资源>.ts`：命名空间类型 + `xxxApi` 函数。
3. `src/views/<领域>/<页面>/index.vue`：照第 4 节；`edit.vue`：照第 5 节。
4. `src/router/routes/modules/<领域>.ts`：路由镜像，name 与后端菜单、`defineOptions` 一致。
5. 语言包：`navigation.json` 的页面标题和模块语言包，中英文都写。
6. 列表筛选：后端 `listfilter/catalog.json` 加了资源后，前端 `completeListFilterFields` 用同一个资源名（代码生成的模块由生成器追加）。
7. 运行 `views/__tests__`、类型检查；浏览器验证页面。

## 20. 禁止清单

- 禁止直接用 axios 或 `fetch`，统一用 `requestClient`。
- 禁止引入 Ant Design Vue 以外的 UI 库；禁止业务页用 Vben 的 vxe 表格、表单、弹窗 hooks。
- 禁止在模板和脚本里写死中文、中文标点；禁止前端再翻译后端返回的文字或编码；禁止按提示文字判断错误分支。
- 禁止 `dayjs()` 取当前时间、`toLocaleString` 显示时间；禁止原样显示后端时间字符串。
- 禁止 `id: number`；禁止状态开关调编辑接口。
- 禁止直接 `window.open`；禁止 `console.log`。
- 禁止只在前端隐藏代替后端权限校验。
