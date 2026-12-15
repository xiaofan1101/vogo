<script lang="ts" setup>
import type { LoginLogApi } from '#/api/system/login-log';

import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import { getLoginLogListApi } from '#/api/system/login-log';
import { createExportTaskApi } from '#/api/system/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import { useListTotal } from '#/composables/use-list-total';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { getInclusiveFilterRange } from '#/utils/list-filters';

defineOptions({ name: 'LoginLogManagement' });

const loading = ref(false);
const dataSource = ref<LoginLogApi.Item[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const listTotal = useListTotal();
const searchForm = reactive({
  username: '',
  ip: '',
  status: undefined as number | undefined,
  dateRange: undefined as [string, string] | undefined,
});

const columns = computed(() => [
  { dataIndex: 'username', ellipsis: true, title: $t('system.texts.userName'), width: 140 },
  { dataIndex: 'ip', title: $t('system.texts.loginIp'), width: 140 },
  { dataIndex: 'location', ellipsis: true, title: $t('system.texts.loginLocation'), width: 160 },
  { dataIndex: 'browser', ellipsis: true, title: $t('system.texts.browser'), width: 140 },
  { dataIndex: 'os', ellipsis: true, title: $t('system.texts.operatingSystem'), width: 140 },
  { dataIndex: 'msg', title: $t('system.texts.message'), ellipsis: true, width: 260 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'loginTime',
    title: $t('system.texts.loginTime'),
    width: 180,
  },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 80 },
]);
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
    const listParams = {
      beginTime,
      endTime,
      ip: searchForm.ip || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      username: searchForm.username || undefined,
    };
    const data = await getLoginLogListApi(listParams);
    dataSource.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getLoginLogListApi({ ...listParams, exactTotal: true }, options),
    );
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

onMounted(() => {
  loadData();
});
</script>

<template>
  <BusinessDataView :title="$t('system.texts.loginLogs')">
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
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
          <a-button type="primary" html-type="submit">{{ $t('common.search') }}</a-button>
          <a-button class="ms-2" @click="handleReset">{{ $t('common.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <a-button v-if="canExport" :loading="exporting" @click="handleExport">
        {{ $t('operations.common.exportAll') }}
      </a-button>
    </template>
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
        showTotal: (total: number) =>
          listTotal.text(total, (count) => $t('system.texts.arg0Items', { arg0: count })),
      }"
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
      </template>
    </a-table>
  </BusinessDataView>
</template>
