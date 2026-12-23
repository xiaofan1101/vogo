# 前端开发规范

适用于主应用 `web/apps/web-antd-vogo/` 及其使用的前端共享包。下文 `src/` 指主应用的 `web/apps/web-antd-vogo/src/`；共享包沿用自身目录结构。修改前端代码前，读本页与任务相关的章节。

新页面照第 4、5 节的参考实现写，不自创新的写法。现有页面里与本页不一致的写法不作为新代码的依据；代码生成器的前端模板（`server/internal/service/devtool/tpl/frontend`）也按本页，生成结果与本页不一致时改模板。

相关规范：后端接口与权限见[后端开发规范](backend.md)；列表筛选见[业务列表筛选](../features/system/list-filters.md)；页面拆分见[后台页面职责拆分](frontend-page-boundaries.md)；字典见[字典约定](dictionaries.md)；格式化、lint、提交检查见[规范](../../../web/docs/src/guide/project/standard.md)。

## 1. 技术栈与目录

Vue 3 + TypeScript + Vben Admin + Ant Design Vue。业务页面直接用全局注册的 `<a-*>` 组件加项目自己的封装组件（第 15 节），不用 Vben 的 `useVbenVxeGrid`、`useVbenForm`、`useVbenModal`、`useVbenDrawer`，也不引入其他 UI 库。

```text
src/
├── api/<领域>/<资源>.ts     接口函数和类型；request.ts 是请求客户端；core/ 放登录、菜单、审计、字段权限等通用接口
├── views/<领域>/<页面>/     index.vue 列表页，edit.vue 等编辑表单；页面大时拆 components/、use-xxx.ts
├── views/_core/            登录、个人中心、收件箱、403
├── router/                 routes/modules/<领域>.ts 前端路由；access.ts 按后端菜单生成路由；guard.ts 守卫
├── store/                  只放全局状态（auth.ts）；其余用 @vben/stores
├── composables/            跨页面的组合函数（字典、字段权限、批量勾选等）
├── components/             项目通用组件
├── utils/                  无状态工具（时间、列表筛选、文案拼接、审计列、CSV、下载）
├── adapter/                Vben 组件适配和日期选择器时区；业务页不直接用
├── layouts/                布局、锁屏
└── locales/langs/<语言>/<模块>.json   语言包，各语言结构一致
```

## 2. 页面与路由

- 路由由后端菜单驱动（`accessMode: 'backend'`）：菜单的 name、path、component 都来自 `server/manifest/sql/shared.sql` 的 `admin_menu` 种子，`router/access.ts` 用 `import.meta.glob('../views/**/*.vue')` 找组件。新增页面要在后端加菜单行（`component` 写 `#/views/<领域>/<页面>/index.vue`）。
- `src/router/routes/modules/<领域>.ts` 同步写一份路由镜像：`name` 等于后端菜单 name，也等于页面 `defineOptions({ name })`（keep-alive 依赖这一点）；`path` 等于后端菜单 path；`meta.title` 写 `navigation.<Name>`，中英文都登记（`router/__tests__/navigation-locale.test.ts` 检查）。name、path 与后端菜单一致，只挂在一个路由上的页面 `defineOptions` 名字等于路由名，由 `router/__tests__/route-mirror.test.ts` 检查。`navigation.json` 只放前端自己声明的路由和页面标题。
- Vue 文件用 `<script setup>` + TypeScript，组件声明 `defineOptions({ name: 'Xxx' })`；块顺序 script、template、style（eslint 检查）。
- `index.vue` 只负责筛选、分页、选中行、权限入口和刷新；独立的编辑器、弹窗拆成同目录文件或 `components/`，各自持有表单和提交状态，通过 `v-model:open` 和刷新回调协作。细则见[后台页面职责拆分](frontend-page-boundaries.md)。

## 3. API 文件

- 一律用 `#/api/request` 的 `requestClient`。它已解开响应的 `code/data`，接口失败时统一弹出后端返回的 `message`，页面不用再 catch 后提示。
- 例外：服务器推送的流式接口要逐段读响应体，`requestClient` 做不到，用 `fetch` 加 `AbortSignal`，地址前缀和认证头照 `requestClient` 的取法。现有的是 `api/job-center/index.ts` 的 `subscribeExecutionLogsApi` 和 `api/notification-center/notice.ts` 的 `subscribeInboxApi`，新的流式接口照这两个写。
- 函数写成 `export async function xxxApi(...)`，类型放同文件的 `export namespace XxxApi { Item; ListParams; EditParams }`，列表返回类型写 `{ items: XxxApi.Item[]; total: number }`；大表列表（见数据库规范「索引、约束与查询」）再加 `totalCapped?: boolean`，参数类型继承 `LargeListQuery`（`#/api/core/list`），接口函数加第二个参数 `options?: ListRequestOptions`（`#/api/request`）并展开进请求配置。页面用 `useListTotal()`（`#/composables/use-list-total`）：请求时带上定位参数 `xxxApi({ ...listParams, ...listTotal.position(listParams) })`，返回后调用 `listTotal.update(pagination, listParams, data, xxxApi)`（分页器的 `total` 由它写），分页设置 `showTotal: listTotal.text`。总数超过 10000 条时先显示「正在统计总数…」，统计成功后显示真实总数，页码条放开到真正的最后一页；数不完或出错时提示没有统计完。重新查询或离开页面时取消上一次没数完的请求。列表行必须有 `id`，接着当前页翻时要用。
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
    sortBy?: string;
    sortDirection?: 'asc' | 'desc';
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

