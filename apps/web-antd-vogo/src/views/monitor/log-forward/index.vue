<script lang="ts" setup>
import type { LogForwardApi } from '#/api/monitor/log-forward';

import { computed, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';

import { message, Modal } from 'ant-design-vue';

import {
  deleteLogForwardApi,
  getLogForwardListApi,
  setLogForwardStatusApi,
  testLogForwardApi,
} from '#/api/monitor/log-forward';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListRefreshButton from '#/components/list-refresh-button.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableCellTags from '#/components/table-cell-tags.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { joinList } from '#/utils/list-text';

import BacklogDialog from './components/backlog-dialog.vue';
import NoticesDialog from './components/notices-dialog.vue';
import ResendDialog from './components/resend-dialog.vue';
import TargetEditor from './components/target-editor.vue';
import {
  formatForwardTime,
  kindLabel,
  logTypeLabel,
  PLATFORM_TENANT_ID,
  scopeLabel,
} from './options';

defineOptions({ name: 'LogForward' });

const MANAGE_CODE = 'monitor:log-forward:manage';

const t = (key: string, params?: Record<string, unknown>) =>
  params ? $t(`operations.logForward.${key}`, params) : $t(`operations.logForward.${key}`);

const userStore = useUserStore();
const isPlatformTenant = computed(() => userStore.userInfo?.tenantId === PLATFORM_TENANT_ID);
const { hasAccessByCodes } = useAccess();
const canManage = computed(() => hasAccessByCodes([MANAGE_CODE]));

const loading = ref(false);
const testingId = ref('');
const rows = ref<LogForwardApi.Target[]>([]);
const editor = ref<InstanceType<typeof TargetEditor>>();
const resendDialog = ref<InstanceType<typeof ResendDialog>>();
const backlogDialog = ref<InstanceType<typeof BacklogDialog>>();
const noticesDialog = ref<InstanceType<typeof NoticesDialog>>();

const columns = computed(() => [
  { dataIndex: 'name', ellipsis: true, title: t('name'), width: LIST_WIDTH.name },
  { dataIndex: 'kind', title: t('kind'), width: 130 },
  { dataIndex: 'logTypes', title: t('logTypesLabel'), width: 250 },
  ...(isPlatformTenant.value
    ? [
        { dataIndex: 'tenantScope', title: t('tenantScope'), width: 170 },
        { dataIndex: 'scopeTenantIds', title: $t('tenant.common.tenantId'), width: 240 },
      ]
    : []),
  {
    dataIndex: 'lastSuccessAt',
    title: $t('listColumns.lastSuccessAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'lastErrorAt', title: $t('listColumns.lastErrorAt'), width: 270 },
  { dataIndex: 'lastError', title: $t('operations.common.error'), width: 260 },
  {
    align: 'right' as const,
    dataIndex: 'runtimeDropped',
    title: $t('listColumns.dropped'),
    width: 165,
  },
  { key: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
  { fixed: 'right' as const, key: 'action', title: $t('operations.common.actions'), width: 340 },
]);

const {
  clearSelection: clearBatchSelection,
  loadingAction: batchLoading,
  selectedIds: batchIds,
  rowSelection: batchSelection,
  handleBatchStatus,
} = useTableBatchSelection<LogForwardApi.Target>({
  onSuccess: () => loadData(),
  statusRequest: (ids, enabled) => setLogForwardStatusApi(ids, enabled),
});
async function loadData() {
  loading.value = true;
  try {
    const data = await getLogForwardListApi();
    rows.value = data.items;
  } finally {
    loading.value = false;
  }
}

function refresh() {
  clearBatchSelection();
  return loadData();
}

async function changeStatus(record: LogForwardApi.Target, enabled: boolean) {
  await setLogForwardStatusApi([record.id], enabled);
  message.success($t('operations.common.operationSuccess'));
  await refresh();
}

async function testTarget(record: LogForwardApi.Target) {
  testingId.value = record.id;
  try {
    await testLogForwardApi(record.id);
    message.success(t('testSuccess', { name: record.name }));
    await refresh();
  } finally {
    testingId.value = '';
  }
}

function removeTarget(record: LogForwardApi.Target) {
  Modal.confirm({
    content: t('deleteConfirm', { name: record.name }),
    okButtonProps: { danger: true },
    title: $t('operations.common.confirm'),
    async onOk() {
      await deleteLogForwardApi(record.id);
      message.success($t('operations.common.operationSuccess'));
      await refresh();
    },
  });
}

// 失败之后又发成功过，说明已经恢复：报错留作参考，不再标红。
function isRecovered(record: LogForwardApi.Target) {
  return (
    Boolean(record.lastSuccessAt) &&
    Date.parse(record.lastSuccessAt) > Date.parse(record.lastErrorAt)
  );
}

function scopeTenantsText(record: LogForwardApi.Target) {
  return ['exclude', 'include'].includes(record.tenantScope) ? joinList(record.scopeTenantIds) : '';
}

onMounted(loadData);
</script>

<template>
  <BusinessDataView fill :description="t('description')" :title="t('title')">
    <template v-if="canManage" #batch
      ><TableBatchActions
        :busy="loading"
        :selected-count="batchIds.length"
        :loading-action="batchLoading"
        @clear="clearBatchSelection"
        allow-status
        status-access-code="monitor:log-forward:manage"
        @enable="handleBatchStatus(true)"
        @disable="handleBatchStatus(false)"
    /></template>
    <template #extra>
      <div v-access:code="'monitor:log-forward:list'" class="flex flex-wrap items-center gap-2">
        <ListRefreshButton :loading="loading" @click="refresh" />
        <ListCreateButton v-access:code="'monitor:log-forward:manage'" @click="editor?.open()">
          {{ t('add') }}
        </ListCreateButton>
      </div>
    </template>
    <div v-access:code="'monitor:log-forward:list'">
      <a-table
        :row-selection="canManage ? batchSelection : undefined"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="false"
        row-key="id"
        :scroll="{ x: 'max-content' }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'kind'">
            {{ kindLabel(record.kind) }}
          </template>
          <template v-else-if="column.dataIndex === 'logTypes'">
            <TableCellTags :items="record.logTypes?.map(logTypeLabel)" />
          </template>
          <template v-else-if="column.dataIndex === 'tenantScope'">
            {{ scopeLabel(record.tenantScope) }}
          </template>
          <template v-else-if="column.dataIndex === 'scopeTenantIds'">
            {{ scopeTenantsText(record) || '—' }}
          </template>
          <template v-else-if="column.dataIndex === 'lastSuccessAt'">
            {{ formatForwardTime(record.lastSuccessAt) }}
          </template>
          <template v-else-if="column.dataIndex === 'lastErrorAt'">
            {{ formatForwardTime(record.lastErrorAt) }}
            <a-tag
              v-if="record.lastErrorAt && isRecovered(record)"
              class="ms-1"
              color="success"
              data-test="log-forward-recovered"
            >
              {{ t('recovered') }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'lastError'">
            <a-tooltip v-if="record.lastErrorAt && record.lastError" :title="record.lastError">
              <div
                class="truncate"
                :class="isRecovered(record) ? 'text-muted-foreground' : 'text-destructive'"
                data-test="log-forward-error"
              >
                {{ record.lastError }}
              </div>
            </a-tooltip>
            <template v-else>—</template>
          </template>
          <template v-else-if="column.dataIndex === 'runtimeDropped'">
            <a-tooltip v-if="record.runtimeDropped > 0" :title="t('runtimeDroppedHint')">
              <a-tag color="warning" data-test="log-forward-runtime-dropped">
                {{ record.runtimeDropped }}
              </a-tag>
            </a-tooltip>
            <template v-else>0</template>
          </template>
          <template v-else-if="column.key === 'status'">
            <TableStatusSwitch
              v-if="canManage"
              :checked="record.enabled"
              :request="(checked: boolean) => changeStatus(record as LogForwardApi.Target, checked)"
            />
            <a-tag v-else :color="record.enabled ? 'green' : 'default'">
              {{
                record.enabled ? $t('operations.common.enabled') : $t('operations.common.disabled')
              }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space :size="0" wrap>
              <a-button
                v-access:code="'monitor:log-forward:manage'"
                size="small"
                type="link"
                @click="editor?.open(record as LogForwardApi.Target)"
              >
                {{ $t('operations.common.edit') }}
              </a-button>
              <a-button
                v-access:code="'monitor:log-forward:manage'"
                :loading="testingId === record.id"
                size="small"
                type="link"
                @click="testTarget(record as LogForwardApi.Target)"
              >
                {{ t('test') }}
              </a-button>
              <a-button
                v-access:code="'monitor:log-forward:manage'"
                size="small"
                type="link"
                @click="resendDialog?.open(record as LogForwardApi.Target)"
              >
                {{ t('resend') }}
              </a-button>
              <a-button
                size="small"
                type="link"
                @click="backlogDialog?.open(record as LogForwardApi.Target)"
              >
                {{ t('backlog') }}
              </a-button>
              <a-button
                v-if="isPlatformTenant"
                size="small"
                type="link"
                @click="noticesDialog?.open(record as LogForwardApi.Target)"
              >
                {{ t('notices') }}
              </a-button>
              <a-button
                v-access:code="'monitor:log-forward:manage'"
                danger
                size="small"
                type="link"
                @click="removeTarget(record as LogForwardApi.Target)"
              >
                {{ $t('operations.common.delete') }}
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </div>
    <TargetEditor ref="editor" :is-platform="isPlatformTenant" @saved="refresh" />
    <ResendDialog ref="resendDialog" />
    <BacklogDialog ref="backlogDialog" :is-platform="isPlatformTenant" />
    <NoticesDialog v-if="isPlatformTenant" ref="noticesDialog" />
  </BusinessDataView>
</template>
