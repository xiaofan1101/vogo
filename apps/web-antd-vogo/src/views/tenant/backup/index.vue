<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { downloadFileFromBlob } from '@vben/utils';

import { message } from 'ant-design-vue';

import {
  downloadTenantBackupApi,
  exportTenantBackupApi,
  getTenantBackupListApi,
  restoreTenantBackupApi,
  type TenantBackupApi,
} from '#/api/platform/backup';
import { getTenantListApi, type TenantApi } from '#/api/tenant/tenant';
import ListMoreFilters from '#/components/list-more-filters.vue';
import { $t } from '#/locales';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import {
  buildListFilterParams,
  type ListFilterField,
  type ListFilterValues,
  resetListFilters,
} from '#/utils/list-filters';

defineOptions({ name: 'TenantBackup' });
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('tenantBackup', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'type', label: $t('listFilter.backupType') },
]);

const loading = ref(false);
const items = ref<TenantBackupApi.Item[]>([]);
const tenantOptions = ref<TenantApi.Item[]>([]);
const tenantNameMap = computed(
  () => new Map(tenantOptions.value.map((tenant) => [tenant.id, tenant.name])),
);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const filters = reactive({
  status: undefined as string | undefined,
  tenantId: undefined as string | undefined,
});
const exportOpen = ref(false);
const exportForm = reactive({
  remark: '',
  tenantId: undefined as string | undefined,
});
const restoreOpen = ref(false);
const restoreRecord = ref<TenantBackupApi.Item>();
const restoreForm = reactive({
  mode: 'same' as 'new' | 'same',
  name: '',
  tenantId: '',
});
const restoring = ref(false);

const columns = computed(() => [
  { key: 'tenantInfo', title: $t('tenant.common.tenant'), width: 220 },
  { dataIndex: 'type', title: $t('tenant.backup.type'), width: 100 },
  { dataIndex: 'driver', title: $t('tenant.backup.driver'), width: 90 },
  { dataIndex: 'size', title: $t('tenant.backup.size'), width: 110 },
  { key: 'fileName', title: $t('tenant.backup.fileName'), width: 260 },
  { key: 'attempt', title: $t('tenant.backup.attempts'), width: 190 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: 110 },
  { dataIndex: 'createdAt', title: $t('tenant.backup.submittedAt'), width: 180 },
  { fixed: 'right' as const, key: 'action', title: $t('tenant.common.actions'), width: 170 },
]);

const statusMap = computed<Record<string, { color: string; text: string }>>(() => ({
  failed: { color: 'red', text: $t('tenant.common.failed') },
  queued: { color: 'blue', text: $t('tenant.backup.queued') },
  running: { color: 'orange', text: $t('tenant.backup.running') },
  success: { color: 'green', text: $t('tenant.common.success') },
}));

function formatSize(size: number): string {
  if (size >= 1024 * 1024) return `${(size / 1024 / 1024).toFixed(2)} MB`;
  if (size >= 1024) return `${(size / 1024).toFixed(2)} KB`;
  return `${size} B`;
}

function getBackupFileName(path: string, fallback = '—'): string {
  return path.split(/[/\\]/).pop() || fallback;
}

async function loadTenants() {
  const res = await getTenantListApi({ page: 1, pageSize: 1000 });
  tenantOptions.value = res.items;
}

