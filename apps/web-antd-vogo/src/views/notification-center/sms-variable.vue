<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteSmsVariableApi,
  getSmsVariableListApi,
  saveSmsVariableApi,
  setSmsVariableStatusApi,
  type SmsApi,
} from '#/api/notification-center/sms';
import BusinessDataView from '#/components/business-data-view.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import {
  buildListFilterParams,
  type ListFilterField,
  type ListFilterValues,
  resetListFilters,
} from '#/utils/list-filters';

defineOptions({ name: 'SmsVariable' });
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('smsVariable', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'status',
    label: $t('listFilter.status'),
    kind: 'select',
    options: [
      { label: $t('listFilter.enabled'), value: 1 },
      { label: $t('listFilter.disabled'), value: 2 },
    ],
  },
  { key: 'example', label: $t('operations.sms.example') },
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const rows = ref<SmsApi.VariableItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const search = reactive({ keyword: '', status: undefined as number | undefined });
const form = reactive({
  code: '',
  example: '',
  id: undefined as string | undefined,
  name: '',
  remark: '',
  status: 1,
});
const columns = computed(() => [
  { dataIndex: 'code', title: $t('operations.common.code'), width: 180 },
  { dataIndex: 'name', title: $t('operations.sms.variableName'), width: 200 },
  { dataIndex: 'example', title: $t('operations.sms.example'), width: 260 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 100 },
  ...createAuditColumns(),
  { key: 'action', title: $t('operations.common.actions'), width: 160 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<SmsApi.VariableItem>({
  deleteRequest: deleteSmsVariableApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setSmsVariableStatusApi(ids, enabled ? 1 : 2),
});
async function loadData() {
  loading.value = true;
  try {
    const data = await getSmsVariableListApi({
      ...buildListFilterParams(extraFilters),
      ...search,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    rows.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}
function edit(record?: SmsApi.VariableItem) {
  Object.assign(
    form,
    record
      ? { ...record }
      : { code: '', example: '', id: undefined, name: '', remark: '', status: 1 },
  );
  open.value = true;
}
async function save() {
  if (!form.code.trim() || !form.name.trim()) {
    message.warning($t('operations.common.completeRequired'));
    return;
  }
  saving.value = true;
  try {
    await saveSmsVariableApi(form);
    message.success($t('operations.common.operationSuccess'));
    open.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}
async function toggle(record: SmsApi.VariableItem, checked: boolean) {
  await setSmsVariableStatusApi([record.id], checked ? 1 : 2);
  await loadData();
}
function remove(record: SmsApi.VariableItem) {
  Modal.confirm({
    title: $t('operations.common.confirm'),
    content: $t('operations.sms.deleteVariableConfirm', { name: record.name }),
    async onOk() {
      await deleteSmsVariableApi([record.id]);
      await loadData();
    },
  });
}
onMounted(loadData);

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}
const initialListSearch = { ...search };
function handleListSearch() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}
function handleListReset() {
  resetListFilters(extraFilters);
  Object.assign(search, initialListSearch);
  handleListSearch();
}

useFieldAccess('sms:variable');
</script>

<template>
  <BusinessDataView
    :title="$t('operations.sms.variableTitle')"
    resource="sms:variable"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <div v-access:code="'sms:variable:list'" class="flex flex-wrap items-center gap-2">
        <a-space>
          <a-input
            @press-enter="handleListSearch"
            v-model:value="search.keyword"
            :placeholder="$t('operations.common.keyword')"
            allow-clear
          />
          <ListMoreFilters
            v-model="extraFilters"
            :fields="completeFilterFields"
            @search="handleListSearch"
          /><a-button @click="handleListSearch"> {{ $t('operations.common.search') }} </a-button><a-button class="ml-2" @click="handleListReset">{{ $t('listFilter.reset') }}</a-button>
        </a-space>
      </div>
    </template>
    <template #actions>
      <div v-access:code="'sms:variable:list'" class="flex flex-wrap items-center gap-2">
        <TableBatchActions
          allow-delete
          allow-status
          delete-access-code="sms:variable:manage"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="sms:variable:manage"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        />
        <a-button v-access:code="'sms:variable:manage'" type="primary" @click="edit()">
          {{ $t('operations.common.add') }}
        </a-button>
      </div>
    </template>
    <div v-access:code="'sms:variable:list'" class="px-5 pb-5">
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        :row-selection="batchRowSelection"
        row-key="id"
        @change="
          (page: any) => {
            pagination.current = page.current || 1;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'sms:variable:manage'"
              :checked="record.status === 1"
              :request="(checked: boolean) => toggle(record, checked)"
            />
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space>
              <a-button
                v-access:code="'sms:variable:manage'"
                size="small"
                type="link"
                @click="edit(record)"
              >
                {{ $t('operations.common.edit') }}
</a-button><a-button
                v-access:code="'sms:variable:manage'"
                danger
                size="small"
                type="link"
                @click="remove(record)"
              >
                {{ $t('operations.common.delete') }}
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
      <a-modal
        v-model:open="open"
        :confirm-loading="saving"
        :title="form.id ? $t('operations.sms.editVariable') : $t('operations.sms.addVariable')"
        @ok="save"
      >
        <a-form :label-col="{ span: 6 }">
          <a-form-item :label="$t('operations.common.code')" required>
            <a-input v-model:value="form.code" />
</a-form-item><a-form-item :label="$t('operations.sms.variableName')" required>
            <a-input v-model:value="form.name" />
</a-form-item><a-form-item :label="$t('operations.sms.example')">
            <a-input v-model:value="form.example" />
</a-form-item><a-form-item :label="$t('operations.common.status')">
            <a-select v-model:value="form.status">
              <a-select-option :value="1">{{ $t('operations.common.enabled') }}</a-select-option><a-select-option :value="2">
                {{ $t('operations.common.disabled') }}
              </a-select-option>
            </a-select>
</a-form-item><a-form-item :label="$t('operations.common.remark')" data-field="remark">
            <a-textarea v-model:value="form.remark" />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
