<!-- vogo:generated -->
<script lang="ts" setup>
import type { {{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

{{if .HasManualOrder}}import {createManualOrderColumn} from '#/utils/manual-order-column';{{end}}
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  delete{{.EntityName}}Api,
  get{{.EntityName}}ListApi,{{if .HasStatus}}
  set{{.EntityName}}StatusApi,{{end}}
} from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import BusinessDataView from '#/components/business-data-view.vue';{{if .HasQuery "dict"}}
import DictSelect from '#/components/dict-select.vue';{{end}}{{if or (.HasQuery "time") (.HasQuery "date")}}
import HistoryRangePicker from '#/components/history-range-picker.vue';{{end}}
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';{{if .HasStatus}}
import TableStatusSwitch from '#/components/table-status-switch.vue';{{end}}
{{if .HasQuery "dictList"}}import { useDictOptions } from '#/composables/use-dict-options';
{{end}}import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import {
  buildListFilterParams,
  resetListFilters,{{if .HasQuery "date"}}
  setFilterCalendarRange,{{end}}{{if .HasQuery "time"}}
  setFilterDateRange,{{end}}
} from '#/utils/list-filters';

import EditModal from './edit.vue';

// 与生成的菜单名一致：标签页缓存（keep-alive）按菜单名找页面组件。
defineOptions({ name: '{{.EntityName}}Management' });

const loading = ref(false);
const dataSource = ref<{{.EntityName}}Api.Item[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = ref<{{.EntityName}}Api.ListParams>({});{{range .QueryFields}}{{if and .Range (or (eq .Kind "time") (eq .Kind "date"))}}
// {{.Col.TsName}} 的区间选择器的值是界面上看到的{{if eq .Kind "date"}}日期{{else}}时间{{end}}，查询时换算成接口的起止参数（见 useListQuery）。
const {{.Col.TsName}}Range = ref<[string, string]>();{{end}}{{if and .List (hasDictType .Col.DictType)}}
const {{.Col.TsName}}DictOptions = useDictOptions(() => '{{dictTypeName .Col.DictType}}');{{end}}{{end}}{{if .HasQuery "bool"}}
const booleanOptions = computed(() => [
  { label: $t('listFilter.options.boolean.true'), value: true },
  { label: $t('listFilter.options.boolean.false'), value: false },
]);{{end}}
// 「更多筛选」：创建时间区间，加上后端 listfilter/catalog.json 里 {{.Resource}} 一项的字段（ID、创建人、修改人、修改时间）。
const extraFilters = reactive<ListFilterValues>({});
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'createdFrom', toKey: 'createdTo', label: $t('listFilter.createdRange'), kind: 'date-range' },
]);
const completeFilterFields = computed(() => completeListFilterFields('{{.Resource}}', extraFilterFields.value));
// 回收站列表显示的列，与后端回收站资源的 Fields 一致（值按列名返回）。
const deletedFields = computed(() => [{{range .RecycleList}}
  { key: '{{.Name}}', title: $t('{{webFieldKey $ .}}') },{{end}}
]);
const editOpen = ref(false);
const editRecordId = ref<null | string>(null);

const columns = computed(() => [{{range $index, $column := .ListColumns}}{{if eq .Name "sort"}}
 createManualOrderColumn(),{{else}}
  { {{if eq $index 0}}fixed: 'left' as const, {{end}}dataIndex: '{{.TsName}}', title: $t('{{webFieldKey $ .}}'), width: {{listColumnWidth .}}{{if or (eq .Align "center") (eq .Align "right")}}, align: '{{.Align}}' as const{{end}} },{{end}}{{end}}
  ...createAuditColumns(),
  createActionColumn(2),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,{{if .HasStatus}}
  handleBatchStatus,{{end}}
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<{{.EntityName}}Api.Item>({
  deleteRequest: delete{{.EntityName}}Api,
  onSuccess: loadData,{{if .HasStatus}}
  statusRequest: (ids, enabled) => set{{.EntityName}}StatusApi(ids, enabled ? {{.Status.On}} : {{.Status.Off}}),{{end}}
});

const { applied, sorting,refresh, search: handleSearch } = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => {
{{if or (.HasQuery "time") (.HasQuery "date")}}    // 时间区间按界面时区转成 RFC 3339，日期区间是 YYYY-MM-DD；终点都不包含（时间加一秒、日期加一天）。
    const ranges: ListFilterValues = {};{{range .QueryFields}}{{if and .Range (eq .Kind "time")}}
    setFilterDateRange(ranges, '{{.FromParam}}', '{{.ToParam}}', {{.Col.TsName}}Range.value);{{else if and .Range (eq .Kind "date")}}
    setFilterCalendarRange(ranges, '{{.FromParam}}', '{{.ToParam}}', {{.Col.TsName}}Range.value);{{end}}{{end}}
{{end}}    return {
      ...searchForm.value,{{if or (.HasQuery "time") (.HasQuery "date")}}
      ...ranges,{{end}}
      ...buildListFilterParams(extraFilters),
    };
  },
  load: loadData,
  pagination,
});