async function loadData() {
  loading.value = true;
  try {
    const res = await getTenantBackupListApi({
      ...buildListFilterParams(extraFilters),
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: filters.status,
      tenantId: filters.tenantId,
    });
    items.value = res.items;
    pagination.total = res.total;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  resetListFilters(extraFilters);
  filters.status = undefined;
  filters.tenantId = undefined;
  handleSearch();
}

async function handleExport() {
  if (!exportForm.tenantId) {
    message.warning($t('tenant.backup.selectTenant'));
    return;
  }
  await exportTenantBackupApi(exportForm.tenantId, exportForm.remark);
  message.success($t('tenant.backup.createSuccess'));
  exportOpen.value = false;
  await loadData();
}

function handleRestore(record: TenantBackupApi.Item) {
  restoreRecord.value = record;
  restoreForm.mode = 'same';
  restoreForm.tenantId = record.tenantId;
  restoreForm.name = '';
  restoreOpen.value = true;
}

async function submitRestore() {
  const record = restoreRecord.value;
  if (!record) return;

  const targetTenantId =
    restoreForm.mode === 'same' ? record.tenantId : restoreForm.tenantId.trim();
  const name = restoreForm.mode === 'new' ? restoreForm.name.trim() : undefined;
  if (!targetTenantId) {
    message.warning($t('tenant.backup.validateNewTenantId'));
    return;
  }
  if (restoreForm.mode === 'new' && targetTenantId === record.tenantId) {
    message.warning($t('tenant.backup.newTenantIdDifferent'));
    return;
  }

  restoring.value = true;
  try {
    await restoreTenantBackupApi(record.id, { name, tenantId: targetTenantId });
    message.success($t('tenant.backup.restoreComplete'));
    restoreOpen.value = false;
    await loadData();
  } finally {
    restoring.value = false;
  }
}

async function handleDownload(record: TenantBackupApi.Item) {
  const blob = await downloadTenantBackupApi(record.id);
  const fileName = getBackupFileName(record.path, `${record.id}.json`);
  downloadFileFromBlob({ fileName, source: blob });
}

onMounted(async () => {
  await loadTenants();
  await loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('tenant.common.tenant')">
          <a-select
            v-model:value="filters.tenantId"
            :style="{ width: '180px' }"
            allow-clear
            :placeholder="$t('tenant.backup.selectTenant')"
          >
            <a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">
              {{ tenant.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('tenant.common.status')">
          <a-select
            v-model:value="filters.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('tenant.common.select')"
          >
            <a-select-option value="queued">{{ $t('tenant.backup.queued') }}</a-select-option>
            <a-select-option value="running">{{ $t('tenant.backup.running') }}</a-select-option>
            <a-select-option value="success">{{ $t('tenant.common.success') }}</a-select-option>
            <a-select-option value="failed">{{ $t('tenant.common.failed') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            v-model="extraFilters"
            :fields="completeFilterFields"
            @search="handleSearch"
          />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">{{ $t('tenant.common.query') }}</a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('tenant.common.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">{{ $t('tenant.backup.title') }}</span>
        <a-button v-access:code="'tenant:backup:export'" type="primary" @click="exportOpen = true">
          {{ $t('tenant.backup.export') }}
        </a-button>
      </div>
      <a-table
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
        }"
        :scroll="{ x: 1430 }"
        row-key="id"
        @change="
          (p: any) => {
            pagination.current = p.current || 1;
            pagination.pageSize = p.pageSize || 10;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'tenantInfo'">
            <div>{{ tenantNameMap.get(record.tenantId) || record.tenantId }}</div>
            <div v-if="tenantNameMap.has(record.tenantId)" class="font-mono text-xs text-gray-500">
              {{ record.tenantId }}
            </div>
          </template>
          <template v-else-if="column.key === 'fileName'">
            <span class="font-mono text-xs">{{ getBackupFileName(record.path) }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="statusMap[record.status as string]?.color || 'default'">
              {{ statusMap[record.status as string]?.text || record.status }}
            </a-tag>
            <div
              v-if="record.error"
              class="text-xs"
              :class="record.status === 'failed' ? 'text-red-500' : 'text-amber-600'"
            >
              {{ record.error }}
            </div>
          </template>
          <template v-else-if="column.key === 'attempt'">
            <div>{{ record.attempts }}</div>
            <div v-if="record.finishedAt" class="text-xs text-muted-foreground">
              {{ $t('tenant.backup.finishedAt') }} {{ record.finishedAt }}
            </div>
            <div
              v-else-if="record.status === 'queued' && record.attempts > 0"
              class="text-xs text-muted-foreground"
            >
              {{ $t('tenant.backup.nextAttemptAt') }} {{ record.nextAttemptAt }}
            </div>
            <div v-else-if="record.startedAt" class="text-xs text-muted-foreground">
              {{ $t('tenant.backup.startedAt') }} {{ record.startedAt }}
            </div>
          </template>
          <template v-else-if="column.dataIndex === 'driver'">
            <a-tag>{{ record.driver || 'local' }}</a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'size'">
            {{ formatSize(record.size) }}
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button
              v-access:code="'tenant:backup:download'"
              :disabled="record.status !== 'success'"
              size="small"
              type="link"
              @click="handleDownload(record)"
            >
              {{ $t('tenant.backup.download') }}
            </a-button>
            <a-button
              v-access:code="'tenant:backup:restore'"
              :disabled="record.status !== 'success'"
              size="small"
              type="link"
              @click="handleRestore(record)"
            >
              {{ $t('tenant.backup.restore') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal v-model:open="exportOpen" :title="$t('tenant.backup.exportTitle')" @ok="handleExport">
      <a-form :label-col="{ span: 5 }">
        <a-form-item :label="$t('tenant.common.tenant')" required>
          <a-select
            v-model:value="exportForm.tenantId"
            :placeholder="$t('tenant.backup.selectTenant')"
          >
            <a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">
              {{ tenant.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('tenant.common.remark')">
          <a-textarea v-model:value="exportForm.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="restoreOpen"
      :confirm-loading="restoring"
      :title="$t('tenant.backup.restoreTitle')"
      @ok="submitRestore"
    >
      <a-form :label-col="{ span: 6 }">
        <a-form-item :label="$t('tenant.backup.sourceTenant')">
          <span class="font-mono">{{ restoreRecord?.tenantId }}</span>
        </a-form-item>
        <a-form-item :label="$t('tenant.backup.restoreMode')">
          <a-radio-group v-model:value="restoreForm.mode">
            <a-radio value="same">{{ $t('tenant.backup.restoreOriginal') }}</a-radio>
            <a-radio value="new">{{ $t('tenant.backup.newTenant') }}</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item
          v-if="restoreForm.mode === 'new'"
          :label="$t('tenant.backup.newTenantId')"
          required
        >
          <a-input v-model:value="restoreForm.tenantId" placeholder="tenant_restore" />
        </a-form-item>
        <a-form-item v-if="restoreForm.mode === 'new'" :label="$t('tenant.backup.tenantName')">
          <a-input
            v-model:value="restoreForm.name"
            :placeholder="$t('tenant.backup.newTenantNamePlaceholder')"
          />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
