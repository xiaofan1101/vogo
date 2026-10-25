<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type AppConfigApi,
  deleteAppConfigApi,
  editAppConfigApi,
  getAppConfigListApi,
  setAppConfigStatusApi,
} from '#/api/system/app-config';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

import { formatJsonConfigValue, validateJsonConfigValue } from './json-value';

defineOptions({ name: 'AppConfigTable' });

withDefaults(defineProps<Props>(), {
  title: $t('system.texts.applicationConfiguration'),
});

interface Props {
  title?: string;
}

const loading = ref(false);
const saveLoading = ref(false);
const editOpen = ref(false);
const jsonError = ref('');
const dataSource = ref<AppConfigApi.Item[]>([]);
const editForm = reactive<AppConfigApi.EditParams>({
  configKey: '',
  configValue: '',
  remark: '',
  sort: 0,
  status: 1,
  valueType: 'string',
});
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  configKey: '',
});

const columns = computed(() => [
  { dataIndex: 'configKey', title: $t('system.texts.configurationKey'), width: 260 },
  {
    dataIndex: 'configValue',
    title: $t('system.texts.configurationValue'),
    ellipsis: true,
    width: 320,
  },
  { dataIndex: 'valueType', title: $t('system.texts.type'), width: 100 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 100 },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 160 },
]);

const valueTypeOptions = computed(() => [
  { label: $t('system.texts.string'), value: 'string' },
  { label: $t('system.texts.number'), value: 'number' },
  { label: $t('system.texts.boolean'), value: 'boolean' },
  { label: 'JSON', value: 'json' },
  { label: $t('system.texts.text'), value: 'text' },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<AppConfigApi.Item>({
  deleteRequest: deleteAppConfigApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setAppConfigStatusApi(ids, enabled ? 1 : 2),
});

async function loadData() {
  loading.value = true;
  try {
    const data = await getAppConfigListApi({
      configKey: searchForm.configKey || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

async function handleStatusChange(record: AppConfigApi.Item, checked: boolean) {
  await setAppConfigStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('system.texts.operationSuccessful'));
}

function resetEditForm(record?: AppConfigApi.Item) {
  jsonError.value = '';
  editForm.id = record?.id;
  editForm.configKey = record?.configKey ?? '';
  editForm.configValue = record?.configValue ?? '';
  editForm.valueType = record?.valueType ?? 'string';
  editForm.status = record?.status ?? 1;
  editForm.sort = record?.sort ?? 0;
  editForm.remark = record?.remark ?? '';
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.configKey = '';
  pagination.current = 1;
  loadData();
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleAdd() {
  resetEditForm();
  editOpen.value = true;
}

function handleEdit(record: AppConfigApi.Item) {
  resetEditForm(record);
  editOpen.value = true;
}

async function handleSave() {
  if (editForm.valueType === 'json') {
    const error = validateJsonConfigValue(editForm.configValue);
    if (error) {
      jsonError.value = error;
      message.error(error);
      return;
    }
  }

  saveLoading.value = true;
  try {
    await editAppConfigApi(editForm);
    message.success($t('system.texts.savedSuccessfully'));
    editOpen.value = false;
    await loadData();
  } finally {
    saveLoading.value = false;
  }
}

function clearJsonError() {
  jsonError.value = '';
}

function handleFormatJson() {
  const error = validateJsonConfigValue(editForm.configValue);
  if (error) {
    jsonError.value = error;
    return;
  }

  editForm.configValue = formatJsonConfigValue(editForm.configValue);
  jsonError.value = '';
  message.success($t('system.texts.jsonFormattedSuccessfully'));
}

function handleDelete(record: AppConfigApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteConfigurationArg0', { arg0: record.configKey }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteAppConfigApi([record.id]);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

onMounted(() => {
  loadData();
});
useFieldAccess('system:app-config');
</script>

<template>
  <BusinessDataView
    :title="title"
    resource="system:app-config"
    @restored="loadData"
    @change="clearBatchSelection"
  >
    <template #search>
      <a-form layout="inline">
        <a-form-item :label="$t('system.texts.configurationKey')">
          <a-input
            v-model:value="searchForm.configKey"
            allow-clear
            :placeholder="$t('system.texts.enterAConfigurationKey')"
          />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">{{ $t('system.texts.search2') }}</a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="system:app-config:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="system:app-config:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
      <a-button type="primary" @click="handleAdd">
        {{ $t('system.texts.addConfiguration') }}
      </a-button>
    </template>
    <div class="px-5 pb-5">
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
          showTotal: (total: number) => $t('system.texts.arg0Items', { arg0: total }),
        }"
        :row-selection="batchRowSelection"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'system:app-config:edit'"
              :checked="record.status === 1"
              :request="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleEdit(record)">
              {{ $t('system.texts.edit') }}
            </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              {{ $t('system.texts.delete') }}
            </a-button>
          </template>
        </template>
      </a-table>

      <a-modal
        v-model:open="editOpen"
        :confirm-loading="saveLoading"
        :title="
          editForm.id ? $t('system.texts.editConfiguration') : $t('system.texts.addConfiguration')
        "
        width="720px"
        @ok="handleSave"
      >
        <a-form :label-col="{ span: 5 }" :model="editForm">
          <a-form-item :label="$t('system.texts.configurationKey')" required data-field="configKey">
            <a-input
              v-model:value="editForm.configKey"
              :placeholder="$t('system.texts.enterAConfigurationKey')"
            />
          </a-form-item>
          <a-form-item :label="$t('system.texts.valueType')" data-field="valueType">
            <a-select
              v-model:value="editForm.valueType"
              :options="valueTypeOptions"
              @change="clearJsonError"
            />
          </a-form-item>
          <a-form-item
            :help="jsonError || undefined"
            :label="$t('system.texts.configurationValue')"
            :validate-status="jsonError ? 'error' : undefined"
            data-field="configValue"
          >
            <div v-if="editForm.valueType === 'json'" class="mb-2 flex justify-end">
              <a-button size="small" @click="handleFormatJson">
                {{ $t('system.texts.formatJson') }}
              </a-button>
            </div>
            <a-textarea
              v-model:value="editForm.configValue"
              :class="{ 'font-mono': editForm.valueType === 'json' }"
              :placeholder="$t('system.texts.enterAConfigurationValue')"
              :rows="editForm.valueType === 'json' ? 10 : 4"
              @update:value="clearJsonError"
            />
          </a-form-item>
          <a-form-item :label="$t('system.texts.sortOrder')" data-field="sort">
            <a-input-number v-model:value="editForm.sort" :min="0" class="w-full" />
          </a-form-item>
          <a-form-item :label="$t('system.texts.status')" data-field="status">
            <a-select v-model:value="editForm.status">
              <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
              <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('system.texts.remarks')" data-field="remark">
            <a-textarea
              v-model:value="editForm.remark"
              :rows="3"
              :placeholder="$t('system.texts.enterRemarks')"
            />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
