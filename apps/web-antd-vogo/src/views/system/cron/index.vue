<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type CronApi,
  deleteCronApi,
  getCronListApi,
  runCronApi,
  setCronStatusApi,
} from '#/api/system/cron';
import { $t } from '#/locales';

import CronEdit from './edit.vue';
import CronLogDrawer from './log-drawer.vue';

defineOptions({ name: 'CronManagement' });

const loading = ref(false);
const dataSource = ref<CronApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<CronApi.Item | undefined>();
const logOpen = ref(false);
const logTask = ref<CronApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: '',
  groupName: '',
  status: undefined as number | undefined,
});

const columns = computed(() => [
  { dataIndex: 'name', title: $t('system.texts.taskName'), width: 220 },
  { dataIndex: 'groupName', title: $t('system.texts.taskGroup'), width: 120 },
  {
    dataIndex: 'invokeTarget',
    title: $t('system.texts.invocationTarget'),
    ellipsis: true,
    width: 320,
  },
  { dataIndex: 'cronExpression', title: $t('system.texts.cronExpression'), width: 140 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 100 },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  { dataIndex: 'createdAt', title: $t('system.texts.createdAt'), width: 180 },
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 280 },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getCronListApi({
      groupName: searchForm.groupName || undefined,
      name: searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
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
  searchForm.name = '';
  searchForm.groupName = '';
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: CronApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleLogs(record: CronApi.Item) {
  logTask.value = record;
  logOpen.value = true;
}

function handleDelete(record: CronApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteTaskArg0', { arg0: record.name }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteCronApi([record.id]);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: CronApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setCronStatusApi(record.id, status);
    record.status = status;
    message.success($t('system.texts.operationSuccessful'));
  } catch {
    // Restore the previous status.
  }
}

function handleRun(record: CronApi.Item) {
  Modal.confirm({
    content: $t('system.texts.runTaskArg0Now', { arg0: record.name }),
    title: $t('system.texts.runNow'),
    async onOk() {
      await runCronApi(record.id);
      message.success($t('system.texts.taskExecutionCompleted'));
    },
  });
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item :label="$t('system.texts.taskName')">
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="$t('system.texts.enterATaskName')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.taskGroup')">
          <a-input
            v-model:value="searchForm.groupName"
            allow-clear
            :placeholder="$t('system.texts.enterATaskGroup')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.status')">
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
          >
            <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
            <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">{{ $t('system.texts.search2') }}</a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">{{ $t('system.texts.scheduledTasks') }}</span>
        <a-button type="primary" @click="handleAdd">
          {{ $t('system.texts.addScheduledTask') }}
        </a-button>
      </div>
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
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-switch
              :checked="record.status === 1"
              :checked-children="$t('system.texts.active')"
              :un-checked-children="$t('system.texts.disabled')"
              @change="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.key === 'action'">
            <a-button
              v-access:code="'system:cron:log-list'"
              size="small"
              type="link"
              @click="handleLogs(record)"
            >
              {{ $t('system.texts.logs') }}
            </a-button>
            <a-button size="small" type="link" @click="handleRun(record)">
              {{ $t('system.texts.execute') }}
            </a-button>
            <a-button size="small" type="link" @click="handleEdit(record)">
              {{ $t('system.texts.edit') }}
            </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              {{ $t('system.texts.delete') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <CronEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    <CronLogDrawer v-model:open="logOpen" :task="logTask" />
  </div>
</template>
