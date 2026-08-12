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

defineOptions({ name: 'ConfigCenterAccess' });

const activeTab = ref('keys');
const loading = ref(false);
const saving = ref(false);
const apps = ref<ConfigCenterApi.App[]>([]);
const environments = ref<ConfigCenterApi.Environment[]>([]);
const accessKeys = ref<ConfigCenterApi.AccessKey[]>([]);
const instances = ref<ConfigCenterApi.Instance[]>([]);
const instanceTotal = ref(0);
const namespaceOptions = ref<{ label: string; value: string }[]>([]);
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

const keyColumns = [
  { dataIndex: 'name', title: '令牌名称', width: 180 },
  { dataIndex: 'appName', title: '应用', width: 170 },
  { dataIndex: 'environmentCode', title: '环境', width: 85 },
  { dataIndex: 'keyId', title: 'Key ID', width: 150 },
  { dataIndex: 'namespaceScopes', title: '命名空间范围' },
  { dataIndex: 'expiresAt', title: '有效期', width: 175 },
  { dataIndex: 'lastUsedAt', title: '最后使用', width: 175 },
  { dataIndex: 'status', title: '状态', width: 85 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 130 },
];

const instanceColumns = [
  { dataIndex: 'appCode', title: '应用', width: 150 },
  { dataIndex: 'environmentCode', title: '环境', width: 80 },
  { dataIndex: 'clusterName', title: '集群', width: 110 },
  { dataIndex: 'dataCenter', title: '数据中心', width: 130 },
  { dataIndex: 'namespaceName', title: '命名空间', width: 150 },
  { dataIndex: 'clientIp', title: '客户端 IP', width: 140 },
  { dataIndex: 'labels', title: '标签' },
  { dataIndex: 'releaseKey', ellipsis: true, title: 'Release Key', width: 210 },
  { dataIndex: 'lastSeenAt', title: '最后心跳', width: 175 },
];

const selectedApp = computed(() => apps.value.find((item) => item.id === filters.appId));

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
    message.warning('请先选择应用和环境');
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
  const optionMap = new Map<string, string>();
  await Promise.all(
    clusters.map(async (cluster) => {
      const [local, shared] = await Promise.all([
        getConfigNamespacesApi(cluster.id),
        getNamespaceLinksApi(cluster.id),
      ]);
      for (const namespace of local.items) optionMap.set(namespace.name, namespace.name);
      for (const link of shared.items)
        optionMap.set(link.namespaceName, `${link.namespaceName}（共享）`);
    }),
  );
  namespaceOptions.value = [...optionMap.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([value, label]) => ({ label, value }));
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
  message.success('令牌已复制');
}

function closeToken() {
  createdToken.value = '';
  tokenOpen.value = false;
}

async function changeStatus(record: ConfigCenterApi.AccessKey, checked: boolean) {
  await setConfigAccessKeyStatusApi(record.id, checked ? 1 : 2);
  message.success(checked ? '令牌已启用' : '令牌已停用');
  await loadKeys();
}

