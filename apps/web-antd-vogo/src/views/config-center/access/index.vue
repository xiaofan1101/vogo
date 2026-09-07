<script lang="ts" setup>
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { message, Modal } from 'ant-design-vue';
import dayjs from 'dayjs';

import {
  bindConfigAccessKeyRoleApi,
  type ConfigCenterApi,
  deleteConfigAccessKeyApi,
  getConfigAccessKeysApi,
  getConfigAppsApi,
  getConfigEnvironmentsApi,
  getConfigInstancesApi,
  setConfigAccessKeyStatusApi,
} from '#/api/config-center';
import APIRoleSelect from '#/components/api-role-select.vue';
import BusinessDataView from '#/components/business-data-view.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

defineOptions({ name: 'ConfigCenterAccess' });

const apiRouter = useRouter();
const { hasAccessByCodes: canAccessAPI } = useAccess();
const activeTab = ref('keys');
const loading = ref(false);
const saving = ref(false);
const apps = ref<ConfigCenterApi.App[]>([]);
const environments = ref<ConfigCenterApi.Environment[]>([]);
const accessKeys = ref<ConfigCenterApi.AccessKey[]>([]);
const instances = ref<ConfigCenterApi.Instance[]>([]);
const instanceTotal = ref(0);
const filters = reactive({
  appId: undefined as string | undefined,
  environmentId: undefined as string | undefined,
});
const instanceFilters = reactive({ keyword: '', page: 1, pageSize: 20 });
const bindRecord = ref<ConfigCenterApi.AccessKey>();
const bindRoleId = ref('');
async function bindRole() {
  if (!bindRecord.value || !bindRoleId.value) return;
  saving.value = true;
  try {
    await bindConfigAccessKeyRoleApi(bindRecord.value.id, bindRoleId.value);
    bindRecord.value = undefined;
    await loadKeys();
  } finally {
    saving.value = false;
  }
}

const keyColumns = computed(() => [
  { dataIndex: 'name', title: $t('config-center.access.tokenName'), width: 180 },
  { dataIndex: 'appName', title: $t('config-center.common.application'), width: 170 },
  { dataIndex: 'environmentCode', title: $t('config-center.common.environment'), width: 85 },
  { dataIndex: 'apiRoleId', title: $t('role-permissions.boundRole'), width: 200 },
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

useFieldAccess('config-center:access');
</script>

<template>
  <BusinessDataView
    :title="$t('navigation.ConfigCenterAccess')"
    resource="config-center:access"
    @restored="refreshActive"
    @change="handleDataViewChange"
  >
    <div class="access-page px-5 py-4">
      <a-alert class="mb-4" type="info" show-icon :message="$t('api-management.legacyNotice')" />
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
            <a-button
              v-if="activeTab === 'keys' && canAccessAPI(['open-api:token:list'])"
              type="primary"
              @click="apiRouter.push('/api-management/tokens')"
            >
              <template #icon><IconifyIcon icon="lucide:plus" /></template>{{ $t('api-management.openManagement') }}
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
                <template v-else-if="column.dataIndex === 'apiRoleId'">
                  <a-tag :color="record.apiRoleId !== '0' ? 'blue' : 'orange'">
                    {{
                      record.apiRoleId !== '0'
                        ? record.apiRoleName || record.apiRoleId
                        : $t('role-permissions.legacyCredential')
                    }}
                  </a-tag>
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
                  <a-button
                    v-access:code="'system:role:edit'"
                    type="link"
                    size="small"
                    @click="
                      bindRecord = record;
                      bindRoleId = record.apiRoleId === '0' ? '' : record.apiRoleId;
                    "
                  >
                    {{ $t('role-permissions.bindRole') }}
                  </a-button>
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
        :open="!!bindRecord"
        :title="$t('role-permissions.bindRole')"
        :confirm-loading="saving"
        @ok="bindRole"
        @cancel="bindRecord = undefined"
      >
        <APIRoleSelect v-if="bindRecord" v-model:value="bindRoleId" service="config" />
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
