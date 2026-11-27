<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  cleanLoginLogApi,
  deleteLoginLogApi,
  getLoginLogListApi,
  type LoginLogApi,
  type LoginLogRemovalResult,
} from '#/api/system/login-log';
import { createExportTaskApi } from '#/api/system/operations';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { getInclusiveFilterRange } from '#/utils/list-filters';

defineOptions({ name: 'LoginLogManagement' });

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
  dateRange: undefined as [string, string] | undefined,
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
} = useTableBatchSelection<LoginLogApi.Item, LoginLogRemovalResult>({
  deleteRequest: deleteLoginLogApi,
  notifyDeleteResult: notifyLoginLogRemoval,
  onSuccess: loadData,
});

const router = useRouter();
const { hasAccessByCodes } = useAccess();
const canExport = computed(
  () => hasAccessByCodes(['system:export:create']) && hasAccessByCodes(['monitor:login-log:list']),
);
const exporting = ref(false);

// 按当前筛选条件创建异步导出，完成后会收到站内信。
async function handleExport() {
  exporting.value = true;
  try {
    const [beginTime, endTime] = getInclusiveFilterRange(searchForm.dateRange) || [];
    await createExportTaskApi('login_log', {
      beginTime,
      endTime,
      ip: searchForm.ip || undefined,
      status: searchForm.status,
      username: searchForm.username || undefined,
    });
    message.success($t('operations.export.createdHint'));
    await router.push('/system/export-task');
  } finally {
    exporting.value = false;
  }
}

async function loadData() {
  loading.value = true;
  try {
    const [beginTime, endTime] = getInclusiveFilterRange(searchForm.dateRange) || [];
    const data = await getLoginLogListApi({
      beginTime,
      endTime,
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
  searchForm.dateRange = undefined;
  pagination.current = 1;
  loadData();
}

// 失败锁定统计期内的失败记录由后端保留，单条删除、批量删除和清空的结果里都说明保留了多少条。
function notifyLoginLogRemoval(result?: LoginLogRemovalResult) {
  if (result && result.retained > 0) {
    message.info(
      $t('system.texts.loginLogFailuresRetained', {
        deleted: result.deleted,
        retained: result.retained,
      }),
    );
    return;
  }
  message.success($t('system.texts.operationSuccessful'));
}

function handleDelete(record: LoginLogApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteThisLoginLog'),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      const result = await deleteLoginLogApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      notifyLoginLogRemoval(result);
      await loadData();
    },
  });
}

function handleClean() {
  Modal.confirm({
    content: $t('system.texts.clearAllLoginLogsThisActionCannotBeUndone'),
    title: $t('system.texts.confirmClear'),
    async onOk() {
      const result = await cleanLoginLogApi();
      clearBatchSelection();
      notifyLoginLogRemoval(result);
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
    <div class="mb-4">
      <h1 class="text-lg font-medium">{{ $t('system.texts.loginLogs') }}</h1>
    </div>
    <a-card class="mb-4">
      <ListPageToolbar class="mb-4">
        <template #search>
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
                <a-select-option :value="2">{{ $t('system.texts.failed') }}</a-select-option>
              </a-select>
            </a-form-item>
            <a-form-item :label="$t('system.texts.loginTime')">
              <HistoryRangePicker v-model:value="searchForm.dateRange" />
            </a-form-item>
            <a-form-item>
              <a-button type="primary" @click="handleSearch">
                {{ $t('system.texts.search2') }}
              </a-button>
              <a-button class="ml-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
            </a-form-item>
          </a-form>
        </template>
        <template #actions>
          <TableBatchActions
            allow-delete
            delete-access-code="monitor:login-log:delete"
            :loading-action="batchLoadingAction"
            :selected-count="batchSelectedRowKeys.length"
            @clear="clearBatchSelection"
            @delete="handleBatchDelete"
          />
          <a-button v-if="canExport" :loading="exporting" @click="handleExport">
            {{ $t('operations.common.export') }}
          </a-button>
          <a-button
            v-access:code="'monitor:login-log:clean'"
            danger
            type="primary"
            @click="handleClean"
          >
            {{ $t('system.texts.clearLogs') }}
          </a-button>
        </template>
      </ListPageToolbar>
    </a-card>

    <a-card>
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
            <a-button
              v-access:code="'monitor:login-log:delete'"
              danger
              size="small"
              type="link"
              @click="handleDelete(record)"
            >
              {{ $t('system.texts.delete') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