- 外框用 `BusinessDataView`。标题右侧按权限显示「已删除数据」，由 `resource` 指定资源。`#extra` 依次放导入、`ListCreateButton` 等页面操作，新增放在末尾。
- 「已删除数据」的[打开方式](../design/2026-09-06-deleted-data-lifecycle.md#平台统一的打开方式)由平台统一配置。`BusinessDataView` 根据首次查询返回的 `viewMode` 选择原位切换、右侧抽屉或底部抽屉。页面用 `@open-deleted="clearBatchSelection"` 清空业务勾选，仅在 `@restored="loadData"` 时按已提交条件刷新原列表。打开和退出时保留原列表的排序、页码、草稿和导出条件。
- 在 `#search` 中用 `<a-form layout="inline" @submit.prevent="handleSearch">` 包住筛选项和 `<ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />`。搜索按钮和回车共用表单提交。查询项带 `data-field="<字段>" data-field-query`，按字段权限隐藏。其余条件放进 `ListMoreFilters`，用 `completeListFilterFields` 和 `buildListFilterParams` 处理。
- 搜索栏下方的 `#batch` 放勾选计数、取消选择和批量操作，`#actions` 放表格专用工具。外框自动在右侧提供导出入口。嵌入页签的列表用 `ListPageToolbar` 的同名插槽。直接引用公共组件，手写页面与生成页面共用一套实现。
- 列定义写在 `index.vue` 的 `const columns = computed(() => [...])`，切换语言时标题会更新；每列写像素 `width`。通用列从 [`LIST_WIDTH`](../../../web/apps/web-antd-vogo/src/utils/list-column-width.ts) 选宽度，例如普通用户名用 `username`，带标签的用 `usernameWithBadge`。特殊列按实际内容、翻译后的表头和同一行可同时出现的按钮留空间，避免按当前页数据伸缩。末尾接 `...createAuditColumns()` 和操作列。
- 主列表、弹窗、抽屉和嵌套表格都按**一个独立业务字段一列**展示。名称与编号、手机号与邮箱、邮箱与验证状态、起止时间、状态与错误信息分别设列，不在一个单元格内换行、拼接或堆放。参考[会员列表](../../../web/apps/web-antd-vogo/src/views/member/list/index.vue)，账号、用户 ID、昵称、真实姓名、手机号、邮箱、邮箱验证状态各有独立表头。
- 同一字段的多个值（如角色、岗位、标签）、标识身份的辅助徽标、进度条和它的百分比、缩略图及其占位、行内操作可以留在同一格。接口只提供一个展示值（如审计人显示名）时按原值显示，不解析字符串拆列。
- 使用对应字段的 `dataIndex` 或独立的 `key`，让公共表格能按字段控制可见性和列宽。派生列也要遵守来源字段权限，例如隐藏邮箱时一并隐藏邮箱验证状态。检查表格、悬浮提示和当前页导出，确保可见列一致且不泄露隐藏值。全部及筛选结果导出按服务端导出定义检查。
- 存代码的列（状态、类型、渠道、服务商等）显示按界面语言翻译的名称，筛选用同一组名称的下拉，用词与后台导出文件一致。几个页面共用的名称函数在 [`code-labels.ts`](../../../web/apps/web-antd-vogo/src/utils/code-labels.ts)，「更多筛选」也用它；没有登记名称的代码原样显示。回收站的名称由后端给出，登记在 [`code_names.go`](../../../server/internal/library/recyclecatalog/code_names.go)，关键字也按名称搜索。
- `<a-table>` 由 `ResizableTable` 统一设置默认尺寸 `middle`。普通列表可省略 `size`，需要紧凑布局时显式指定 `size="small"`。
- `ResizableTable` 默认按列宽固定布局，`max-content` 按各列像素宽度之和滚动。数字 `scroll.x` 是最小滚动宽度，列宽总和更大时按总和滚动。普通文字、`customRender` 及 `bodyCell` 返回的纯文字默认单行省略，悬停显示格式化或脱敏后的全文。已有 `ellipsis: true` 的文字列沿用 Ant Design 的提示。确实需要保留原始布局的列可指定 `ellipsis: false`。
- 单元格内有辅助徽标或控件时，纯文字 `div` 和独立的纯文字 `span` 也会单行省略，保留页面已有的 `title`。同一格中要并排放文本、图标或控件时，外层用 `flex min-w-0`，文字用 `min-w-0 truncate` 和 `:title`，控件用 `shrink-0`。操作列、开关和其他交互组件自行布局。
- 同一字段的多个标签用 `TableCellTags`，传入已翻译的标签数组或键值对。用 `joinList` 连接纯文字列表。保留完整文字供悬浮提示和当前页导出，不在脚本里截短。缩略图用 `ListThumbnail`，在调用处指定尺寸，加载失败仍占同样的空间。`name` 只能传入有权限展示的名称，字段隐藏时使用通用预览文案。
- 表格是 `<a-table :scroll="{ x: 'max-content' }" :row-selection row-key="id">`，分页用 `reactive({ current, pageSize, total })`。`ResizableTable` 默认在页码前显示当前筛选条件下的总数，普通页面无需配置 `showTotal`。独立分页器引用 `#/components/list-pagination.vue`，共用 `formatListTotal`。隐藏单页页码时仍显示总数，关闭分页的表格不显示总数。
- `BusinessDataView` 内的分页主表自动撑满可用高度。无分页的独立主表加 `main-table`，例如[菜单管理](../../../web/apps/web-antd-vogo/src/views/system/menu/index.vue)。它只启用主表布局，不开启分页或导出。主表可直接放在正文、单层权限容器或主列表页签中，加载状态传给表格的 `loading`。页面最外层有权限容器时，给该容器加 `h-full`。独立分页列表将 `a-spin` 的 `wrapper-class-name` 设为 `list-page-items`，将 `ListPagination` 放在它后面。无分页的页面可用 `fill` 单独撑满卡片。
- `ResizableTable` 和 `ListPagination` 默认显示每页条数选择器。普通列表参考[用户管理](../../../web/apps/web-antd-vogo/src/views/system/user/index.vue)，初始每页 10 条，分页事件同时更新 `current` 和 `pageSize`，请求和导出使用同一份分页状态。独立分页器可同时绑定 `v-model:current` 和 `v-model:page-size`。本地分页使用组件默认值或 `defaultPageSize`，避免用固定的 `pageSize` 锁住条数。选择更大条数后即使只剩一页，也应能切回较小条数。
- [公共横向滚动条](../../../web/apps/web-antd-vogo/src/components/resizable-table/table-scrollbar.vue)根据实际表体和列宽在溢出时显示，位于分页之前，整页滚动时只在所属表格范围内吸附。使用自定义横条时仅将对应表体的原生滚动条高度设为零，保留纵向滚动条。无法单独隐藏原生横条的浏览器使用原生滚动条。多表格、详情和展开行保留各自的高度，不逐表指定 `main-table`。同一页面的各张表独立滚动。不要给表格外层再包一层横向滚动容器。
- 横向滚动条和页签的“更多”按钮会改变被观察区域的尺寸。两者将 `ResizeObserver` 触发的测量合并到下一动画帧，卸载时取消待执行的测量。升级 Ant Design Vue 时检查[页签补丁](../../../web/patches/ant-design-vue@4.2.6.patch)的 ES 和 CommonJS 入口，并回归抽屉开关、页签切换和窗口缩放。
- 窗口宽度至少 768px、扣掉标题、工具栏和分页等内容后至少剩余 240px 时，主列表内部滚动，表头和分页保持可见。空间不足时整页滚动。弹窗、抽屉、嵌套表格和自设 `scroll.y` 的表格沿用各自布局。不要添加占位数据行或按固定行高计算页面高度。
- 左侧导航、右侧单张分页主表的分栏页可参考[部门管理](../../../web/apps/web-antd-vogo/src/views/system/dept/index.vue)。在 `BusinessDataView` 正文下给分栏容器加 `list-page-split`，将表格直接放在其子元素 `section` 中。分栏容器分配两栏的可用高度，左侧导航独立滚动，右侧主表在窗口宽度至少 768px 时固定表头。切换节点时可通过表格实例的 `scrollToTop()` 回到首行并保留横向位置。
- 宽表在列定义开头连续放置主要识别列（`fixed: 'left'`），末尾连续放置操作列（`fixed: 'right'`）。RTL 下 Ant Design Vue 自动交换固定位置，业务页面保持列定义不变。[固定列补丁](../../../web/patches/ant-design-vue@4.2.6.patch)按交换前的列顺序校验，升级时用中文、英文和阿拉伯语回归固定位置及错误配置警告。表格容器小于 720px 时由表格封装解除两侧固定，保持表格内横向滚动。金额、数量和排序值右对齐。
- 批量操作用 `useTableBatchSelection` 和 `TableBatchActions`，有权限时常驻，无勾选时禁用。标准操作使用状态、删除参数，其他操作使用 `actions` 和 `handleBatchAction`，为每项提供稳定唯一的 `key`，由执行函数返回请求的 Promise。公共组件负责防重复点击、显示当前按钮的加载状态和失败恢复。有额外输入的操作使用默认插槽。通过 `getCheckboxProps` 禁选无效行，按所选行状态禁用不适用的动作，确认后用一次请求提交 ID 集合。状态列用 `TableStatusSwitch`。
- 行操作用 [TableRowActions](../../../web/apps/web-antd-vogo/src/components/table-row-actions.vue)，列定义用 [createActionColumn](../../../web/apps/web-antd-vogo/src/utils/action-column.ts)。按使用频率排列，先按 `access` 和 `visible` 过滤，再把危险操作放在末尾。最多 3 项时直接显示，超过 3 项时显示前 2 项和「更多」。租户列表需要常驻「详情、编辑、续费」，用 `:primary-count="3"` 配合 `createActionColumn('business')`。
- 列宽按该列同一行能同时展示的最大操作数设置。`1`、`2`、`3` 对应 90、140、180px，`'more'` 和 `'business'` 对应 200、240px。长文案可传第二个参数指定宽度。切换页码或权限时保持列宽，按钮不换行；放不下时各按钮平分宽度，短文案保持完整，长文案显示省略号，悬停看全文。
- 每项提供稳定唯一的 `key`、本地化 `label` 和 `run`，需要授权时传 `access`。`disabled` 配合 `title` 说明禁用原因。异步操作返回 Promise，组件处理等待和重复点击。已有独立子菜单的特殊交互可用默认插槽，插槽内自行做权限判断。
- 用户与会员列表引用 [AccountSecurity](../../../web/apps/web-antd-vogo/src/components/account-security/index.vue) 处理账号安全、操作人复核及批量操作。权限来自 [actions.ts](../../../web/apps/web-antd-vogo/src/components/account-security/actions.ts)。重置二次验证无权限时隐藏，未开启时禁用并说明原因。批量确认要冻结当时的跨页选择。前端只交目标 ID 和动作，收件地址由后端确定。
- 单条删除用 `Modal.confirm`，`onOk` 里依次调接口、`clearBatchSelection()`、`message.success`、重新加载。
- 用 `useListQuery` 保存已提交的筛选条件。列表请求、翻页和全量导出读取 `applied.value`。搜索和重置调用 `search()` 回到第 1 页，重置前先恢复各项默认值和默认排序。`refresh()` 保留当前页、每页条数和排序，输入中的草稿不提交。三种操作通过 `useListQuery({ clearSelection, ... })` 清空勾选。切换业务范围时同样清空。翻页保留跨页勾选的记录和 ID，批量操作提交全部勾选项。不要在加载一页数据的函数中清空勾选。页面末尾调用 `useFieldAccess('<资源码>')`。

### 表头排序与人工顺序

- 服务端分页列表从 `useListQuery` 取 `sorting`，表格传 `:sorting="sorting" sort-resource="post"`（按资源替换 `post`）。从[清单](../../../server/internal/library/listfilter/catalog.json)读取 `sortable`，只显示有查看权限的可排序列。按升序、降序、默认顺序循环，禁止对一页数据独立排序。完整加载的小表才可用本地比较器。
- 每次加载调用一次 `const request = sorting.start()`，传入 `...applied.value` 和 `...sorting.params`。成功后通过 `if (!request.accept()) return` 再更新数据、分页和导出条件。`finally` 中仅当 `request.finish()` 返回真时结束加载。失败恢复上次成功的排序和页码，过期响应不改变界面。
- 点表头回第 1 页，保留每页条数、草稿和跨页勾选。搜索保留排序，重置先调用 `sorting.reset()`。切换业务范围调用 `sorting.reset(true)` 并清空勾选和导出信息。加载期间禁用导出。`useListExport` 将排序单独存入 `order`，全量导出保留顺序，不能把排序当作筛选。
- 数字人工顺序用 `createManualOrderColumn()` 和 `ManualOrderInput`，新增不预填 0。菜单、部门和会员菜单使用 `useSiblingOrder` 和 `SiblingOrder`，仅在完整、未筛选且可编辑的同级组中提供拖动、上移和下移。其他普通列表不加 `sort` 列、筛选和表单。参见[逐页规则](../design/2026-12-18-list-sorting.md)。

代码生成器生成的列表页（`tpl/frontend/index.vue.tpl`）同样按本节写：`BusinessDataView` 传 `resource="<资源码>"` 和回收站列表显示的列 `:fields`（与后端回收站资源的列一致），查询项带 `data-field`，「更多筛选」是 `completeListFilterFields('<资源码>', [创建时间区间])`，末尾调用 `useFieldAccess('<资源码>')`。搜索栏按查询方式生成控件：区间是 `HistoryRangePicker`（时间用 `setFilterDateRange`、日期用 `setFilterCalendarRange` 换算成起止参数）或最小值、最大值两个数字输入框，`IN`、`NOT IN` 是多选（绑定字典时是字典多选，否则可输入多个值），布尔是是、否下拉，绑定字典的单值是 `DictSelect`（各类型支持的查询方式见后端规范第 4 节）。资源码是 `<模块>:<表名>`，表名里的下划线换成连字符，后端的权限码、回收站资源、「更多筛选」目录和字段权限目录都用它（见[后端开发规范](backend.md)第 4 节「代码生成的模块」）。生成的列表页的行为测试是 `views/dev/gen/__tests__/generated-list-page.test.ts`，挂载由后端测试保持最新的 golden 页面（同目录的 `generated-list/`）。

```ts
import TableRowActions from '#/components/table-row-actions.vue';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { createManualOrderColumn } from '#/utils/manual-order-column';

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('system.texts.postName'),
    width: LIST_WIDTH.name,
  },
  { dataIndex: 'code', title: $t('system.texts.postCode'), width: 180 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  createManualOrderColumn(),
  ...createAuditColumns(),
  createActionColumn(3),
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
<TableRowActions
  v-else-if="column.key === 'action'"
  :items="[
    { key: 'members', label: $t('system.texts.members'), access: 'system:user:list', run: () => handleMembers(record) },
    { key: 'edit', label: $t('common.edit'), access: 'system:post:edit', run: () => handleEdit(record) },
    { key: 'delete', label: $t('common.delete'), access: 'system:post:delete', danger: true, run: () => handleDelete(record) },
  ]"
/>
```

## 5. 新增和编辑表单

### 选择容器

| 场景 | 统一做法 | 参考 |
| --- | --- | --- |
| 1～5 个简单字段，单一操作 | 用 `<a-modal centered>`，标签在上，控件在下 | [岗位](../../../web/apps/web-antd-vogo/src/views/system/post/edit.vue) |
| 6 个及以上可编辑字段，或带动态字段、分组、权限树、证书或长配置文本的复杂表单 | 引用 `FormDrawer`，右侧打开，固定标题和底部操作，只有内容区滚动 | [用户](../../../web/apps/web-antd-vogo/src/views/system/user/edit.vue)、[套餐](../../../web/apps/web-antd-vogo/src/views/tenant/package/edit.vue) |
| 需要对照预览、多个配置页签或独立工作流 | 使用加宽抽屉或独立页。多步骤发布、权限工作区保留专用操作栏 | [任务](../../../web/apps/web-antd-vogo/src/views/task-center/jobs/editor-drawer.vue)、[角色](../../../web/apps/web-antd-vogo/src/views/system/role/edit.vue) |
| 删除、停用及其他需确认的操作 | 用简短确认框，说明对象及后果，保留权限与已有二次验证 | `Modal.confirm` |

新增和修改共用表单时，分别调用 `createXxxApi`、`updateXxxApi`。新增请求移除顶层 `id`，修改请求必须传入记录 ID。请求类型可复用 [CreatePayload 和 UpdatePayload](../../../web/apps/web-antd-vogo/src/api/core/write.ts)。

按同一操作可能出现的可编辑字段判断，新增和编辑共用一种容器。详情、历史记录、裁剪和只读预览根据内容选择，列表筛选不计入表单字段。代码生成器的 [edit.vue.tpl](../../../server/internal/service/devtool/tpl/frontend/edit.vue.tpl) 以 `EditColumns` 数量选择容器，新生成的业务页如有动态内容，再按用途分组。

### 布局和交互

- 直接引用 [FormDrawer](../../../web/apps/web-antd-vogo/src/components/form-drawer.vue) 和 [FormSection](../../../web/apps/web-antd-vogo/src/components/form-section.vue)。业务组件拥有表单数据、权限、校验和保存，公共组件负责标题、关闭、提交状态、间距及响应式布局。
- `<a-form layout="vertical">` 内按业务含义分组。`FormSection` 可传 `title` 和 `icon`，单组可以省略标题。容器可用宽度达到 560px 时排两列，较窄时排一列。多行文本、起止时间、权限树等宽字段给 `a-form-item` 加 `class="field-wide"`。隐藏字段不留空位，整组隐藏时不显示标题。
- 常用项优先，排序、备注等低频选项可放在「更多设置」中。影响账号或授权的摘要只展示有权查看的值，沿用表单字段权限和界面时区，使用业务名称，禁止展示密码、令牌或密钥。
- 底部取消在前，主操作在后。用 `ok-text` 说明创建、保存或提交等动作。`confirm-loading` 期间防止重复提交和误关。表单校验失败要让用户看见错误，分标签页的表单先切回对应页签。
- 使用 [useModalSubmit](../../../web/apps/web-antd-vogo/src/composables/use-modal-submit.ts) 的弹窗提交满 3 秒后可点「收起」。收起后请求继续执行，完成前拦截同一对象的重复提交。请求结束时保留结果提示，只能自动关闭发起请求时的弹窗。

### 数据与提交

- 打开状态用 `const open = defineModel<boolean>('open', { default: false })`，父页面写 `<PostEdit v-model:open="editOpen" :record="editRecord" @success="loadData" />`；不用 `defineExpose({ open })` 再由父页面调方法。组件在 `watch(open)` 里按 `props.record` 填表单、取数据。
- 打开前要检查的条件（如必须先选的上级记录还没选）放在父页面的打开函数里，不满足就不把 `open` 设成 `true`；不在组件里打开后再关掉，否则弹窗会闪一下。
- 初值：列表项包含全部可编辑字段时直接用列表行；不包含时按 id 调后端的 `detail` 接口，并丢弃表单已换成别的记录后才回来的结果（见代码生成器模板 `edit.vue.tpl` 的 `openCount`）。取不到数据就关闭表单，不能拿空表单提交。
- 能搜索的 `a-select`（`show-search` 或 `mode="multiple"`）写 `option-filter-prop="label"`，选项用 `:options` 传；默认是拿输入的文字和选项的值比较，值是编号时按名称搜不到。按关键字到后端搜的写 `:filter-option="false"`（`utils/__tests__/searchable-select.test.ts` 检查）。
- 后端用编号 0 表示没选时，表单里换成 `undefined`，否则下拉框显示「0」、必填校验也拦不住；提交时再换回 0。
- 下拉框和日期面板展开时按 Esc 只收起面板，由 [popup-escape.ts](../../../web/apps/web-antd-vogo/src/utils/popup-escape.ts) 统一处理（bootstrap 安装），页面不用管。
- 校验规则写成 `computed`，提示文字来自本模块语言包。
- 底栏提交用 `validateEditorForm(formRef.value)`，校验失败时定位首个错误并停止保存。分标签页时可传入显示错误字段所在页签的回调。单独校验某个字段时要捕获校验失败。

```ts
const rules = computed(() => ({
  code: [{ message: $t('system.texts.enterAPostCode'), required: true, trigger: 'blur' }],
  name: [{ message: $t('system.texts.enterAPostName'), required: true, trigger: 'blur' }],
}));

async function handleOk() {
  if (!(await validateEditorForm(formRef.value))) return;
  try {
    confirmLoading.value = true;
    const { id, ...fields } = formState.value;
    await (id ? updatePostApi({ ...fields, id }) : createPostApi(fields));
    message.success($t('system.texts.operationSuccessful'));
    open.value = false;
    emit('success');
  } finally {
    confirmLoading.value = false;
  }
}
```

退款弹窗在本标签页的 `sessionStorage` 保存尚未收到明确结果的请求，按操作人所属租户、操作人、目标租户、订单隔离。重新挂载后沿用原请求号、金额和原因。收到明确结果或主动放弃后移除，不能保存重试信息时阻止提交。

### 生成器公共控件

- 「开发工具 → 代码生成」打开[配置列表](../../../web/apps/web-antd-vogo/src/views/dev/gen/index.vue)。新增时进入 `/dev/gen/config/new`，可选择已有表或从零建表。列表中的「生成配置」按 ID 打开同一个[可视化编辑器](../../../web/apps/web-antd-vogo/src/views/dev/gen/visual.vue)，直接进入基础配置。首次保存前可修改推断的控件和引用。实体名由表名推导，只读。模块名不能为 Go 关键字或 `main`。
- 可选整数区分空值和 0。生成表单把明确清空的可空日期、时间、整数和 JSON 提交为 `null`。JSON 校验序列化后最多 100 KiB，超出安全整数范围或会丢失精度的数值需写成字符串。
- 可视化编辑器使用 [控件目录](../../../web/apps/web-antd-vogo/src/views/dev/gen/modules/controls.ts)、[属性检查](../../../web/apps/web-antd-vogo/src/views/dev/gen/modules/control-props.ts) 和 [列规则](../../../web/apps/web-antd-vogo/src/views/dev/gen/modules/column-rules.ts)。配置统一写入 `masterColumns`，设计区只保存顺序。生成表单按 `formGridCols` 排成 1–4 列，`formGridSpan` 不得超过列数。
- [级联控件](../../../web/apps/web-antd-vogo/src/components/reference-cascader.vue) 只提交末级 ID，回显使用有权查看的完整路径。级联和树形引用按父级分批加载，满 50 项时用最后一项的 ID 作为 `afterId` 续取。“更多”不能作为选中值提交。[树形父级控件](../../../web/apps/web-antd-vogo/src/components/parent-tree-select.vue) 调用本模块的列表接口，排除自身和后代。树表按层分页，筛选时显示平铺结果及路径。
- 生成表单和搜索栏用 [FormIconPicker](../../../web/apps/web-antd-vogo/src/components/form-icon-picker.vue) 绑定图标值。弹层搜索框只筛选图标，不参与外层表单校验。富文本编辑器依赖同一份 ProseMirror 模型和变换实现，更新相关依赖后要验证换行、分段及回填。服务端按白名单清洗富文本，编辑器工具栏或扩展变化后，在仓库根目录运行 `VOGO_UPDATE_GOLDEN=1 npx vitest run packages/effects/plugins/src/tiptap/__tests__/server-sanitizer.test.ts` 更新样例，再跑 `genfield` 的清洗测试。
- 生成列表只导出勾选 `isExport` 的列。本页、选中项和筛选结果都由后端任务生成，本页和选中项传实际记录的 `selectedIds`。普通筛选项清空后的空数组不传，空的 `selectedIds` 仍须报错。未勾选导出列时不提供导出入口。导出任务列表、筛选和详情从生成登记读取页面标题的翻译键，内置导出类型使用各自的文案。
- [生成页面挂载测试](../../../web/apps/web-antd-vogo/src/views/dev/gen/__tests__/generated-controls-page.test.ts) 使用全控件和树形样例。改模板后在 `server` 运行 `VOGO_UPDATE_GOLDEN=1 go test ./internal/service/devtool -run TestGeneratedListPageGoldenIsCurrent`，格式化生成的前端样例并复查对应测试。

- [ReferenceSelect](../../../web/apps/web-antd-vogo/src/components/reference-select.vue) 用 `table` 指定父表，`tree` 开启逐层加载。单选绑定字符串 ID，`mode="multiple"` 绑定字符串数组，组件负责搜索和回显。
- 选部门一律用 [DeptTreeSelect](../../../web/apps/web-antd-vogo/src/components/dept-tree-select.vue)：打开时只取顶层一批，展开时取下一级，每批 100 个、超过时点「更多」；输入关键字后由后端平铺搜索并显示上级路径；已选部门按编号回显名称。`selectable` 让不能选的部门（目录同步的、停用的）显示为禁用，`excludeId` 排除自己和下级，`extraOptions` 放「顶级部门」「未分配部门」这类固定选项，`within` 只列某个部门和它的下级。没有部门查看权限时不请求部门。页面不要一次取全部部门再在本地建树或筛选；「更多筛选」里的部门字段用 `kind: 'dept'`。按上级分批加载的树用 [useLazyTree](../../../web/apps/web-antd-vogo/src/composables/use-lazy-tree.ts)。
- [AttachmentUpload](../../../web/apps/web-antd-vogo/src/components/attachment-upload.vue) 只绑定附件 ID。用 `kind` 区分图片和文件，`multiple` 开启多选。列表用 [AttachmentCell](../../../web/apps/web-antd-vogo/src/components/attachment-cell.vue) 展示首项及总数。颜色使用 [ColorInput](../../../web/apps/web-antd-vogo/src/components/color-input.vue)，非空值格式为 `#RRGGBB`。

## 6. 列表约定（测试检查）

`src/views/__tests__` 的测试扫描所有页面：

| 约定 | 测试 |
| --- | --- |
| 每个列定义写像素 `width`（`LIST_WIDTH` 预设或 50～360 的数值）；每个 `<a-table>` 有 `:scroll=` 或 `table-layout="fixed"` | `table-column-widths.test.ts` |
| 会员、租户等列表的独立字段分列，会员列表、资金流水和签到记录的可见列及当前页导出遵守字段权限 | `list-display-consistency.test.ts`、`views/member/list/__tests__/member-import-export.test.ts`、`views/member/__tests__/member-activity-columns.test.ts` |
| 可修改的管理列表有审计四列（`...createAuditColumns()`）；末尾列顺序固定为 `status, sort, createdByName, createdAt, updatedByName, updatedAt`（操作列除外）；不显示 `createdBy`、`updatedBy`、`deletedAt`、`deletedBy`；只有数字输入的列表显示 `sort` 列，树形拖动用同级移动控件 | `list-display-consistency.test.ts` |
| 可编辑的二值状态列用 `<TableStatusSwitch>`；日志、只读、多状态列表不用 | `status-column-consistency.test.ts` |
| 普通管理表同时有 `<TableBatchActions>` 和 `:row-selection`；只读表和需要逐条决策的页面不提供通用批量操作；单条删除后清空勾选 | `batch-operation-consistency.test.ts` |
| `validate()`、`validateFields()` 放在带 `catch` 的 `try` 里，或链式接 `.catch` | `form-validation-failure.test.ts` |
| 模板里的时间格式化后显示，不用 `toLocaleString`；流水、日志类列表的时间列标题按具体业务事件命名 | `template-time-display.test.ts`、`operational-timestamp-labels.test.ts` |

查询用的时间范围选择器用 `HistoryRangePicker`，或绑定 `utils/date-picker-presets.ts` 里与类型匹配的快捷项（`utils/__tests__/date-picker-presets.test.ts`）。业务规定了不同起点的专用快捷项时（如租户续费从当前到期时间起算），在该测试的 `PRESET_PROVIDERS` 里登记选择器和理由。

## 7. 权限

- 模板里用 `v-access:code="'<领域>:<资源>:<动作>'"`，脚本里用 `useAccess().hasAccessByCodes([...])`；不用 `AccessControl` 组件和 `v-access:role`。
- 权限码与后端 `permission.go`、菜单按钮行一致：列表 `:list`、新增 `:add`、编辑和改状态 `:edit`、删除 `:delete`。按钮所用的权限码有测试逐个核对（如 `views/system/__tests__/system-button-access.test.ts`）。
- 前端隐藏只是体验，后端必须有权限校验。
- 需要字段权限的页面调用 `useFieldAccess('<资源码>')`；表单项写 `data-field`（或 `name`），全局注册的 `AFormItem` 会按字段权限隐藏或置为只读。

## 8. 字典

- 状态、性别等固定值的标签和下拉用 `DictTag`、`DictSelect`（`src/components/dict-tag.vue`、`dict-select.vue`，需要显式 import），绑定 `sys_` 开头的平台内置字典：

  ```vue
  <DictTag type="sys_common_status" :value="record.status" />
  <DictSelect v-model:value="formState.gender" type="sys_user_gender" value-type="number" />
  ```

- 单选按钮和多选框分别用 [DictRadio](../../../web/apps/web-antd-vogo/src/components/dict-radio.vue) 和 [DictCheckbox](../../../web/apps/web-antd-vogo/src/components/dict-checkbox.vue)。`DictSelect` 设置 `mode="multiple"` 后与多选框一样绑定字符串数组。
- 脚本里取选项用 `useDictOptions`；字典修改后调用 `invalidateDictOptions()`。缓存按语言分开。
- 引用的字典编码必须是存在的平台内置字典，细则见[字典约定](dictionaries.md)。

## 9. 文字与语言

- 界面文字用 `$t`，每种语言的语言文件都要写（16 种，清单见 `src/locales/index.ts`），结构一致；不在模板和脚本里写死中文或中文标点（`locales/__tests__/locale-completeness.test.ts` 检查，注释和样式除外）。
- 阿拉伯语从右往左显示，左右方向的样式用逻辑写法：Tailwind 用 `ms-*`/`me-*`、`ps-*`/`pe-*`、`start-*`/`end-*`、`text-start`/`text-end`、`border-s`/`border-e`，CSS 用 `margin-inline-start`、`inset-inline-start` 等；左右对称的居中、JS 计算坐标的图表和浮层除外。代码、日志、IP 等机器文本的容器加 `dir="ltr"`。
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
- 服务端当场连接外部系统的接口（测试连通性、企业登录、发短信、关闭渠道订单等）加 `{ timeout: EXTERNAL_REQUEST_TIMEOUT }`（[external-request.ts](../../../web/apps/web-antd-vogo/src/api/external-request.ts)）：默认 10 秒会先断开，看不到服务端给的原因。
- 成功提示用 `message.success`，文案来自语言包。
- 删除、清除等不可恢复的操作，以及停用租户这种让很多人立即不能使用的操作，用 `Modal.confirm` 二次确认。
- 页面和组件外代码直接使用 antd 的 `message`、`Modal.confirm` 和 `notification`。静态提示的主题和文字方向由 [app.vue](../../../web/apps/web-antd-vogo/src/app.vue) 统一同步，[bootstrap.ts](../../../web/apps/web-antd-vogo/src/bootstrap.ts) 在安装路由前先初始化一次。页面不单独调用全局配置方法。
- 新增局部 `ConfigProvider` 时也要传入 [antdDirection](../../../web/apps/web-antd-vogo/src/adapter/antd-config.ts)，避免局部配置的默认方向覆盖阿拉伯语提示的方向。

## 12. 导入、导出、上传与新窗口

- `TableExportButton` 提供「导出当前页」「导出本页已选」「导出全部筛选结果」「导出全部」。前两项使用当前表格可见列和数据，计数为零时禁用。未接入后台导出时只显示前两项。已接入时，无权限用户点击后两项会收到权限提示。本页统计在菜单打开时读取，排除展开区域内嵌的子表。
- 只需要勾选导出的列表在数据变量之后声明 `const exportSelection = useTableExportSelection(() => rows.value.map((row) => row.id))`，参数返回当前页各行的行键；翻页、刷新或切换范围后只保留仍在当前页的勾选，已选数与「导出本页已选」一致。将 `:export-selection="exportSelection"` 传给 `BusinessDataView`，将 `:row-selection="exportSelection.rowSelection"` 传给主表，`useListQuery` 指定 `clearSelection: exportSelection.clearSelection`。独立抽屉用 `TableExportScope` 包住表格，传入自己的 `selection`，通过默认插槽获取 `rowSelection`。该组件隔离导出登记，不与父列表共用勾选或后台导出范围。见 `views/system/post/members.vue` 和 `components/__tests__/table-export.test.ts`。
- 依赖状态的批量动作通过 `useTableBatchSelection` 的 `allSelected` 检查所有已选行，缺少快照或状态不适用时禁用。业务队列、任务告警和导出任务的批量取消传 `pendingOnly: true`，即使只勾选一条也由服务端复核等待状态。
- 支持后台导出的页面通过 `useListExport()` 保存最近一次成功的列表查询，将 `:list-export="listExport"` 传入 `BusinessDataView`。支持排序时按第 4 节处理请求，其他列表用 `beginRequest()` 返回的函数判断请求是否仍为最新。过期响应不能覆盖行、分页、加载状态或导出条件。请求成功且未过期时调用 `setListExport(类型, 本次请求参数, 响应, 固定范围字段名数组)`，切换父级时清除旧范围。字典类型、所属任务等父级条件必须显式列为固定范围。页面用 `undefined` 表示「全部」或开关未生效，公共函数保留有含义的 `false`、`0` 和 `-1`。独立抽屉使用自己的 `provideTableExport()` 和 `TableExportButton`（见 `views/system/dict/data.vue`）。
- 前后端共用[导出权限清单](../../../server/internal/service/system/exporttask/permissions.json)，每种类型的权限码都必须满足。新增类型要同步登记任务页名称、后台类型和字段权限映射、查询条件与导出列白名单。每列的表头和取值为代码的名称登记在后端各语言的 `export_column.json`、`export_value.json`，用词与页面一致，取值类别写在 `listSources` 的 `values`。公共按钮统一预检、确认、创建后台任务，有任务列表权限时跳转到 `/system/export-task`。行数阈值由服务端管理，前端遵循预检响应的 `confirmRequired` 和错误提示，忽略筛选时单独要求确认。权限和行数限制由服务端复核，见[业务列表筛选](../features/system/list-filters.md)。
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
- 例外：样式要作用到挂在 `body` 上的弹层，或布局的滚动容器时，scoped 管不到，可以另写一个不带 scoped 的 `<style>` 块。选择器必须用组件自己的类名限定（弹层的 `popup-class-name`、`:has(.组件类名)`），不改全局元素，并写注释说明原因。现有：`components/history-range-picker.vue`、`components/business-data-view.vue`、`views/_core/profile/index.vue`。
- stylelint 检查属性顺序；oxlint 检查 Tailwind 类名顺序。

## 15. 通用组件与工具

| 组件或工具 | 用途 |
| --- | --- |
| `components/form-drawer.vue`、`form-section.vue` | 表单抽屉、分组和自适应网格 |
| `utils/validate-editor-form.ts` | 底栏手动提交时校验并定位错误 |
| `components/business-data-view.vue` | 列表页外框：标题、搜索、操作区、导出、回收站入口 |
| `components/list-more-filters.vue` | 「更多筛选」面板 |
| `components/list-page-toolbar.vue` | 上方筛选，下方左侧批量操作、右侧表格工具 |
| `components/list-search-actions.vue`、`list-refresh-button.vue` | 搜索、重置、刷新按钮组和独立刷新按钮 |
| `components/list-create-button.vue` | 页面新增按钮 |
| `components/table-row-actions.vue`、`utils/action-column.ts` | 行内操作、权限过滤、更多菜单和操作列宽度 |
| `composables/use-list-export.ts` | 导出权限、已生效的筛选条件和固定范围 |
| `composables/use-list-query.ts` | 已提交筛选条件与输入草稿分离，管理查询、刷新和勾选清理 |
| `components/table-status-switch.vue` | 列表状态开关，自带加载、字段权限和失败回滚 |
| `components/table-batch-actions.vue` | 批量启用、停用、删除栏，带权限码判断 |
| `components/dict-tag.vue`、`dict-select.vue` | 字典标签、字典下拉 |
| `components/user-select.vue` | 远程搜索选择用户 |
| `components/history-range-picker.vue` | 历史时间范围选择器，自带快捷项 |
| `components/avatar-upload.vue` | 头像裁剪上传 |
| [SafeMarkdownBody](../../../web/packages/effects/common-ui/src/components/safe-markdown-body/safe-markdown-body.vue) | 后台文档、会员通知、系统配置和门户正文共用。只传 Markdown 原文，编辑器联动滚动时加 `source-lines`。页面不直接渲染 HTML |
| `components/resizable-table/` | 全局注册为 `ATable`，按字段权限隐藏列、文本省略与悬浮提示、拖动列宽、注册导出 |
| `components/table-cell-tags.vue` | 一行展示多个标签，悬浮显示全部内容 |
| `components/list-thumbnail.vue` | 文件列表和图库的缩略图及加载失败占位 |
| `components/field-aware-controls.ts` | 全局注册为 `AFormItem`，按字段权限隐藏或置为只读 |
| `composables/use-table-batch-selection.ts` | 批量勾选与批量操作 |
| `composables/use-field-access.ts` | 字段权限 |
| `composables/use-dict-options.ts` | 字典选项与缓存 |
| `utils/audit-columns.ts` | 审计四列 |
| `utils/list-filters.ts`、`complete-list-filter-fields.ts` | 列表筛选参数与字段 |
| `utils/list-text.ts` | `joinList`、`labelText`、`labelValue`、`withNote` |
| `utils/interface-time.ts`、`date-time-cell.ts`、`date-picker-presets.ts` | 界面时区时间、时间列、选择器快捷项 |
| `utils/csv.ts`、`stored-file-download.ts` | CSV 下载、签名地址下载 |

## 16. 测试

- 同时使用 antd 和项目表单项、表格封装的挂载测试，调用与应用入口相同的 [registerAntdComponents(app)](../../../web/apps/web-antd-vogo/src/adapter/antd-components.ts)，避免重复注册 `AFormItem` 和 `ATable`。
- 测试放在被测代码所在目录的 `__tests__` 里：页面测试放 `views/<模块>/<页面>/__tests__/`，`api`、`store`、`utils`、`layouts` 等目录的测试放各自的 `__tests__/`；只有跨多个模块的页面约定检查（列宽、状态列、列表展示等）放 `views/__tests__/`。
- 测行为：挂载组件、操作界面、断言接口调用和显示结果。不写读源码字符串复述实现的测试；检查旧名字、空转的测试直接删。
- 新增全页面的约定检查时加到 `views/__tests__/`，并让它对现有页面全部通过。
- 单个用例的超时统一是 30 秒，写在 `web/vitest.config.ts` 的 `testTimeout`（默认 5 秒在负载约 50 时误报过约 47 个用例；较重的语言包扫描和页面加载用例单独跑约 2～2.5 秒，30 秒留了约 12 倍，真正卡死的仍会失败）。不要为机器忙再给单个用例加超时；单独跑就接近 30 秒的先查原因。

## 17. 工具链

- 提交时 lefthook 依次运行 oxlint、oxfmt、eslint、stylelint（只针对暂存文件）和 `pnpm check:type`；commit-msg 运行 commitlint。
- 在 `.claude/worktrees/` 下的工作目录提交，钩子照样检查全部暂存文件，忽略规则里的 `.claude` 不影响它。先在该目录的 `web/` 装好依赖。
- 手工检查多个文件时，每个路径必须是单独的参数。zsh 不拆分变量，`oxlint $FILES` 会把整串当成一个不存在的路径，工具提示 `No files found`、`excluded by ignore rules`，带 `--no-error-on-unmatched-pattern` 或 `--allow-empty-input` 时还会直接成功，实际一个文件都没查。写成 `${=FILES}`，或在 `web/` 用 `git diff --name-only --relative --diff-filter=d HEAD -- '*.ts' '*.vue' | xargs pnpm exec oxlint`。不要用 `-c` 指向主工作区的配置，那样 `.claude` 忽略规则才会真的排除这些文件。
- 禁止 `console.log`（只允许 `console.warn`、`console.error`），业务日志不输出到控制台。
- 改了 `web/internal/lint-configs/eslint-config/src` 后在该目录运行 `pnpm exec tsdown` 重建 `dist`，否则新规则不生效；再用一个临时违规文件确认规则确实报错。

## 18. 运行与验证

以下命令在 `web/` 执行，优先本地开发循环：

- 开发：`pnpm dev:antd-vogo`。
- 主应用代码：`pnpm -F @vben/web-antd-vogo run typecheck`；跨工作区类型变化用 `pnpm check:type`。
- 行为回归：`pnpm exec vitest run --dom <相关测试文件>`；影响共享包或需要全量回归时用 `pnpm test:unit`。
- 构建验证按需用 `pnpm build:antd-vogo`。`pnpm build:vogo`、`pnpm package:vogo` 只用于明确要求的整套发布构建与打包。
- UI 调整后用浏览器或截图验证关键页面。
- 部署要求（2026-12-21 定）：浏览器必须用 `https://` 打开后台，`localhost`、`127.0.0.1` 除外。浏览器只看地址栏的地址：nginx 对外用 HTTPS、转发给 Server 用 HTTP 不受影响。用 `http://` 打开时 `crypto.subtle`（分片上传和会员积分调整要算 SHA-256）和 `crypto.randomUUID`（请求编号）都不可用，启动时由 `utils/secure-context.ts` 常驻提示。不为 HTTP 访问做回退，直接用 `crypto.randomUUID()`。

## 19. 新增页面检查清单

1. 后端接口、权限码、菜单和按钮行已按[后端开发规范](backend.md)第 17 节完成。
2. `src/api/<领域>/<资源>.ts`：命名空间类型 + `xxxApi` 函数。
3. `src/views/<领域>/<页面>/index.vue`：照第 4 节；`edit.vue`：照第 5 节。
4. `src/router/routes/modules/<领域>.ts`：路由镜像，name 与后端菜单、`defineOptions` 一致。
5. 语言包：`navigation.json` 的页面标题和模块语言包，每种语言都写。
6. 列表筛选：后端 `listfilter/catalog.json` 加了资源后，前端 `completeListFilterFields` 用同一个资源名（代码生成的模块由生成器追加）。
7. 检查独立业务字段是否分列、列宽是否合适，验证隐藏字段、长文本和导出结果。
8. 核对新增和编辑的容器、字段权限、保存中状态、校验定位及窄屏滚动。
9. 运行 `views/__tests__`、类型检查，浏览器验证页面。

## 20. 禁止清单

- 禁止直接用 axios 或 `fetch`，统一用 `requestClient`（流式接口除外，见第 3 节）。
- 禁止引入 Ant Design Vue 以外的 UI 库；禁止业务页用 Vben 的 vxe 表格、表单、弹窗 hooks。
- 禁止在模板和脚本里写死中文、中文标点；禁止前端再翻译后端返回的文字或编码；禁止按提示文字判断错误分支。
- 禁止 `dayjs()` 取当前时间、`toLocaleString` 显示时间；禁止原样显示后端时间字符串。
- 禁止 `id: number`；禁止状态开关调编辑接口。
- 禁止直接 `window.open`；禁止 `console.log`。
- 禁止只在前端隐藏代替后端权限校验。
