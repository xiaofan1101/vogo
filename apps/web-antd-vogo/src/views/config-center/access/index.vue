<script lang="ts" setup>
import type { Dayjs } from 'dayjs';

import { computed, onMounted, reactive, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { message, Modal } from 'ant-design-vue';
import dayjs from 'dayjs';

import {
  type ConfigCenterApi,
  createConfigAccessKeyApi,
  deleteConfigAccessKeyApi,
  getConfigAccessKeysApi,
  getConfigAppsApi,
  getConfigClustersApi,
  getConfigEnvironmentsApi,
  getConfigInstancesApi,
  getConfigNamespacesApi,
  getNamespaceLinksApi,
  setConfigAccessKeyStatusApi,
} from '#/api/config-center';
import BusinessDataView from '#/components/business-data-view.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { createDatePickerPresets } from '#/utils/date-picker-presets';

defineOptions({ name: 'ConfigCenterAccess' });

const datePickerPresets = computed(() => createDatePickerPresets());
const activeTab = ref('keys');
const loading = ref(false);
const saving = ref(false);
const apps = ref<ConfigCenterApi.App[]>([]);
const environments = ref<ConfigCenterApi.Environment[]>([]);
const accessKeys = ref<ConfigCenterApi.AccessKey[]>([]);
const instances = ref<ConfigCenterApi.Instance[]>([]);
const instanceTotal = ref(0);
const namespaceOptionSources = ref<{ shared: boolean; value: string }[]>([]);
const createOpen = ref(false);
const tokenOpen = ref(false);
const createdToken = ref('');
const filters = reactive({
  appId: undefined as string | undefined,
  environmentId: undefined as string | undefined,
});
const instanceFilters = reactive({ keyword: '', page: 1, pageSize: 20 });
const keyForm = reactive({
  appId: '',
  environmentId: '',
  expiresAt: undefined as Dayjs | undefined,
  name: '',
  namespaceScopes: [] as string[],
});

const keyColumns = computed(() => [
  { dataIndex: 'name', title: $t('config-center.access.tokenName'), width: 180 },
  { dataIndex: 'appName', title: $t('config-center.common.application'), width: 170 },
  { dataIndex: 'environmentCode', title: $t('config-center.common.environment'), width: 85 },
  { dataIndex: 'keyId', title: 'Key ID', width: 150 },
  { dataIndex: 'namespaceScopes', title: $t('config-center.access.namespaceScope'), width: 260 },
  { dataIndex: 'expiresAt', title: $t('config-center.access.expiresAt'), width: 175 },
  { dataIndex: 'lastUsedAt', title: $t('config-center.access.lastUsedAt'), width: 175 },
  { dataIndex: 'status', title: $t('config-center.common.status'), width: 85 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('config-center.common.actions'), width: 130 },
]);

const instanceColumns = computed(() => [
  { dataIndex: 'appCode', title: $t('config-center.common.application'), width: 150 },
  { dataIndex: 'environmentCode', title: $t('config-center.common.environment'), width: 80 },
  { dataIndex: 'clusterName', title: $t('config-center.common.cluster'), width: 110 },
  { dataIndex: 'dataCenter', title: $t('config-center.common.dataCenter'), width: 130 },
  { dataIndex: 'namespaceName', title: $t('config-center.common.namespace'), width: 150 },
  { dataIndex: 'clientIp', title: $t('config-center.common.clientIp'), width: 140 },
  { dataIndex: 'labels', title: $t('config-center.common.labels'), width: 240 },
  { dataIndex: 'releaseKey', ellipsis: true, title: 'Release Key', width: 210 },
  { dataIndex: 'lastSeenAt', title: $t('config-center.access.lastHeartbeat'), width: 175 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<ConfigCenterApi.AccessKey>({
  deleteRequest: deleteConfigAccessKeyApi,
  onSuccess: loadKeys,
  statusRequest: (ids, enabled) => setConfigAccessKeyStatusApi(ids, enabled ? 1 : 2),
});

const selectedApp = computed(() => apps.value.find((item) => item.id === filters.appId));
const namespaceOptions = computed(() =>
  namespaceOptionSources.value.map((item) => ({
    label: item.shared ? $t('config-center.common.sharedName', { name: item.value }) : item.value,
    value: item.value,
  })),
);

async function loadApps() {
  apps.value = (await getConfigAppsApi({ page: 1, pageSize: 200 })).items;
}

async function loadEnvironments() {
  environments.value = filters.appId ? (await getConfigEnvironmentsApi(filters.appId)).items : [];
  if (!environments.value.some((item) => item.id === filters.environmentId))
    filters.environmentId = undefined;
}

async function loadKeys() {
  loading.value = true;
  try {
    accessKeys.value = (await getConfigAccessKeysApi(filters)).items;
  } finally {
    loading.value = false;
  }
}

async function loadInstances() {
  loading.value = true;
  try {
    const data = await getConfigInstancesApi({ ...filters, ...instanceFilters });
    instances.value = data.items;
    instanceTotal.value = data.total;
  } finally {
    loading.value = false;
  }
}

async function refreshActive() {
  if (activeTab.value === 'keys') await loadKeys();
  else await loadInstances();
}

watch(
  () => filters.appId,
  async () => {
    filters.environmentId = undefined;
    await loadEnvironments();
    await refreshActive();
  },
);
watch(() => filters.environmentId, refreshActive);
watch(activeTab, refreshActive);

async function openCreate() {
  if (!filters.appId || !filters.environmentId) {
    message.warning($t('config-center.access.selectApplicationEnvironment'));
    return;
  }
  Object.assign(keyForm, {
    appId: filters.appId,
    environmentId: filters.environmentId,
    expiresAt: undefined,
    name: '',
    namespaceScopes: [],
  });
  const clusters = (await getConfigClustersApi(filters.environmentId)).items;
  const optionMap = new Map<string, boolean>();
  await Promise.all(
    clusters.map(async (cluster) => {
      const [local, shared] = await Promise.all([
        getConfigNamespacesApi(cluster.id),
        getNamespaceLinksApi(cluster.id),
      ]);
      for (const namespace of local.items) optionMap.set(namespace.name, false);
      for (const link of shared.items) optionMap.set(link.namespaceName, true);
    }),
  );
  namespaceOptionSources.value = [...optionMap.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([value, shared]) => ({ shared, value }));
  createOpen.value = true;
}

async function createKey() {
  saving.value = true;
  try {
    const result = await createConfigAccessKeyApi({
      appId: keyForm.appId,
      environmentId: keyForm.environmentId,
      expiresAt: keyForm.expiresAt?.format('YYYY-MM-DD HH:mm:ss') ?? '',
      name: keyForm.name,
      namespaceScopes: keyForm.namespaceScopes,
    });
    createdToken.value = result.token;
    createOpen.value = false;
    tokenOpen.value = true;
    await loadKeys();
  } finally {
    saving.value = false;
  }
}

async function copyToken() {
  await navigator.clipboard.writeText(createdToken.value);
  message.success($t('config-center.access.tokenCopied'));
}

function closeToken() {
  createdToken.value = '';
  tokenOpen.value = false;
}

async function changeStatus(record: ConfigCenterApi.AccessKey, checked: boolean) {
  await setConfigAccessKeyStatusApi([record.id], checked ? 1 : 2);
  message.success(
    checked ? $t('config-center.access.tokenEnabled') : $t('config-center.access.tokenDisabled'),
  );
  await loadKeys();
}

function removeKey(record: ConfigCenterApi.AccessKey) {
  Modal.confirm({
    content: $t('config-center.access.deleteConfirm', { name: record.name }),
    okButtonProps: { danger: true },
    okText: $t('config-center.access.deleteToken'),
    title: $t('config-center.common.confirmDelete'),
    async onOk() {
      await deleteConfigAccessKeyApi([record.id]);
      message.success($t('config-center.access.tokenDeleted'));
      await loadKeys();
    },
  });
}

function instanceTableChange(pagination: { current: number; pageSize: number }) {
  instanceFilters.page = pagination.current;
  instanceFilters.pageSize = pagination.pageSize;
  loadInstances();
}

function isOnline(lastSeenAt: string) {
  return lastSeenAt ? dayjs().diff(dayjs(lastSeenAt), 'minute') < 5 : false;
}

onMounted(async () => {
  await loadApps();
  await loadKeys();
});

function handleDataViewChange() {
  clearBatchSelection();
}
</script>

<template>
  <BusinessDataView
    :title="$t('navigation.ConfigCenterAccess')"
    resource="config-center:access"
    @restored="refreshActive"
    @change="handleDataViewChange"
  >
    <div class="access-page px-5 py-4">
      <ListPageToolbar class="mb-4">
        <template #search>
          <div class="filters">
            <a-select
              v-model:value="filters.appId"
              allow-clear
              class="app-select"
              :placeholder="$t('config-center.common.allApplications')"
              :options="
                apps.map((item) => ({ label: `${item.name} · ${item.appId}`, value: item.id }))
              "
            />
            <a-select
              v-model:value="filters.environmentId"
              allow-clear
              class="environment-select"
              :placeholder="$t('config-center.common.allEnvironments')"
              :options="environments.map((item) => ({ label: item.code, value: item.id }))"
            />
            <a-input-search
              v-if="activeTab === 'instances'"
              v-model:value="instanceFilters.keyword"
              class="instance-search"
              :placeholder="$t('config-center.access.searchPlaceholder')"
              @search="
                () => {
                  instanceFilters.page = 1;
                  loadInstances();
                }
              "
            />
          </div>
        </template>
        <template #actions>
          <TableBatchActions
            v-if="activeTab === 'keys'"
            allow-delete
            allow-status
            delete-access-code="config-center:access:manage"
            :loading-action="batchLoadingAction"
            :selected-count="batchSelectedRowKeys.length"
            status-access-code="config-center:access:manage"
            @clear="clearBatchSelection"
            @delete="handleBatchDelete"
            @disable="handleBatchStatus(false)"
            @enable="handleBatchStatus(true)"
          />
          <div class="actions">
            <a-button v-if="activeTab === 'keys'" type="primary" @click="openCreate">
              <template #icon><IconifyIcon icon="lucide:plus" /></template>{{ $t('config-center.access.createToken') }}
            </a-button>
            <a-button
              :loading="loading"
              :title="$t('config-center.common.refresh')"
              @click="refreshActive"
            >
              <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
            </a-button>
          </div>
        </template>
      </ListPageToolbar>

      <section class="access-content">
        <a-tabs v-model:active-key="activeTab" class="access-tabs">
          <a-tab-pane key="keys" :tab="$t('config-center.access.tokens')">
            <a-table
              :columns="keyColumns"
              :data-source="accessKeys"
              :loading="loading"
              :pagination="false"
              :row-selection="batchRowSelection"
              row-key="id"
              size="small"
              :scroll="{ x: 'max-content' }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.dataIndex === 'appName'">
                  <div class="cell-main">{{ record.appName }}</div>
                  <div class="cell-sub">{{ record.appCode }}</div>
                </template>
                <template v-else-if="column.dataIndex === 'keyId'">
                  <span class="font-mono">{{ record.keyId }}</span>
                </template>
                <template v-else-if="column.dataIndex === 'namespaceScopes'">
                  <a-tag v-if="record.namespaceScopes.length === 0" color="blue">
                    {{ $t('config-center.access.allNamespaces') }}
                  </a-tag>
                  <a-tag v-for="scope in record.namespaceScopes" v-else :key="scope">
                    {{ scope }}
                  </a-tag>
                </template>
                <template v-else-if="column.dataIndex === 'expiresAt'">
                  <span
                    :class="{
                      'text-red-500': record.expiresAt && dayjs(record.expiresAt).isBefore(dayjs()),
                    }"
                    >{{ record.expiresAt || $t('config-center.access.neverExpires') }}</span>
                </template>
                <template v-else-if="column.dataIndex === 'lastUsedAt'">
                  {{ record.lastUsedAt || $t('config-center.access.neverUsed') }}
                </template>
                <template v-else-if="column.dataIndex === 'status'">
                  <TableStatusSwitch
                    :checked="record.status === 1"
                    :request="(checked: boolean) => changeStatus(record, checked)"
                  />
                </template>
                <template v-else-if="column.key === 'action'">
                  <a-button danger size="small" type="link" @click="removeKey(record)">
                    {{ $t('config-center.common.delete') }}
                  </a-button>
                </template>
              </template>
            </a-table>
          </a-tab-pane>
          <a-tab-pane key="instances" :tab="$t('config-center.access.clientInstances')">
            <a-table
              :columns="instanceColumns"
              :data-source="instances"
              :loading="loading"
              :pagination="{
                current: instanceFilters.page,
                pageSize: instanceFilters.pageSize,
                showSizeChanger: true,
                showTotal: (value: number) =>
                  $t('config-center.access.instanceTotal', { total: value }),
                total: instanceTotal,
              }"
              row-key="id"
              size="small"
              :scroll="{ x: 1200 }"
              @change="instanceTableChange"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.dataIndex === 'appCode'">
                  <span class="font-mono">{{ record.appCode }}</span>
                </template>
                <template v-else-if="column.dataIndex === 'dataCenter'">
                  {{ record.dataCenter || $t('config-center.common.default') }}
                </template>
                <template v-else-if="column.dataIndex === 'clientIp'">
                  <a-badge :status="isOnline(record.lastSeenAt) ? 'success' : 'default'" /><span
                    class="font-mono ml-2"
                    >{{ record.clientIp || '-' }}</span>
                </template>
                <template v-else-if="column.dataIndex === 'labels'">
                  <a-tag v-for="(value, key) in record.labels" :key="key">
                    {{ key }}={{ value }}
</a-tag><span v-if="Object.keys(record.labels).length === 0">-</span>
                </template>
                <template v-else-if="column.dataIndex === 'releaseKey'">
                  <span class="font-mono">{{ record.releaseKey }}</span>
                </template>
              </template>
            </a-table>
          </a-tab-pane>
        </a-tabs>
      </section>

      <a-modal
        v-model:open="createOpen"
        :confirm-loading="saving"
        :title="$t('config-center.access.createAccessToken')"
        @ok="createKey"
      >
        <a-form layout="vertical">
          <a-form-item :label="$t('config-center.access.applicationEnvironment')">
            <a-input
              :value="`${selectedApp?.name || ''} / ${environments.find((item) => item.id === filters.environmentId)?.code || ''}`"
              disabled
            />
          </a-form-item>
          <a-form-item :label="$t('config-center.access.tokenName')" required>
            <a-input
              v-model:value="keyForm.name"
              :placeholder="$t('config-center.access.tokenNamePlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="$t('config-center.access.namespaceScope')">
            <a-select
              v-model:value="keyForm.namespaceScopes"
              mode="multiple"
              :placeholder="$t('config-center.access.namespaceScopePlaceholder')"
              :options="namespaceOptions"
            />
          </a-form-item>
          <a-form-item :label="$t('config-center.access.expiresAt')">
            <a-date-picker
              v-model:value="keyForm.expiresAt"
              :presets="datePickerPresets"
              class="w-full"
              show-time
              :placeholder="$t('config-center.access.expiresAtPlaceholder')"
            />
          </a-form-item>
        </a-form>
      </a-modal>

      <a-modal
        :closable="false"
        :footer="null"
        :mask-closable="false"
        :open="tokenOpen"
        :title="$t('config-center.access.tokenCreated')"
      >
        <a-alert
          class="mb-4"
          :message="$t('config-center.access.tokenOnce')"
          show-icon
          type="warning"
        />
        <div class="token-box">
          <code>{{ createdToken }}</code><a-button :title="$t('config-center.access.copyToken')" type="text" @click="copyToken">
            <template #icon><IconifyIcon icon="lucide:copy" /></template>
          </a-button>
        </div>
        <div class="mt-5 flex justify-end">
          <a-button type="primary" @click="closeToken">
            {{ $t('config-center.access.savedToken') }}
          </a-button>
        </div>
      </a-modal>
    </div>
  </BusinessDataView>
</template>

<style scoped>
.access-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 58px;
  padding: 10px 12px;
  background: hsl(var(--card));
  border: 1px solid hsl(var(--border));
  border-radius: 6px 6px 0 0;
}

.filters,
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.app-select {
  width: 240px;
}

.environment-select {
  width: 140px;
}

.instance-search {
  width: 240px;
}

.access-content {
  min-height: calc(100vh - 170px);
  padding: 0 14px 14px;
  background: hsl(var(--card));
  border: 1px solid hsl(var(--border));
  border-top: 0;
}

.access-tabs :deep(.ant-tabs-nav) {
  margin-bottom: 10px;
}

.cell-main {
  font-weight: 500;
}

.cell-sub {
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.token-box {
  display: flex;
  gap: 8px;
  align-items: center;
  padding: 12px;
  background: hsl(var(--muted));
  border: 1px solid hsl(var(--border));
  border-radius: 4px;
}

.token-box code {
  flex: 1;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  overflow-wrap: anywhere;
  user-select: all;
}

@media (max-width: 720px) {
  .access-toolbar {
    align-items: flex-end;
  }

  .app-select,
  .environment-select,
  .instance-search {
    flex: 1 1 150px;
    width: auto;
  }
}
</style>
