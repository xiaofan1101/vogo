<!-- vogo:generated -->
<script lang="ts" setup>
import type { {{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

{{if .HasCell "Icon"}}
import { IconifyIcon } from '@vben/icons';{{end}}

import { message, Modal } from 'ant-design-vue';

import {
  delete{{.EntityName}}Api,
  get{{.EntityName}}ListApi,{{if .HasStatus}}
  set{{.EntityName}}StatusApi,{{end}}
} from '#/api/{{.ModulePath}}/{{.ShortTable}}';
{{if .HasListAttachment}}import AttachmentCell from '#/components/attachment-cell.vue';
{{end}}import BusinessDataView from '#/components/business-data-view.vue';{{if .HasSearch "Color"}}
import ColorInput from '#/components/color-input.vue';{{end}}{{if .HasQuery "dict"}}
import DictSelect from '#/components/dict-select.vue';{{end}}{{if .HasDictCell}}
import DictTag from '#/components/dict-tag.vue';{{end}}{{if .HasSearch "Icon"}}
import FormIconPicker from '#/components/form-icon-picker.vue';{{end}}{{if or (.HasQuery "time") (.HasQuery "date")}}
import HistoryRangePicker from '#/components/history-range-picker.vue';{{end}}
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';{{if .HasSearch "PidTreeSelect"}}
import ParentTreeSelect from '#/components/parent-tree-select.vue';{{end}}{{if .HasSearch "Cascader"}}
import ReferenceCascader from '#/components/reference-cascader.vue';{{end}}{{if .HasSearch "TreeSelect" "Reference" "ReferenceMultiple"}}
import ReferenceSelect from '#/components/reference-select.vue';{{end}}
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';{{if .HasStatus}}
import TableStatusSwitch from '#/components/table-status-switch.vue';{{end}}
{{if .HasQuery "dictList"}}import { useDictOptions } from '#/composables/use-dict-options';
{{end}}import { useFieldAccess } from '#/composables/use-field-access';{{if .IsTree}}
import { useGeneratedTree } from '#/composables/use-generated-tree';{{end}}{{if .HasExport}}
import { useListExport } from '#/composables/use-list-export';{{end}}
import { useListQuery } from '#/composables/use-list-query';{{if .HasCell "TreeSelect" "Cascader" "Reference" "ReferenceMultiple"}}
import { useReferenceLabels } from '#/composables/use-reference-labels';{{end}}
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';{{if .HasCell "DateTime"}}
import { renderDateTimeCell } from '#/utils/date-time-cell';{{end}}{{if .HasCell "InputDecimal"}}
import { decimalText } from '#/utils/generated-form';{{end}}
import {
  buildListFilterParams,
  resetListFilters,{{if .HasQuery "date"}}
  setFilterCalendarRange,{{end}}{{if .HasQuery "time"}}
  setFilterDateRange,{{end}}
} from '#/utils/list-filters';{{if .HasManualOrder}}
import { createManualOrderColumn } from '#/utils/manual-order-column';{{end}}

import EditModal from './edit.vue';

// 与生成的菜单名一致：标签页缓存（keep-alive）按菜单名找页面组件。
defineOptions({ name: '{{.EntityName}}Management' });

const loading = ref(false);
{{if .HasExport}}const { listExport, setListExport } = useListExport();
{{end}}{{if .IsTree}}const tree = useGeneratedTree<{{.EntityName}}Api.Item>((params) => get{{.EntityName}}ListApi({ ...sorting.params, ...params }));
const dataSource = tree.rows;
{{else}}const dataSource = ref<{{.EntityName}}Api.Item[]>([]);
{{end}}const pagination = reactive({ current: 1, pageSize: {{if .IsTree}}100{{else}}10{{end}}, total: 0 });{{range .ListColumns}}{{if .ReferenceCell}}
const {{.TsName}}Labels = useReferenceLabels('{{.RefTable}}', () => {{if $.IsTree}}tree.flatRows{{else}}dataSource{{end}}.value.map((row) => row.{{.TsName}}){{if eq .FormMode "Cascader"}}, true{{end}});{{end}}{{end}}
const searchForm = ref<{{.EntityName}}Api.ListParams>({});{{range .QueryFields}}{{if and .Range (or (eq .Kind "time") (eq .Kind "date"))}}
// {{.Col.TsName}} 的区间选择器的值是界面上看到的{{if eq .Kind "date"}}日期{{else}}时间{{end}}，查询时换算成接口的起止参数（见 useListQuery）。
const {{.Col.TsName}}Range = ref<[string, string]>();{{end}}{{if and .List .Col.DictType}}
const {{.Col.TsName}}DictOptions = useDictOptions(() => '{{.Col.DictType}}');{{end}}{{end}}{{if .HasQuery "bool"}}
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

const columns = computed(() => [{{if and .IsTree (not .TreeTitle.IsList)}}
  ...(canView('{{.TreeTitle.TsName}}') && dataSource.value.some((row) => row.treePath) ? [{dataIndex:'{{.TreeTitle.TsName}}',title:$t('{{webFieldKey . .TreeTitle}}'),width:240}] : []),{{end}}{{range $index, $column := .ListColumns}}
  {
    {{if eq .Name "sort"}}...createManualOrderColumn(),{{else}}dataIndex: '{{.TsName}}', title: $t('{{webFieldKey $ .}}'),{{end}} width: {{listColumnWidth .}},{{if .WebFixed $index}}
    fixed: '{{.WebFixed $index}}' as const,{{end}}{{if .WebAlign}}
    align: '{{.WebAlign}}' as const,{{end}}{{if eq .FormMode "DateTime"}}
    customRender: renderDateTimeCell,{{end}}
  },{{end}}
  ...createAuditColumns(),
  createActionColumn({{if .IsTree}}3{{else}}2{{end}}),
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
    const params = {
      ...applied.value, ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const res = await get{{.EntityName}}ListApi(params);
    if (!request.accept()) return;{{if .IsTree}}
    const searching = Object.values(applied.value).some((value) => value !== undefined && value !== null && value !== '' && value !== '{}' && (!Array.isArray(value) || value.length > 0));
    tree.reset(res.items, searching);{{else}}
    dataSource.value = res.items;{{end}}
    pagination.total = res.total;{{if .HasExport}}
    setListExport('{{.ExportTaskType}}', params, {{if .IsTree}}{ total: res.total, totalCapped: !searching }{{else}}res{{end}});{{end}}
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
{{if and .IsTree (not .TreeTitle.IsList)}}const { canView } = {{end}}useFieldAccess('{{.Resource}}');
</script>

<template>
  <BusinessDataView
    :title="$t('{{webTitleKey .}}')"
    resource="{{.Resource}}"
    :fields="deletedFields"{{if .HasExport}}
    :list-export="listExport"{{end}}
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">{{range .QueryFields}}
        <a-form-item :label="$t('{{webFieldKey $ .Col}}')" data-field="{{.Col.TsName}}" data-field-query>{{if and .Range (eq .Kind "number")}}
          <a-input-number v-model:value="searchForm.{{.FromParam}}" :placeholder="$t('listFilter.minimum')"{{if eq .Col.Name "sort"}}{{.Col.NumberBounds}}{{end}}{{if eq .TsType "string"}} string-mode{{end}} />
          <span class="mx-1">–</span>
          <a-input-number v-model:value="searchForm.{{.ToParam}}" :placeholder="$t('listFilter.maximum')"{{if eq .Col.Name "sort"}}{{.Col.NumberBounds}}{{end}}{{if eq .TsType "string"}} string-mode{{end}} />{{else if .Range}}
          <HistoryRangePicker v-model:value="{{.Col.TsName}}Range"{{if eq .Kind "date"}} :show-time="false" value-format="YYYY-MM-DD"{{end}} />{{else if or (eq .Col.FormMode "Reference") (eq .Col.FormMode "ReferenceMultiple") (eq .Col.FormMode "TreeSelect")}}
          <ReferenceSelect v-model:value="searchForm.{{.Param}}" table="{{.Col.RefTable}}"{{if .List}} mode="multiple"{{end}}{{if eq .Col.FormMode "TreeSelect"}} tree{{end}} :placeholder="$t('listFilter.all')" style="min-width: 180px" />{{else if eq .Col.FormMode "Cascader"}}
          <ReferenceCascader v-model:value="searchForm.{{.Param}}" table="{{.Col.RefTable}}" :placeholder="$t('listFilter.all')" style="min-width: 180px" />{{else if eq .Col.FormMode "PidTreeSelect"}}
          <ParentTreeSelect v-model:value="searchForm.{{.Param}}" :load="get{{$.EntityName}}ListApi" title-key="{{$.TreeTitle.TsName}}" :placeholder="$t('listFilter.all')" style="min-width: 180px" />{{else if eq .Col.FormMode "Icon"}}
          <FormIconPicker v-model="searchForm.{{.Param}}" />{{else if eq .Col.FormMode "Color"}}
          <ColorInput v-model:value="searchForm.{{.Param}}" />{{else if and (eq .Col.FormMode "Switch") (eq .Kind "number")}}
          <a-select v-model:value="searchForm.{{.Param}}" allow-clear :options="[{ label: $t('common.enabled'), value: {{switchOn .Col}} }, { label: $t('common.disabled'), value: {{switchOff .Col}} }]" :placeholder="$t('listFilter.all')" style="width: 120px" />{{else if and .List .Col.DictType}}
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
          />{{else if and .Col.DictType (ne .Kind "bool")}}
          <DictSelect v-model:value="searchForm.{{.Param}}" allow-clear type="{{.Col.DictType}}"{{if eq .TsType "number"}} value-type="number"{{end}} :placeholder="$t('listFilter.all')" style="width: 150px" />{{else if eq .Kind "bool"}}
          <a-select v-model:value="searchForm.{{.Param}}" allow-clear :options="booleanOptions" :placeholder="$t('listFilter.all')" style="width: 120px" />{{else if eq .Kind "number"}}
          <a-input-number v-model:value="searchForm.{{.Param}}"{{if eq .Col.Name "sort"}}{{.Col.NumberBounds}}{{end}}{{if eq .TsType "string"}} string-mode{{end}} :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .Col}}')])" />{{else}}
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
      :columns="columns"{{if not .HasExport}}
      disable-export{{end}}{{if .IsTree}}
      children-column-name="__children"
      :expanded-row-keys="tree.expanded.value"
      @expand="tree.expand"{{end}}
      :data-source="dataSource"
      :loading="loading"
      :pagination="{ ...pagination, showSizeChanger: true }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">{{if and .IsTree (not .TreeTitle.IsList)}}
        <span v-if="column.dataIndex === '{{.TreeTitle.TsName}}'" v-text="record.treePath"></span>{{end}}{{range .ListColumns}}{{if and (eq .Name "status") $.HasStatus}}{{else if and $.IsTree (eq .Name $.TreeTitle.Name)}}
        <template v-if="column.dataIndex === '{{.TsName}}'">
          <span v-text="record.treePath || record.{{.TsName}}"></span>
        </template>{{else if eq .FormMode "PidTreeSelect"}}
        <span v-if="column.dataIndex === '{{.TsName}}'" v-text="record.treeParentName"></span>{{else if eq .FormMode "InputDecimal"}}
        <span v-if="column.dataIndex === '{{.TsName}}'" v-text="decimalText(record.{{.TsName}}, {{.Scale}})"></span>{{else if eq .FormMode "Color"}}
        <span v-if="column.dataIndex === '{{.TsName}}' && record.{{.TsName}}" class="inline-flex items-center gap-2" dir="ltr">
          <span class="size-4 rounded border" :style="{ backgroundColor: record.{{.TsName}} }"></span>
          <span v-text="record.{{.TsName}}"></span>
        </span>{{else if eq .FormMode "Icon"}}
        <IconifyIcon v-if="column.dataIndex === '{{.TsName}}' && record.{{.TsName}}" :icon="record.{{.TsName}}" class="size-5" />{{else if eq .FormMode "Switch"}}
        <a-switch v-if="column.dataIndex === '{{.TsName}}'" :checked="record.{{.TsName}}"{{if switchOn .}} :checked-value="{{switchOn .}}" :un-checked-value="{{switchOff .}}"{{end}} disabled />{{else if eq .FormMode "Rate"}}
        <a-rate v-if="column.dataIndex === '{{.TsName}}'" :value="record.{{.TsName}}" :count="{{.Props.count}}" disabled />{{else if .DictType}}
        <template v-if="column.dataIndex === '{{.TsName}}'">{{if .IsArray}}
          <DictTag v-for="value in record.{{.TsName}}" :key="value" type="{{.DictType}}" :value="value" />{{else}}
          <DictTag type="{{.DictType}}" :value="record.{{.TsName}}" />{{end}}
        </template>{{else if .ReferenceCell}}
        <span v-if="column.dataIndex === '{{.TsName}}'" v-text="{{.TsName}}Labels(record.{{.TsName}})"></span>{{else if .IsAttachment}}
        <AttachmentCell v-if="column.dataIndex === '{{.TsName}}'" kind="{{.UploadKind}}" :name="record.{{.TsName}}Name || ''" :url="record.{{.TsName}}Url"{{if .IsArray}} :count="record.{{.TsName}}?.length"{{end}} />{{end}}{{end}}{{if .IsTree}}
        <a-button v-if="column.key === 'action' && record.__nextPage && tree.expanded.value.includes(record.id)" size="small" type="link" :loading="tree.loading.value.has(record.id)" @click="tree.more(record)">{{vueText "common.more"}}</a-button>{{end}}{{if .HasStatus}}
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
