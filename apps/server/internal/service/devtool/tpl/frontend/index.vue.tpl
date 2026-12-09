<!-- vogo:generated -->
<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type {{.EntityName}}Api,
  delete{{.EntityName}}Api,
  get{{.EntityName}}ListApi,{{if .HasStatus}}
  set{{.EntityName}}StatusApi,{{end}}
} from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';{{if .HasStatus}}
import TableStatusSwitch from '#/components/table-status-switch.vue';{{end}}
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

import EditModal from './edit.vue';

// 与生成的菜单名一致：标签页缓存（keep-alive）按菜单名找页面组件。
defineOptions({ name: '{{.EntityName}}Management' });

const loading = ref(false);
const dataSource = ref<{{.EntityName}}Api.Item[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = ref<{{.EntityName}}Api.ListParams>({});
const editOpen = ref(false);
const editRecordId = ref<null | string>(null);

const columns = computed(() => [{{range .ListColumns}}
  { dataIndex: '{{.TsName}}', title: $t('{{webFieldKey $ .}}'), width: {{listColumnWidth .Width}}{{if or (eq .Align "center") (eq .Align "right")}}, align: '{{.Align}}' as const{{end}} },{{end}}
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('common.actions'), width: 150 },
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

async function loadData() {
  loading.value = true;
  try {
    const res = await get{{.EntityName}}ListApi({
      ...searchForm.value,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    dataSource.value = res.items;
    pagination.total = res.total;
  } finally {
    loading.value = false;
  }
}

function handleTableChange(pag: { current?: number; pageSize?: number }) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

// 查询、重置和切换数据视图都回到第 1 页并清空勾选：勾选的行可能已不在新的结果里。
function handleSearch() {
  clearBatchSelection();
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.value = {};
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
</script>

<template>
  <BusinessDataView :title="$t('{{webTitleKey .}}')" @change="handleSearch">
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">{{range .QueryColumns}}{{if eq .FormMode "Input"}}
        <a-form-item :label="$t('{{webFieldKey $ .}}')">
          <a-input v-model:value="searchForm.{{.TsName}}" allow-clear :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .}}')])" />
        </a-form-item>{{else if eq .FormMode "InputNumber"}}
        <a-form-item :label="$t('{{webFieldKey $ .}}')">
          <a-input-number v-model:value="searchForm.{{.TsName}}" :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .}}')])" />
        </a-form-item>{{else if isSelectFormMode .FormMode}}
        <a-form-item :label="$t('{{webFieldKey $ .}}')">
          <a-select v-model:value="searchForm.{{.TsName}}" allow-clear :placeholder="$t('ui.formRules.selectRequired', [$t('{{webFieldKey $ .}}')])" style="width: 150px">
          </a-select>
        </a-form-item>{{else if eq .FormMode "TimeRange"}}
        <a-form-item :label="$t('{{webFieldKey $ .}}')">
          <a-range-picker v-model:value="searchForm.{{.TsName}}" show-time />
        </a-form-item>{{else if eq .FormMode "DateRange"}}
        <a-form-item :label="$t('{{webFieldKey $ .}}')">
          <a-range-picker v-model:value="searchForm.{{.TsName}}" />
        </a-form-item>{{else if eq .FormMode "Date"}}
        <a-form-item :label="$t('{{webFieldKey $ .}}')">
          <a-date-picker v-model:value="searchForm.{{.TsName}}" />
        </a-form-item>{{else if eq .FormMode "Time"}}
        <a-form-item :label="$t('{{webFieldKey $ .}}')">
          <a-date-picker v-model:value="searchForm.{{.TsName}}" show-time />
        </a-form-item>{{else}}
        <a-form-item :label="$t('{{webFieldKey $ .}}')">
          <a-input v-model:value="searchForm.{{.TsName}}" allow-clear :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .}}')])" />
        </a-form-item>{{end}}{{end}}
        <a-form-item>
          <a-button type="primary" @click="handleSearch">{{vueText "common.query"}}</a-button>
          <a-button class="ml-2" @click="handleReset">{{vueText "common.reset"}}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <TableBatchActions
        allow-delete{{if .HasStatus}}
        allow-status{{end}}
        delete-access-code="{{.ModulePath}}:{{.ShortTable}}:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"{{if .HasStatus}}
        status-access-code="{{.ModulePath}}:{{.ShortTable}}:edit"{{end}}
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"{{if .HasStatus}}
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"{{end}}
      />
      <a-button v-access:code="'{{.ModulePath}}:{{.ShortTable}}:add'" type="primary" @click="handleAdd">{{vueText "common.create"}}</a-button>
    </template>
    <a-table
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{ current: pagination.current, pageSize: pagination.pageSize, total: pagination.total, showSizeChanger: true }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">{{if .HasStatus}}
        <template v-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'{{.ModulePath}}:{{.ShortTable}}:edit'"
            :checked="record.status === {{.Status.On}}"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>{{end}}
        <template v-if="column.key === 'action'">
          <a-button v-access:code="'{{.ModulePath}}:{{.ShortTable}}:edit'" type="link" size="small" @click="handleEdit(record)">{{vueText "common.edit"}}</a-button>
          <a-button v-access:code="'{{.ModulePath}}:{{.ShortTable}}:delete'" type="link" size="small" danger @click="handleDelete(record)">{{vueText "common.delete"}}</a-button>
        </template>
      </template>
    </a-table>
    <EditModal v-model:open="editOpen" :record-id="editRecordId" @success="loadData" />
  </BusinessDataView>
</template>