async function loadData() {
  const request=sorting.start();
  loading.value = true;
  try {
    const res = await get{{.EntityName}}ListApi({
      ...applied.value, ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    if(!request.accept()) return;
    dataSource.value = res.items;
    pagination.total = res.total;
  } finally {
    if(request.finish())loading.value = false;
  }
}

function handleTableChange(pag: { current?: number; pageSize?: number }) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

function handleDataViewChange() {
 sorting.reset(true);
  pagination.current = 1;
  void refresh();
}

function handleReset() {
 sorting.reset();
  searchForm.value = {};{{range .QueryFields}}{{if and .Range (or (eq .Kind "time") (eq .Kind "date"))}}
  {{.Col.TsName}}Range.value = undefined;{{end}}{{end}}
  resetListFilters(extraFilters);
  handleSearch();
}

function handleAdd() {
  editRecordId.value = null;
  editOpen.value = true;
}

// 编辑弹窗按 id 取完整数据，不用列表行：列表行只有进列表的字段。
function handleEdit(record: {{.EntityName}}Api.Item) {
  editRecordId.value = record.id;
  editOpen.value = true;
}

function handleDelete(record: {{.EntityName}}Api.Item) {
  Modal.confirm({
    title: $t('ui.actionMessage.deleteConfirm', [$t('{{webTitleKey .}}')]),
    async onOk() {
      await delete{{.EntityName}}Api([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('ui.actionMessage.deleteSuccess', [$t('{{webTitleKey .}}')]));
      await loadData();
    },
  });
}
{{if .HasStatus}}
async function handleStatusChange(record: {{.EntityName}}Api.Item, checked: boolean) {
  const status = checked ? {{.Status.On}} : {{.Status.Off}};
  await set{{.EntityName}}StatusApi([record.id], status);
  record.status = status;
  message.success($t('ui.actionMessage.operationSuccess'));
}
{{end}}
onMounted(loadData);

// 字段权限：搜索项、表格列和编辑弹窗按角色对这个资源的字段设置隐藏或只读。
useFieldAccess('{{.Resource}}');
</script>

<template>
  <BusinessDataView
    :title="$t('{{webTitleKey .}}')"
    resource="{{.Resource}}"
    :fields="deletedFields"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">{{range .QueryFields}}
        <a-form-item :label="$t('{{webFieldKey $ .Col}}')" data-field="{{.Col.TsName}}" data-field-query>{{if and .Range (eq .Kind "number")}}
          <a-input-number v-model:value="searchForm.{{.FromParam}}" :placeholder="$t('listFilter.minimum')"{{if eq .TsType "string"}} string-mode{{end}} />
          <span class="mx-1">–</span>
          <a-input-number v-model:value="searchForm.{{.ToParam}}" :placeholder="$t('listFilter.maximum')"{{if eq .TsType "string"}} string-mode{{end}} />{{else if .Range}}
          <HistoryRangePicker v-model:value="{{.Col.TsName}}Range"{{if eq .Kind "date"}} :show-time="false" value-format="YYYY-MM-DD"{{end}} />{{else if and .List (hasDictType .Col.DictType)}}
          <a-select
            v-model:value="searchForm.{{.Param}}"
            mode="multiple"
            allow-clear
            :max-tag-count="2"
            :options="{{.Col.TsName}}DictOptions.map((item) => ({ label: item.label, value: {{if and (eq .Kind "number") (ne .Col.GoType "int64")}}Number(item.value){{else}}item.value{{end}} }))"
            :placeholder="$t('listFilter.all')"
            style="min-width: 180px"
          />{{else if .List}}
          <a-select
            v-model:value="searchForm.{{.Param}}"
            mode="tags"
            allow-clear
            :max-tag-count="2"
            :open="false"
            :token-separators="[',']"
            :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .Col}}')])"
            style="min-width: 180px"
          />{{else if and (hasDictType .Col.DictType) (ne .Kind "bool")}}
          <DictSelect v-model:value="searchForm.{{.Param}}" allow-clear type="{{dictTypeName .Col.DictType}}"{{if eq .TsType "number"}} value-type="number"{{end}} :placeholder="$t('listFilter.all')" style="width: 150px" />{{else if eq .Kind "bool"}}
          <a-select v-model:value="searchForm.{{.Param}}" allow-clear :options="booleanOptions" :placeholder="$t('listFilter.all')" style="width: 120px" />{{else if eq .Kind "number"}}
          <a-input-number v-model:value="searchForm.{{.Param}}"{{if eq .TsType "string"}} string-mode{{end}} :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .Col}}')])" />{{else}}
          <a-input v-model:value="searchForm.{{.Param}}" allow-clear :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .Col}}')])" />{{end}}
        </a-form-item>{{end}}
        <a-form-item>
          <ListMoreFilters :model-value="extraFilters" :fields="completeFilterFields" @search="handleSearch" />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <ListCreateButton v-access:code="'{{.Resource}}:add'" @click="handleAdd">{{vueText "common.create"}}</ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete{{if .HasStatus}}
        allow-status{{end}}
        delete-access-code="{{.Resource}}:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"{{if .HasStatus}}
        status-access-code="{{.Resource}}:edit"{{end}}
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"{{if .HasStatus}}
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"{{end}}
      />
    </template>
    <a-table :sorting="sorting" sort-resource="{{.Resource}}"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{ ...pagination, showSizeChanger: true }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">{{if .HasStatus}}
        <template v-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'{{.Resource}}:edit'"
            :checked="record.status === {{.Status.On}}"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>{{end}}
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            { key: 'edit', access: '{{.Resource}}:edit', label: $t('common.edit'), run: () => handleEdit(record) },
            { key: 'delete', access: '{{.Resource}}:delete', label: $t('common.delete'), danger: true, run: () => handleDelete(record) },
          ]"
        />
      </template>
    </a-table>
    <EditModal v-model:open="editOpen" :record-id="editRecordId" @success="loadData" />
  </BusinessDataView>
</template>