function removeKey(record: ConfigCenterApi.AccessKey) {
  Modal.confirm({
    content: `删除后使用“${record.name}”的客户端将立即无法读取配置。`,
    okButtonProps: { danger: true },
    okText: '删除令牌',
    title: '确认删除',
    async onOk() {
      await deleteConfigAccessKeyApi(record.id);
      message.success('令牌已删除');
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
</script>

<template>
  <div class="access-page p-4">
    <header class="access-toolbar">
      <div class="filters">
        <a-select
          v-model:value="filters.appId"
          allow-clear
          class="app-select"
          placeholder="全部应用"
          :options="apps.map((item) => ({ label: `${item.name} · ${item.appId}`, value: item.id }))"
        />
        <a-select
          v-model:value="filters.environmentId"
          allow-clear
          class="environment-select"
          placeholder="全部环境"
          :options="environments.map((item) => ({ label: item.code, value: item.id }))"
        />
        <a-input-search
          v-if="activeTab === 'instances'"
          v-model:value="instanceFilters.keyword"
          class="instance-search"
          placeholder="IP、Key ID 或命名空间"
          @search="
            () => {
              instanceFilters.page = 1;
              loadInstances();
            }
          "
        />
      </div>
      <div class="actions">
        <a-button v-if="activeTab === 'keys'" type="primary" @click="openCreate">
          <template #icon><IconifyIcon icon="lucide:plus" /></template>创建令牌
        </a-button>
        <a-button :loading="loading" title="刷新" @click="refreshActive">
          <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
        </a-button>
      </div>
    </header>

    <section class="access-content">
      <a-tabs v-model:active-key="activeTab" class="access-tabs">
        <a-tab-pane key="keys" tab="接入令牌">
          <a-table
            :columns="keyColumns"
            :data-source="accessKeys"
            :loading="loading"
            :pagination="false"
            row-key="id"
            size="small"
            :scroll="{ x: 1250 }"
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
                <a-tag v-if="record.namespaceScopes.length === 0" color="blue">全部命名空间</a-tag><a-tag v-for="scope in record.namespaceScopes" v-else :key="scope">
                  {{ scope }}
                </a-tag>
              </template>
              <template v-else-if="column.dataIndex === 'expiresAt'">
                <span
                  :class="{
                    'text-red-500': record.expiresAt && dayjs(record.expiresAt).isBefore(dayjs()),
                  }"
                  >{{ record.expiresAt || '永久有效' }}</span>
              </template>
              <template v-else-if="column.dataIndex === 'lastUsedAt'">
                {{ record.lastUsedAt || '尚未使用' }}
              </template>
              <template v-else-if="column.dataIndex === 'status'">
                <a-switch
                  :checked="record.status === 1"
                  size="small"
                  @change="(checked: boolean) => changeStatus(record, checked)"
                />
              </template>
              <template v-else-if="column.key === 'action'">
                <a-button danger size="small" type="link" @click="removeKey(record)">
                  删除
                </a-button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
        <a-tab-pane key="instances" tab="客户端实例">
          <a-table
            :columns="instanceColumns"
            :data-source="instances"
            :loading="loading"
            :pagination="{
              current: instanceFilters.page,
              pageSize: instanceFilters.pageSize,
              showSizeChanger: true,
              showTotal: (value: number) => `共 ${value} 个实例`,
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
                {{ record.dataCenter || '默认' }}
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
      title="创建接入令牌"
      @ok="createKey"
    >
      <a-form layout="vertical">
        <a-form-item label="应用与环境">
          <a-input
            :value="`${selectedApp?.name || ''} / ${environments.find((item) => item.id === filters.environmentId)?.code || ''}`"
            disabled
          />
        </a-form-item>
        <a-form-item label="令牌名称" required>
          <a-input v-model:value="keyForm.name" placeholder="例如 production-api" />
        </a-form-item>
        <a-form-item label="命名空间范围">
          <a-select
            v-model:value="keyForm.namespaceScopes"
            mode="multiple"
            placeholder="不选择表示全部命名空间"
            :options="namespaceOptions"
          />
        </a-form-item>
        <a-form-item label="有效期">
          <a-date-picker
            v-model:value="keyForm.expiresAt"
            class="w-full"
            show-time
            placeholder="不选择表示永久有效"
          />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      :closable="false"
      :footer="null"
      :mask-closable="false"
      :open="tokenOpen"
      title="接入令牌已创建"
    >
      <a-alert
        class="mb-4"
        message="令牌只显示这一次，关闭后无法再次查看。"
        show-icon
        type="warning"
      />
      <div class="token-box">
        <code>{{ createdToken }}</code><a-button title="复制令牌" type="text" @click="copyToken">
          <template #icon><IconifyIcon icon="lucide:copy" /></template>
        </a-button>
      </div>
      <div class="mt-5 flex justify-end">
        <a-button type="primary" @click="closeToken">我已保存</a-button>
      </div>
    </a-modal>
  </div>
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
