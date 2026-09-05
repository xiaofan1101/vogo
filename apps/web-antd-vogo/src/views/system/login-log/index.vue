<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  cleanLoginLogApi,
  deleteLoginLogApi,
  getLoginLogListApi,
  type LoginLogApi,
} from '#/api/system/login-log';
import TableBatchActions from '#/components/table-batch-actions.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createHistoryDateRangePresets } from '#/utils/date-picker-presets';

defineOptions({ name: 'LoginLogManagement' });

const historyDateRangePresets = computed(() => createHistoryDateRangePresets());
const loading = ref(false);
const dataSource = ref<LoginLogApi.Item[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  username: '',
  ip: '',
  status: undefined as number | undefined,
  dateRange: [] as string[],
});

const columns = computed(() => [
  { dataIndex: 'username', title: $t('system.texts.userName'), width: 140 },
  { dataIndex: 'ip', title: $t('system.texts.loginIp'), width: 140 },
  { dataIndex: 'location', title: $t('system.texts.loginLocation'), width: 160 },
  { dataIndex: 'browser', title: $t('system.texts.browser'), width: 140 },
  { dataIndex: 'os', title: $t('system.texts.operatingSystem'), width: 140 },
  { dataIndex: 'msg', title: $t('system.texts.message'), ellipsis: true, width: 260 },
  { dataIndex: 'loginTime', title: $t('system.texts.loginTime'), width: 180 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 80 },
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 80 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<LoginLogApi.Item>({
  deleteRequest: deleteLoginLogApi,
  onSuccess: loadData,
});

async function loadData() {
  loading.value = true;
  try {
    const data = await getLoginLogListApi({
      beginTime: searchForm.dateRange?.[0] || undefined,
      endTime: searchForm.dateRange?.[1] || undefined,
      ip: searchForm.ip || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      username: searchForm.username || undefined,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.username = '';
  searchForm.ip = '';
  searchForm.status = undefined;
  searchForm.dateRange = [];
  pagination.current = 1;
  loadData();
}

function handleDelete(record: LoginLogApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteThisLoginLog'),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteLoginLogApi([record.id]);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

function handleClean() {
  Modal.confirm({
    content: $t('system.texts.clearAllLoginLogsThisActionCannotBeUndone'),
    title: $t('system.texts.confirmClear'),
    async onOk() {
      await cleanLoginLogApi();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item :label="$t('system.texts.userName')">
          <a-input
            v-model:value="searchForm.username"
            allow-clear
            :placeholder="$t('system.texts.enterAUserName')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.loginIp')">
          <a-input
            v-model:value="searchForm.ip"
            allow-clear
            :placeholder="$t('system.texts.enterALoginIp')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.status')">
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
          >
            <a-select-option :value="1">{{ $t('system.texts.succeeded') }}</a-select-option>
            <a-select-option :value="0">{{ $t('system.texts.failed') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('system.texts.loginTime')">
          <a-range-picker
            v-model:value="searchForm.dateRange"
            :presets="historyDateRangePresets"
            value-format="YYYY-MM-DD"
          />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">{{ $t('system.texts.search2') }}</a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">{{ $t('system.texts.loginLogs') }}</span>
        <a-button danger type="primary" @click="handleClean">
          {{ $t('system.texts.clearLogs') }}
        </a-button>
      </div>
      <TableBatchActions
        allow-delete
        delete-access-code="monitor:login-log:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
      />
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
            <a-tag :color="record.status === 1 ? 'green' : 'red'">
              {{ record.status === 1 ? $t('system.texts.succeeded') : $t('system.texts.failed') }}
            </a-tag>
          </template>
          <template v-if="column.key === 'action'">
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              {{ $t('system.texts.delete') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
