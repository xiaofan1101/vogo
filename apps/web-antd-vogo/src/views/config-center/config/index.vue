<script lang="ts" setup>
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { IconifyIcon } from '@vben/icons';

import { message, Modal } from 'ant-design-vue';

import {
  type ConfigCenterApi,
  deleteConfigAppApi,
  deleteConfigClusterApi,
  deleteConfigEnvironmentApi,
  deleteConfigItemsApi,
  deleteConfigNamespaceApi,
  deleteNamespaceLinkApi,
  exportConfigItemsApi,
  getConfigAppsApi,
  getConfigClustersApi,
  getConfigEnvironmentsApi,
  getConfigItemsApi,
  getConfigItemSyncTargetsApi,
  getConfigNamespacesApi,
  getNamespaceLinksApi,
  getPublicNamespacesApi,
  importConfigItemsApi,
  publishConfigApi,
  saveConfigAppApi,
  saveConfigClusterApi,
  saveConfigEnvironmentApi,
  saveConfigItemApi,
  saveConfigNamespaceApi,
  saveNamespaceLinkApi,
  searchConfigItemsApi,
  syncConfigItemsApi,
} from '#/api/config-center';

defineOptions({ name: 'ConfigCenterConfig' });

const route = useRoute();
const router = useRouter();
const loading = ref(false);
const apps = ref<ConfigCenterApi.App[]>([]);
const environments = ref<ConfigCenterApi.Environment[]>([]);
const clusters = ref<ConfigCenterApi.Cluster[]>([]);
const namespaces = ref<ConfigCenterApi.Namespace[]>([]);
const items = ref<ConfigCenterApi.Item[]>([]);
const links = ref<ConfigCenterApi.NamespaceLink[]>([]);
const selectedAppId = ref<string>();
const selectedEnvironmentId = ref<string>();
const selectedClusterId = ref<string>();
const selectedNamespaceId = ref<string>();
const selectedRowKeys = ref<string[]>([]);
const keyword = ref('');
const searchOpen = ref(false);
const searchResults = ref<ConfigCenterApi.SearchItem[]>([]);
const routeAppId = computed(() => {
  const value = route.query.appId;
  return String((Array.isArray(value) ? value[0] : value) ?? '');
});

const selectedApp = computed(() => apps.value.find((item) => item.id === selectedAppId.value));
const selectedEnvironment = computed(() =>
  environments.value.find((item) => item.id === selectedEnvironmentId.value),
);
const selectedCluster = computed(() =>
  clusters.value.find((item) => item.id === selectedClusterId.value),
);
const selectedNamespace = computed(() =>
  namespaces.value.find((item) => item.id === selectedNamespaceId.value),
);
const namespaceParentLabel = computed(() =>
  [selectedApp.value?.appId, selectedEnvironment.value?.code, selectedCluster.value?.code]
    .filter(Boolean)
    .join(' / '),
);
const hasDraftChanges = computed(
  () =>
    selectedNamespace.value?.hasDraftChanges ??
    items.value.some((item) => item.changeType !== 'none'),
);

const appOpen = ref(false);
const environmentOpen = ref(false);
const clusterOpen = ref(false);
const namespaceOpen = ref(false);
const itemOpen = ref(false);
const publishOpen = ref(false);
const importOpen = ref(false);
const sharedOpen = ref(false);
const syncOpen = ref(false);
const syncTargetsLoading = ref(false);
const saving = ref(false);

const appForm = reactive({ appId: '', description: '', id: '', name: '', owner: '', status: 1 });
const environmentForm = reactive({
  code: '',
  id: '',
  name: '',
  requireApproval: false,
  sort: 0,
  status: 1,
});
const clusterForm = reactive({ code: '', dataCenter: '', id: '', name: '', sort: 0, status: 1 });
const namespaceForm = reactive({
  format: 'properties',
  id: '',
  isPublic: false,
  name: '',
  remark: '',
  status: 1,
});
const itemForm = reactive({
  id: '',
  isSecret: false,
  keepSecret: false,
  key: '',
  remark: '',
  sort: 0,
  status: 1,
  value: '',
  valueType: 'string',
});
const publishForm = reactive({
  comment: '',
  ips: '',
  labelKey: '',
  labelValues: '',
  releaseType: 'normal',
  title: '',
});
const importText = ref('');
const importReplace = ref(false);
const publicNamespaces = ref<ConfigCenterApi.NamespaceLink[]>([]);
const sharedForm = reactive({ namespaceName: '', sourceNamespaceId: '' });
const syncTargets = ref<ConfigCenterApi.ItemSyncTarget[]>([]);
const syncForm = reactive({
  itemRange: 'all' as 'all' | 'selected',
  strategy: 'cover' as 'cover' | 'ignore',
  targetClusterIds: [] as string[],
});

const appColumns = [
  { dataIndex: 'name', title: '应用名称', width: 220 },
  { dataIndex: 'appId', title: '应用编码', width: 210 },
  { dataIndex: 'owner', title: '负责人', width: 150 },
  { dataIndex: 'description', ellipsis: true, title: '说明' },
  { dataIndex: 'createdAt', title: '创建时间', width: 175 },
  { dataIndex: 'status', title: '状态', width: 90 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 230 },
];
const itemColumns = [
  { dataIndex: 'key', title: '配置键', width: 250 },
  { dataIndex: 'value', ellipsis: true, title: '配置值' },
  { dataIndex: 'valueType', title: '类型', width: 100 },
  { dataIndex: 'changeType', title: '变更', width: 90 },
  { dataIndex: 'updatedAt', title: '更新时间', width: 175 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 110 },
];

async function loadApps() {
  const data = await getConfigAppsApi({ page: 1, pageSize: 200 });
  apps.value = data.items;
}

async function loadEnvironments() {
  if (!selectedAppId.value) return void (environments.value = []);
  environments.value = (await getConfigEnvironmentsApi(selectedAppId.value)).items;
  if (!environments.value.some((item) => item.id === selectedEnvironmentId.value))
    selectedEnvironmentId.value = environments.value[0]?.id;
}

async function loadClusters() {
  if (!selectedEnvironmentId.value) return void (clusters.value = []);
  clusters.value = (await getConfigClustersApi(selectedEnvironmentId.value)).items;
  if (!clusters.value.some((item) => item.id === selectedClusterId.value))
    selectedClusterId.value = clusters.value[0]?.id;
}

async function loadNamespaces() {
  if (!selectedClusterId.value) return void (namespaces.value = []);
  namespaces.value = (await getConfigNamespacesApi(selectedClusterId.value)).items;
  links.value = (await getNamespaceLinksApi(selectedClusterId.value)).items;
  if (!namespaces.value.some((item) => item.id === selectedNamespaceId.value))
    selectedNamespaceId.value = namespaces.value[0]?.id;
}

async function loadItems() {
  selectedRowKeys.value = [];
  if (!selectedNamespaceId.value) return void (items.value = []);
  items.value = (await getConfigItemsApi(selectedNamespaceId.value)).items;
}

function clearWorkspace() {
  environments.value = [];
  clusters.value = [];
  namespaces.value = [];
  links.value = [];
  items.value = [];
  selectedEnvironmentId.value = undefined;
  selectedClusterId.value = undefined;
  selectedNamespaceId.value = undefined;
  selectedRowKeys.value = [];
}

async function loadWorkspaceContext() {
  await loadEnvironments();
  await loadClusters();
  await loadNamespaces();
  await loadItems();
}

async function syncWorkspaceFromRoute() {
  const appId = routeAppId.value;
  if (!appId) {
    selectedAppId.value = undefined;
    clearWorkspace();
    return;
  }

  const app = apps.value.find((item) => item.id === appId);
  if (!app) {
    selectedAppId.value = undefined;
    clearWorkspace();
    await router.replace({ name: 'ConfigCenterConfig' });
    return;
  }

  loading.value = true;
  clearWorkspace();
  selectedAppId.value = app.id;
  try {
    await loadWorkspaceContext();
  } finally {
    loading.value = false;
  }
}

async function enterApp(app: ConfigCenterApi.App) {
  if (routeAppId.value === app.id) {
    await syncWorkspaceFromRoute();
    return;
  }
  await router.push({ name: 'ConfigCenterConfig', query: { appId: app.id } });
}

async function showAppList() {
  selectedAppId.value = undefined;
  clearWorkspace();
  if (routeAppId.value) await router.push({ name: 'ConfigCenterConfig' });
}

function appRowProps(record: ConfigCenterApi.App) {
  return {
    class: 'app-table-row',
    onClick: () => enterApp(record),
    onKeydown: (event: KeyboardEvent) => {
      if (event.target !== event.currentTarget) return;
      if (event.key !== 'Enter' && event.key !== ' ') return;
      event.preventDefault();
      enterApp(record);
    },
    tabIndex: 0,
  };
}

async function handleEnvironmentChange(value: number | string) {
  selectedEnvironmentId.value = String(value);
  selectedClusterId.value = undefined;
  selectedNamespaceId.value = undefined;
  clusters.value = [];
  namespaces.value = [];
  links.value = [];
  items.value = [];
  loading.value = true;
  try {
    await loadClusters();
    await loadNamespaces();
    await loadItems();
  } finally {
    loading.value = false;
  }
}

async function handleClusterChange(value: number | string) {
  selectedClusterId.value = String(value);
  selectedNamespaceId.value = undefined;
  namespaces.value = [];
  links.value = [];
  items.value = [];
  loading.value = true;
  try {
    await loadNamespaces();
    await loadItems();
  } finally {
    loading.value = false;
  }
}

async function handleNamespaceChange(namespaceId: string) {
  selectedNamespaceId.value = namespaceId;
  await loadItems();
}

async function refreshAll() {
  loading.value = true;
  try {
    await loadApps();
    await syncWorkspaceFromRoute();
  } finally {
    loading.value = false;
  }
}

function openApp(record?: ConfigCenterApi.App) {
  Object.assign(appForm, {
    appId: record?.appId ?? '',
    description: record?.description ?? '',
    id: record?.id ?? '',
    name: record?.name ?? '',
    owner: record?.owner ?? '',
    status: record?.status ?? 1,
  });
  appOpen.value = true;
}

function openEnvironment(record?: ConfigCenterApi.Environment) {
  Object.assign(environmentForm, {
    code: record?.code ?? '',
    id: record?.id ?? '',
    name: record?.name ?? '',
    requireApproval: record?.requireApproval ?? false,
    sort: record?.sort ?? 0,
    status: record?.status ?? 1,
  });
  environmentOpen.value = true;
}

function openCluster(record?: ConfigCenterApi.Cluster) {
  Object.assign(clusterForm, {
    code: record?.code ?? '',
    dataCenter: record?.dataCenter ?? '',
    id: record?.id ?? '',
    name: record?.name ?? '',
    sort: record?.sort ?? 0,
    status: record?.status ?? 1,
  });
  clusterOpen.value = true;
}

function openNamespace(record?: ConfigCenterApi.Namespace) {
  if (!selectedCluster.value) {
    message.warning('请先选择应用、环境和集群');
    return;
  }
  Object.assign(namespaceForm, {
    format: record?.format ?? 'properties',
    id: record?.id ?? '',
    isPublic: record?.isPublic ?? false,
    name: record?.name ?? '',
    remark: record?.remark ?? '',
    status: record?.status ?? 1,
  });
  namespaceOpen.value = true;
}

function openItem(record?: ConfigCenterApi.Item) {
  Object.assign(itemForm, {
    id: record?.id ?? '',
    isSecret: record?.isSecret ?? false,
    keepSecret: record?.isSecret ?? false,
    key: record?.key ?? (selectedNamespace.value?.format === 'properties' ? '' : 'content'),
    remark: record?.remark ?? '',
    sort: record?.sort ?? 0,
    status: record?.status ?? 1,
    value: '',
    valueType: record?.valueType ?? 'string',
  });
  if (record && !record.isSecret) itemForm.value = record.value;
  itemOpen.value = true;
}

async function withSave(
  action: () => Promise<unknown>,
  close: () => void,
  reload: () => Promise<void>,
) {
  saving.value = true;
  try {
    await action();
    message.success('保存成功');
    close();
    await reload();
  } finally {
    saving.value = false;
  }
}

function confirmDelete(
  content: string,
  action: () => Promise<unknown>,
  reload: () => Promise<void>,
) {
  Modal.confirm({
    content,
    title: '确认删除',
    async onOk() {
      await action();
      message.success('删除成功');
      await reload();
    },
  });
}

function removeApp(record?: ConfigCenterApi.App) {
  const app = record ?? selectedApp.value;
  if (!app) return;
  confirmDelete(
    `确定删除应用“${app.name}”及其全部配置资源吗？`,
    () => deleteConfigAppApi(app.id),
    async () => {
      await loadApps();
      if (selectedAppId.value === app.id) showAppList();
    },
  );
}

function removeEnvironment() {
  if (!selectedEnvironment.value) return;
  confirmDelete(
    `确定删除环境“${selectedEnvironment.value.name}”及其集群和草稿吗？`,
    () => deleteConfigEnvironmentApi(selectedEnvironment.value!.id),
    loadWorkspaceContext,
  );
}

function removeCluster() {
  if (!selectedCluster.value) return;
  confirmDelete(
    `确定删除集群“${selectedCluster.value.name}”及其命名空间草稿吗？`,
    () => deleteConfigClusterApi(selectedCluster.value!.id),
    loadWorkspaceContext,
  );
}

function removeNamespace() {
  if (!selectedNamespace.value) return;
  confirmDelete(
    `确定删除命名空间“${selectedNamespace.value.name}”吗？配置项、发布记录和其他应用的共享关联将一并删除，且无法恢复。`,
    () => deleteConfigNamespaceApi(selectedNamespace.value!.id),
    async () => {
      await loadNamespaces();
      await loadItems();
    },
  );
}

async function saveApp() {
  const creating = !appForm.id;
  saving.value = true;
  try {
    const result = await saveConfigAppApi(appForm);
    message.success('保存成功');
    appOpen.value = false;
    await loadApps();
    if (creating) {
      const app = apps.value.find((item) => item.id === result.id);
      if (app) await enterApp(app);
    }
  } finally {
    saving.value = false;
  }
}

async function saveEnvironment() {
  await withSave(
    () => saveConfigEnvironmentApi({ ...environmentForm, appId: selectedAppId.value }),
    () => (environmentOpen.value = false),
    loadWorkspaceContext,
  );
}

async function saveCluster() {
  await withSave(
    () => saveConfigClusterApi({ ...clusterForm, environmentId: selectedEnvironmentId.value }),
    () => (clusterOpen.value = false),
    loadWorkspaceContext,
  );
}

async function saveNamespace() {
  const clusterId = selectedClusterId.value;
  if (!clusterId) {
    message.warning('请先选择应用、环境和集群');
    return;
  }
  await withSave(
    () =>
      saveConfigNamespaceApi({
        ...namespaceForm,
        clusterId,
      }),
    () => (namespaceOpen.value = false),
    async () => {
      await loadNamespaces();
      await loadItems();
    },
  );
}

async function saveItem() {
  await withSave(
    () =>
      saveConfigItemApi({
        ...itemForm,
        keepSecret: itemForm.keepSecret && !itemForm.value,
        namespaceId: selectedNamespaceId.value,
      }),
    () => (itemOpen.value = false),
    async () => {
      await loadNamespaces();
      await loadItems();
    },
  );
}

async function removeSelectedItems() {
  if (!selectedNamespaceId.value || selectedRowKeys.value.length === 0) return;
  confirmDelete(
    `确定删除选中的 ${selectedRowKeys.value.length} 个配置项吗？`,
    () => deleteConfigItemsApi(selectedNamespaceId.value!, selectedRowKeys.value),
    async () => {
      await loadNamespaces();
      await loadItems();
    },
  );
}

async function openSync() {
  if (!selectedNamespace.value || items.value.length === 0) return;
  Object.assign(syncForm, {
    itemRange: selectedRowKeys.value.length > 0 ? 'selected' : 'all',
    strategy: 'cover',
    targetClusterIds: [],
  });
  syncOpen.value = true;
  syncTargetsLoading.value = true;
  try {
    syncTargets.value = (await getConfigItemSyncTargetsApi(selectedNamespace.value.id)).items;
  } finally {
    syncTargetsLoading.value = false;
  }
}

async function handleSync() {
  if (!selectedNamespace.value) return;
  if (syncForm.targetClusterIds.length === 0) {
    message.warning('请选择至少一个目标环境');
    return;
  }
  if (syncForm.itemRange === 'selected' && selectedRowKeys.value.length === 0) {
    message.warning('请选择要同步的配置项');
    return;
  }
  saving.value = true;
  try {
    const result = await syncConfigItemsApi({
      itemIds: syncForm.itemRange === 'selected' ? selectedRowKeys.value : [],
      sourceNamespaceId: selectedNamespace.value.id,
      strategy: syncForm.strategy,
      targetClusterIds: syncForm.targetClusterIds,
    });
    message.success(
      `已同步到 ${result.targetCount} 个环境，共更新 ${result.changedCount} 项；请切换到目标环境检查后发布`,
    );
    syncOpen.value = false;
  } finally {
    saving.value = false;
  }
}

async function handlePublish() {
  if (!selectedNamespace.value) return;
  const labels: Record<string, string[]> = {};
  if (publishForm.labelKey.trim())
    labels[publishForm.labelKey.trim()] = publishForm.labelValues
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean);
  saving.value = true;
  try {
    const result = await publishConfigApi({
      comment: publishForm.comment,
      expectedDraftVersion: selectedNamespace.value.draftVersion,
      grayRule: {
        ips: publishForm.ips
          .split(/[\n,]/)
          .map((item) => item.trim())
          .filter(Boolean),
        labels,
      },
      namespaceId: selectedNamespace.value.id,
      releaseType: publishForm.releaseType,
      title: publishForm.title,
    });
    message.success(result.status === 'pending' ? '已提交审批' : '发布成功');
    publishOpen.value = false;
    await loadNamespaces();
    await loadItems();
  } finally {
    saving.value = false;
  }
}

async function handleImport() {
  if (!selectedNamespaceId.value) return;
  let parsed: ConfigCenterApi.ImportItem[];
  try {
    parsed = JSON.parse(importText.value);
    if (!Array.isArray(parsed)) throw new TypeError('导入内容必须为数组');
  } catch (error) {
    message.error(error instanceof Error ? error.message : 'JSON 格式错误');
    return;
  }
  const result = await importConfigItemsApi(selectedNamespaceId.value, parsed, importReplace.value);
  message.success(`已导入 ${result.count} 项配置`);
  importOpen.value = false;
  await loadNamespaces();
  await loadItems();
}

async function handleExport() {
  if (!selectedNamespaceId.value) return;
  const data = await exportConfigItemsApi(selectedNamespaceId.value);
  const blob = new Blob([JSON.stringify(data.items, null, 2)], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = `${selectedNamespace.value?.name ?? 'config'}.json`;
  anchor.click();
  URL.revokeObjectURL(url);
}

async function handleSearch() {
  if (!keyword.value.trim()) return;
  const data = await searchConfigItemsApi({
    appId: selectedAppId.value,
    keyword: keyword.value,
    page: 1,
    pageSize: 100,
  });
  searchResults.value = data.items;
  searchOpen.value = true;
}

async function openShared() {
  if (!selectedClusterId.value) return;
  publicNamespaces.value = (await getPublicNamespacesApi(selectedClusterId.value)).items;
  Object.assign(sharedForm, { namespaceName: '', sourceNamespaceId: '' });
  sharedOpen.value = true;
}

async function saveShared() {
  await withSave(
    () =>
      saveNamespaceLinkApi({ ...sharedForm, status: 1, targetClusterId: selectedClusterId.value }),
    () => (sharedOpen.value = false),
    loadNamespaces,
  );
}

watch(routeAppId, syncWorkspaceFromRoute);
onMounted(refreshAll);
</script>

<template>
  <div class="config-workbench p-4">
    <section v-if="!selectedApp" class="app-catalog">
      <header class="catalog-heading">
        <div>
          <h2>配置应用</h2>
          <span>{{ apps.length }} 个应用</span>
        </div>
        <div class="catalog-actions">
          <a-button :loading="loading" title="刷新应用列表" @click="refreshAll">
            <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
</a-button><a-button type="primary" @click="openApp()">
            <template #icon><IconifyIcon icon="lucide:plus" /></template>新建应用
          </a-button>
        </div>
      </header>

      <a-table
        v-if="apps.length > 0 || loading"
        :columns="appColumns"
        :custom-row="appRowProps"
        :data-source="apps"
        :loading="loading"
        :pagination="{ pageSize: 15, showSizeChanger: false }"
        row-key="id"
        :scroll="{ x: 1050 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'name'">
            <strong>{{ record.name }}</strong>
          </template>
          <template v-else-if="column.dataIndex === 'appId'">
            <span class="font-mono">{{ record.appId }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : 'default'">
              {{ record.status === 1 ? '启用' : '停用' }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <div class="app-row-actions">
              <a-button size="small" type="link" @click.stop="enterApp(record)">进入配置</a-button>
              <a-button size="small" type="link" @click.stop="openApp(record)">编辑</a-button>
              <a-button danger size="small" type="link" @click.stop="removeApp(record)">
                删除
              </a-button>
            </div>
          </template>
        </template>
      </a-table>
      <div v-else class="guided-empty app-empty">
        <a-empty description="暂无配置应用">
          <a-button type="primary" @click="openApp()">
            <template #icon><IconifyIcon icon="lucide:plus" /></template>新建第一个应用
          </a-button>
        </a-empty>
      </div>
    </section>

    <section v-else class="app-workspace">
      <header class="workspace-heading">
        <div class="app-identity">
          <a-button title="返回应用列表" type="text" @click="showAppList">
            <template #icon><IconifyIcon icon="lucide:arrow-left" /></template>
          </a-button>
          <div>
            <div class="app-title">
              <h2>{{ selectedApp.name }}</h2>
              <a-tag color="blue">{{ selectedApp.appId }}</a-tag>
            </div>
            <span>{{ selectedApp.owner || '未设置负责人' }}</span>
          </div>
        </div>
        <div class="workspace-actions">
          <a-button title="编辑应用" @click="openApp(selectedApp)">
            <template #icon><IconifyIcon icon="lucide:pencil" /></template>
          </a-button>
          <a-dropdown>
            <a-button>
              <template #icon><IconifyIcon icon="lucide:settings-2" /></template>环境与集群
            </a-button>
            <template #overlay>
              <a-menu>
                <a-menu-item @click="openEnvironment()">新增环境</a-menu-item>
                <a-menu-item
                  :disabled="!selectedEnvironment"
                  @click="openEnvironment(selectedEnvironment)"
                >
                  编辑当前环境
                </a-menu-item>
                <a-menu-item danger :disabled="!selectedEnvironment" @click="removeEnvironment">
                  删除当前环境
                </a-menu-item>
                <a-menu-divider />
                <a-menu-item :disabled="!selectedEnvironment" @click="openCluster()">
                  新增集群
                </a-menu-item>
                <a-menu-item :disabled="!selectedCluster" @click="openCluster(selectedCluster)">
                  编辑当前集群
                </a-menu-item>
                <a-menu-item danger :disabled="!selectedCluster" @click="removeCluster">
                  删除当前集群
                </a-menu-item>
              </a-menu>
            </template>
          </a-dropdown>
          <a-button :loading="loading" title="刷新当前应用" @click="refreshAll">
            <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
          </a-button>
        </div>
      </header>

      <div class="context-toolbar">
        <div class="environment-context">
          <span class="context-label">环境</span>
          <a-segmented
            v-if="environments.length > 0"
            v-model:value="selectedEnvironmentId"
            :options="environments.map((item) => ({ label: item.code, value: item.id }))"
            @change="handleEnvironmentChange"
          />
          <span v-else class="context-missing">未创建</span>
        </div>
        <div class="cluster-context">
          <span class="context-label">集群</span>
          <a-select
            v-model:value="selectedClusterId"
            class="cluster-selector"
            placeholder="选择集群"
            :options="clusters.map((item) => ({ label: item.name, value: item.id }))"
            @change="handleClusterChange"
          />
        </div>
        <a-input-search
          v-model:value="keyword"
          class="search"
          :disabled="!selectedCluster"
          placeholder="搜索配置键或非密文值"
          @search="handleSearch"
        />
        <div class="config-actions">
          <a-button :disabled="!selectedNamespace" title="导出配置" @click="handleExport">
            <template #icon><IconifyIcon icon="lucide:download" /></template>
          </a-button>
          <a-button :disabled="!selectedNamespace" title="导入配置" @click="importOpen = true">
            <template #icon><IconifyIcon icon="lucide:upload" /></template>
          </a-button>
          <a-button :disabled="!selectedNamespace" type="primary" @click="publishOpen = true">
            <template #icon><IconifyIcon icon="lucide:rocket" /></template>发布
          </a-button>
        </div>
      </div>

      <div v-if="!selectedEnvironment" class="guided-empty hierarchy-empty">
        <a-empty description="当前应用还没有环境">
          <a-button type="primary" @click="openEnvironment()">新建环境</a-button>
        </a-empty>
      </div>
      <div v-else-if="!selectedCluster" class="guided-empty hierarchy-empty">
        <a-empty description="当前环境还没有集群">
          <a-button type="primary" @click="openCluster()">新建集群</a-button>
        </a-empty>
      </div>

      <main v-else class="config-main">
        <aside class="namespace-pane">
          <div class="pane-heading">
            <span>命名空间</span>
            <div class="pane-actions">
              <a-button
                size="small"
                title="关联共享命名空间（复用其他应用配置）"
                type="text"
                @click="openShared"
              >
                <template #icon><IconifyIcon icon="lucide:link" /></template>
              </a-button>
              <a-button
                :disabled="!selectedCluster"
                size="small"
                type="link"
                @click="openNamespace()"
              >
                <template #icon><IconifyIcon icon="lucide:plus" /></template>新建命名空间
              </a-button>
            </div>
          </div>
          <div class="namespace-list">
            <button
              v-for="namespace in namespaces"
              :key="namespace.id"
              class="namespace-row"
              :class="{ active: namespace.id === selectedNamespaceId }"
              @click="handleNamespaceChange(namespace.id)"
            >
              <span class="namespace-name">
                <IconifyIcon icon="lucide:file-cog" />{{ namespace.name }}
              </span>
              <span class="namespace-meta">
                v{{ namespace.publishedVersion }}<i v-if="namespace.hasDraftChanges"></i>
              </span>
            </button>
            <button
              v-for="link in links"
              :key="`link-${link.id}`"
              class="namespace-row shared"
              disabled
            >
              <span class="namespace-name">
                <IconifyIcon icon="lucide:link-2" />{{ link.namespaceName }}
              </span>
              <span class="namespace-meta">共享</span>
            </button>
            <div v-if="namespaces.length === 0 && !loading" class="namespace-empty">
              <a-empty description="暂无命名空间">
                <a-button
                  :disabled="!selectedCluster"
                  size="small"
                  type="primary"
                  @click="openNamespace()"
                >
                  新建第一个命名空间
                </a-button>
              </a-empty>
            </div>
          </div>
        </aside>

        <section class="config-content">
          <div v-if="loading && !selectedNamespace" class="workspace-loading">
            <a-spin />
          </div>
          <template v-else-if="selectedNamespace">
            <div class="content-heading">
              <div>
                <div class="title-line">
                  <strong>{{ selectedNamespace.name }}</strong>
                  <a-tag color="blue">{{ selectedNamespace.format }}</a-tag>
                  <a-tag v-if="selectedNamespace.isPublic" color="cyan">共享</a-tag>
                  <a-tag v-if="hasDraftChanges" color="orange">有未发布变更</a-tag>
                </div>
                <span class="content-path">
                  {{ selectedEnvironment.code }} / {{ selectedCluster.code }}
                </span>
              </div>
              <div class="content-actions">
                <a-button
                  size="small"
                  title="编辑命名空间"
                  @click="openNamespace(selectedNamespace)"
                >
                  <template #icon><IconifyIcon icon="lucide:pencil" /></template>
                </a-button>
                <a-button
                  class="delete-namespace-action"
                  danger
                  size="small"
                  @click="removeNamespace"
                >
                  <template #icon><IconifyIcon icon="lucide:file-x-2" /></template>删除命名空间
                </a-button>
                <a-button :disabled="items.length === 0" size="small" @click="openSync">
                  <template #icon><IconifyIcon icon="lucide:copy-check" /></template>同步到环境
                </a-button>
                <a-button size="small" type="primary" @click="openItem()">
                  <template #icon><IconifyIcon icon="lucide:plus" /></template>新增配置
                </a-button>
                <a-button
                  danger
                  :disabled="selectedRowKeys.length === 0"
                  size="small"
                  title="删除选中配置"
                  @click="removeSelectedItems"
                >
                  <template #icon><IconifyIcon icon="lucide:trash-2" /></template>
                </a-button>
              </div>
            </div>
            <a-table
              v-if="items.length > 0 || loading"
              :columns="itemColumns"
              :data-source="items"
              :loading="loading"
              :pagination="false"
              :row-selection="{
                selectedRowKeys,
                onChange: (keys: any[]) => (selectedRowKeys = keys as string[]),
              }"
              row-key="id"
              size="small"
              :scroll="{ x: 900, y: 'calc(100vh - 320px)' }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.dataIndex === 'key'">
                  <span class="font-mono">{{ record.key }}</span>
                  <IconifyIcon
                    v-if="record.isSecret"
                    class="ml-2 text-orange-500"
                    icon="lucide:lock-keyhole"
                  />
                </template>
                <template v-else-if="column.dataIndex === 'value'">
                  <span class="config-value" :class="{ secret: record.isSecret }">
                    {{ record.value || '-' }}
                  </span>
                </template>
                <template v-else-if="column.dataIndex === 'changeType'">
                  <a-tag
                    v-if="record.changeType !== 'none'"
                    :color="record.changeType === 'added' ? 'green' : 'orange'"
                  >
                    {{ record.changeType === 'added' ? '新增' : '修改' }}
                  </a-tag>
                  <span v-else>-</span>
                </template>
                <template v-else-if="column.key === 'action'">
                  <a-button size="small" type="link" @click="openItem(record)">编辑</a-button>
                </template>
              </template>
            </a-table>
            <div v-else class="guided-empty config-empty">
              <a-empty description="暂无配置项">
                <a-button type="primary" @click="openItem()">
                  <template #icon><IconifyIcon icon="lucide:plus" /></template>添加第一条配置
                </a-button>
              </a-empty>
            </div>
          </template>
          <div v-else class="guided-empty config-empty">
            <a-empty description="请先创建命名空间">
              <a-button type="primary" @click="openNamespace()">新建命名空间</a-button>
            </a-empty>
          </div>
        </section>
      </main>
    </section>

    <a-modal
      v-model:open="appOpen"
      :confirm-loading="saving"
      :title="appForm.id ? '编辑应用' : '新增应用'"
      @ok="saveApp"
    >
      <a-form layout="vertical">
        <a-form-item label="应用编码" required>
          <a-input
            v-model:value="appForm.appId"
            :disabled="!!appForm.id"
            placeholder="例如 order-service"
          />
</a-form-item><a-form-item label="应用名称" required>
          <a-input v-model:value="appForm.name" />
</a-form-item><a-form-item label="负责人"><a-input v-model:value="appForm.owner" /></a-form-item><a-form-item label="说明">
          <a-textarea v-model:value="appForm.description" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>
    <a-modal
      v-model:open="environmentOpen"
      :confirm-loading="saving"
      :title="environmentForm.id ? '编辑环境' : '新增环境'"
      @ok="saveEnvironment"
    >
      <a-form layout="vertical">
        <a-form-item label="环境编码" required>
          <a-input
            v-model:value="environmentForm.code"
            :disabled="!!environmentForm.id"
            placeholder="例如 PROD"
          />
</a-form-item><a-form-item label="环境名称" required>
          <a-input v-model:value="environmentForm.name" />
</a-form-item><a-form-item label="发布审批">
          <a-switch v-model:checked="environmentForm.requireApproval" /><span
            class="ml-2 text-gray-500"
            >开启后需由另一名管理员审批</span>
        </a-form-item>
      </a-form>
    </a-modal>
    <a-modal
      v-model:open="clusterOpen"
      :confirm-loading="saving"
      :title="clusterForm.id ? '编辑集群' : '新增集群'"
      @ok="saveCluster"
    >
      <a-form layout="vertical">
        <a-form-item label="集群编码" required>
          <a-input
            v-model:value="clusterForm.code"
            :disabled="!!clusterForm.id"
            placeholder="例如 default"
          />
</a-form-item><a-form-item label="集群名称" required>
          <a-input v-model:value="clusterForm.name" />
</a-form-item><a-form-item label="数据中心">
          <a-input
            v-model:value="clusterForm.dataCenter"
            :disabled="!!clusterForm.id"
            placeholder="可选，例如 ap-southeast-1"
          />
        </a-form-item>
      </a-form>
    </a-modal>
    <a-modal
      v-model:open="namespaceOpen"
      :confirm-loading="saving"
      :title="namespaceForm.id ? '编辑命名空间' : '新增命名空间'"
      @ok="saveNamespace"
    >
      <a-form layout="vertical">
        <a-form-item label="所属位置">
          <a-input :value="namespaceParentLabel" disabled />
</a-form-item><a-form-item label="名称" required>
          <a-input
            v-model:value="namespaceForm.name"
            :disabled="!!namespaceForm.id"
            placeholder="例如 application"
          />
</a-form-item><a-form-item label="格式">
          <a-select
            v-model:value="namespaceForm.format"
            :disabled="!!namespaceForm.id"
            :options="
              ['properties', 'json', 'yaml', 'xml', 'text'].map((value) => ({
                label: value,
                value,
              }))
            "
          />
</a-form-item><a-form-item label="租户内共享">
          <a-switch v-model:checked="namespaceForm.isPublic" /><span class="ml-2 text-gray-500">允许本租户其他应用关联</span>
</a-form-item><a-form-item label="备注">
          <a-textarea v-model:value="namespaceForm.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>
    <a-modal
      v-model:open="itemOpen"
      :confirm-loading="saving"
      :title="itemForm.id ? '编辑配置项' : '新增配置项'"
      width="720px"
      @ok="saveItem"
    >
      <a-form layout="vertical">
        <a-form-item label="配置键" required>
          <a-input
            v-model:value="itemForm.key"
            :disabled="selectedNamespace?.format !== 'properties' || !!itemForm.id"
          />
        </a-form-item>
        <div class="form-grid">
          <a-form-item label="值类型">
            <a-select
              v-model:value="itemForm.valueType"
              :options="
                ['string', 'number', 'boolean', 'json', 'text'].map((value) => ({
                  label: value,
                  value,
                }))
              "
            />
</a-form-item><a-form-item label="敏感配置">
            <a-switch v-model:checked="itemForm.isSecret" /><span class="ml-2 text-gray-500">加密存储</span>
          </a-form-item>
        </div>
        <a-form-item
          label="配置值"
          :extra="itemForm.keepSecret && !itemForm.value ? '留空保持原密文不变' : undefined"
        >
          <a-textarea
            v-model:value="itemForm.value"
            class="font-mono"
            :placeholder="itemForm.isSecret ? '请输入敏感值' : '请输入配置值'"
            :rows="selectedNamespace?.format === 'properties' ? 6 : 14"
          />
</a-form-item><a-form-item label="备注"><a-input v-model:value="itemForm.remark" /></a-form-item>
      </a-form>
    </a-modal>
    <a-modal
      v-model:open="publishOpen"
      :confirm-loading="saving"
      title="发布配置"
      @ok="handlePublish"
    >
      <a-form layout="vertical">
        <a-form-item label="发布标题" required>
          <a-input v-model:value="publishForm.title" />
</a-form-item><a-form-item label="发布方式">
          <a-radio-group v-model:value="publishForm.releaseType" option-type="button">
            <a-radio-button value="normal">全量发布</a-radio-button><a-radio-button
              :disabled="
                !selectedNamespace?.currentReleaseId || selectedNamespace?.currentReleaseId === '0'
              "
              value="gray"
            >
              灰度发布
            </a-radio-button>
          </a-radio-group>
</a-form-item><template v-if="publishForm.releaseType === 'gray'">
          <a-form-item label="客户端 IP">
            <a-textarea
              v-model:value="publishForm.ips"
              :rows="3"
              placeholder="多个 IP 用逗号或换行分隔"
            />
          </a-form-item>
          <div class="form-grid">
            <a-form-item label="标签名">
              <a-input
                v-model:value="publishForm.labelKey"
                placeholder="例如 region"
              />
</a-form-item><a-form-item label="标签值">
              <a-input v-model:value="publishForm.labelValues" placeholder="多个值用逗号分隔" />
            </a-form-item>
          </div>
</template><a-form-item label="发布说明">
          <a-textarea v-model:value="publishForm.comment" :rows="3" />
</a-form-item><a-alert
          v-if="selectedEnvironment?.requireApproval"
          show-icon
          type="warning"
          message="该环境发布后进入待审批，申请人不能审批自己的申请。"
        />
      </a-form>
    </a-modal>
    <a-modal
      v-model:open="syncOpen"
      :body-style="{ maxHeight: 'calc(100vh - 240px)', overflowY: 'auto' }"
      :confirm-loading="saving"
      title="同步配置到其他环境"
      width="680px"
      @ok="handleSync"
    >
      <a-alert
        class="mb-4"
        description="同步只写入目标环境草稿，不会自动发布；敏感配置由服务端直接复制密文，不会返回前端。"
        message="只写入目标环境草稿，不会自动发布"
        show-icon
        type="info"
      />
      <a-form layout="vertical">
        <a-form-item label="源位置">
          <a-input :value="`${namespaceParentLabel} / ${selectedNamespace?.name ?? ''}`" disabled />
        </a-form-item>
        <a-form-item label="目标环境" required>
          <a-spin :spinning="syncTargetsLoading">
            <a-checkbox-group v-model:value="syncForm.targetClusterIds" class="sync-target-list">
              <div
                v-for="target in syncTargets"
                :key="target.environmentId"
                class="sync-target-row"
              >
                <a-checkbox
                  :disabled="!target.available"
                  :value="target.clusterId || `environment-${target.environmentId}`"
                >
                  <span class="sync-target-title">
                    {{ target.environmentCode }} / {{ target.clusterName || target.clusterCode }}
                  </span>
                </a-checkbox>
                <span class="sync-target-detail">
                  <template v-if="target.available">
                    {{
                      target.namespaceExists
                        ? `更新现有 ${selectedNamespace?.name}`
                        : `将自动创建 ${selectedNamespace?.name}`
                    }}
                    <template v-if="target.dataCenter"> · {{ target.dataCenter }}</template>
                  </template>
                  <template v-else>{{ target.unavailableReason }}</template>
                </span>
              </div>
            </a-checkbox-group>
            <a-empty
              v-if="!syncTargetsLoading && syncTargets.length === 0"
              description="当前应用没有其他环境"
            />
          </a-spin>
        </a-form-item>
        <a-form-item label="同步范围">
          <a-radio-group v-model:value="syncForm.itemRange">
            <a-radio value="all">全部配置（{{ items.length }}）</a-radio>
            <a-radio :disabled="selectedRowKeys.length === 0" value="selected">
              已选配置（{{ selectedRowKeys.length }}）
            </a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="同名配置处理">
          <a-radio-group v-model:value="syncForm.strategy">
            <a-radio value="cover">覆盖目标环境中的同名配置</a-radio>
            <a-radio value="ignore">保留目标环境中的同名配置</a-radio>
          </a-radio-group>
        </a-form-item>
      </a-form>
    </a-modal>
    <a-modal v-model:open="importOpen" title="导入配置" @ok="handleImport">
      <a-alert
        class="mb-3"
        message="导入 JSON 数组，密文项必须提供新值；导出文件中的密文值为空。"
        show-icon
        type="info"
      /><a-textarea
        v-model:value="importText"
        class="font-mono"
        :rows="12"
        placeholder="[{&quot;key&quot;:&quot;timeout&quot;,&quot;value&quot;:&quot;3000&quot;,&quot;valueType&quot;:&quot;number&quot;,&quot;isSecret&quot;:false}]"
      /><a-checkbox v-model:checked="importReplace" class="mt-3"> 覆盖同名配置键 </a-checkbox>
    </a-modal>
    <a-modal
      v-model:open="sharedOpen"
      :confirm-loading="saving"
      title="关联共享命名空间"
      @ok="saveShared"
    >
      <a-alert
        class="mb-4"
        description="复用本租户其他应用已发布的共享配置；仅可关联相同环境、集群和数据中心的命名空间，本地同名配置会覆盖共享配置。"
        message="功能说明"
        show-icon
        type="info"
      /><a-form layout="vertical">
        <a-form-item label="源命名空间" required>
          <a-select
            v-model:value="sharedForm.sourceNamespaceId"
            :options="
              publicNamespaces.map((item) => ({
                label: `${item.sourceAppName} / ${item.sourceNamespaceName}`,
                value: item.sourceNamespaceId,
              }))
            "
            @change="
              (value: string) =>
                (sharedForm.namespaceName =
                  publicNamespaces.find((item) => item.sourceNamespaceId === value)
                    ?.namespaceName || '')
            "
          />
</a-form-item><a-form-item label="本地别名" required>
          <a-input v-model:value="sharedForm.namespaceName" />
        </a-form-item>
</a-form><a-divider>已关联</a-divider><a-list size="small" :data-source="links">
        <template #renderItem="{ item }">
          <a-list-item>
            <span>{{ item.namespaceName }} ← {{ item.sourceAppName }}/{{
                item.sourceNamespaceName
              }}</span><a-button
              danger
              size="small"
              type="link"
              @click="
                confirmDelete(
                  '确定取消此共享关联吗？',
                  () => deleteNamespaceLinkApi(item.id),
                  loadNamespaces,
                )
              "
            >
              删除
            </a-button>
          </a-list-item>
        </template>
      </a-list>
    </a-modal>
    <a-modal v-model:open="searchOpen" :footer="null" title="配置搜索" width="900px">
      <a-table
        :columns="[
          { dataIndex: 'appName', title: '应用', width: 130 },
          { dataIndex: 'environment', title: '环境', width: 80 },
          { dataIndex: 'namespace', title: '命名空间', width: 150 },
          { dataIndex: 'key', title: '配置键', width: 210 },
          { dataIndex: 'value', title: '值', ellipsis: true },
        ]"
        :data-source="searchResults"
        :pagination="false"
        row-key="namespaceId"
        size="small"
      />
    </a-modal>
  </div>
</template>

<style scoped>
.config-workbench {
  min-width: 0;
}

.app-catalog,
.app-workspace {
  min-width: 0;
  overflow: hidden;
  background: hsl(var(--card));
  border: 1px solid hsl(var(--border));
  border-radius: 6px;
}

.catalog-heading,
.workspace-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 68px;
  padding: 12px 16px;
}

.catalog-heading h2,
.workspace-heading h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  line-height: 26px;
}

.catalog-heading span,
.app-identity > div > span {
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.catalog-actions,
.workspace-actions,
.app-identity,
.app-title,
.app-row-actions,
.environment-context,
.cluster-context,
.config-actions,
.pane-actions,
.content-actions,
.title-line {
  display: flex;
  gap: 8px;
  align-items: center;
}

.app-row-actions {
  gap: 0;
  white-space: nowrap;
}

.app-catalog :deep(.app-table-row) {
  cursor: pointer;
}

.app-catalog :deep(.app-table-row:focus-visible) {
  outline: 2px solid hsl(var(--primary));
  outline-offset: -2px;
}

.app-identity {
  min-width: 0;
}

.app-title {
  min-width: 0;
}

.app-title h2 {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.guided-empty {
  display: grid;
  place-items: center;
}

.app-empty {
  min-height: calc(100vh - 240px);
}

.context-toolbar {
  display: flex;
  gap: 16px;
  align-items: center;
  min-height: 58px;
  padding: 10px 14px;
  border-top: 1px solid hsl(var(--border));
  border-bottom: 1px solid hsl(var(--border));
}

.context-label {
  font-size: 12px;
  font-weight: 600;
  color: hsl(var(--muted-foreground));
}

.context-missing {
  font-size: 13px;
  color: hsl(var(--muted-foreground));
}

.cluster-selector {
  width: 190px;
}

.search {
  width: 260px;
  margin-left: auto;
}

.hierarchy-empty {
  min-height: calc(100vh - 260px);
}

.config-main {
  display: grid;
  grid-template-columns: 270px minmax(0, 1fr);
  min-height: calc(100vh - 250px);
}

.namespace-pane {
  min-width: 0;
  border-right: 1px solid hsl(var(--border));
}

.pane-heading,
.content-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 55px;
  padding: 10px 14px;
  border-bottom: 1px solid hsl(var(--border));
}

.pane-heading {
  font-weight: 600;
}

.pane-actions {
  min-width: 0;
}

.namespace-list {
  max-height: calc(100vh - 310px);
  padding: 6px;
  overflow-y: auto;
}

.namespace-empty {
  padding: 40px 8px;
}

.namespace-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  min-height: 40px;
  padding: 7px 9px;
  color: inherit;
  text-align: left;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: 4px;
}

.namespace-row:hover {
  background: hsl(var(--accent));
}

.namespace-row.active {
  color: hsl(var(--primary));
  background: hsl(var(--primary) / 10%);
}

.namespace-row.shared {
  cursor: default;
  opacity: 0.72;
}

.namespace-name {
  display: flex;
  gap: 7px;
  align-items: center;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.namespace-meta {
  display: flex;
  gap: 5px;
  align-items: center;
  margin-left: 8px;
  font-size: 12px;
  white-space: nowrap;
}

.namespace-meta i {
  width: 7px;
  height: 7px;
  background: #f59e0b;
  border-radius: 50%;
}

.config-content {
  min-width: 0;
}

.workspace-loading,
.config-empty {
  min-height: calc(100vh - 310px);
}

.content-heading strong {
  font-size: 16px;
}

.content-path {
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.config-value {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  white-space: pre-wrap;
}

.config-value.secret {
  letter-spacing: 1px;
}

.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
}

.sync-target-list {
  display: block;
  max-height: 260px;
  overflow-y: auto;
  border-top: 1px solid hsl(var(--border));
  border-bottom: 1px solid hsl(var(--border));
}

.sync-target-row {
  display: flex;
  flex-direction: column;
  gap: 3px;
  align-items: flex-start;
  min-height: 58px;
  padding: 9px 4px;
  border-bottom: 1px solid hsl(var(--border));
}

.sync-target-row:last-child {
  border-bottom: 0;
}

.sync-target-title {
  font-weight: 500;
}

.sync-target-detail {
  padding-left: 24px;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
  overflow-wrap: anywhere;
}

@media (max-width: 1000px) {
  .workspace-heading,
  .context-toolbar {
    flex-wrap: wrap;
    align-items: stretch;
  }

  .search {
    flex: 1 1 240px;
    width: auto;
    margin-left: 0;
  }

  .config-actions {
    margin-left: auto;
  }

  .config-main {
    grid-template-columns: 1fr;
  }

  .namespace-pane {
    border-right: 0;
    border-bottom: 1px solid hsl(var(--border));
  }

  .namespace-list {
    display: flex;
    max-height: 150px;
    overflow: auto;
  }

  .namespace-empty {
    flex: 1 0 100%;
    padding: 24px 8px;
  }

  .namespace-row {
    flex: 0 0 210px;
  }

  .content-heading {
    gap: 8px;
    align-items: flex-start;
  }

  .content-actions {
    flex-wrap: wrap;
  }

  .workspace-loading,
  .config-empty {
    min-height: 360px;
  }

  .form-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 640px) {
  .config-workbench {
    padding: 8px;
  }

  .catalog-heading,
  .workspace-heading {
    flex-direction: column;
    gap: 12px;
    align-items: stretch;
  }

  .catalog-actions,
  .workspace-actions {
    flex-wrap: wrap;
    justify-content: flex-end;
  }

  .app-title {
    flex-direction: column;
    gap: 4px;
    align-items: flex-start;
  }

  .app-title h2 {
    overflow-wrap: anywhere;
    white-space: normal;
  }

  .context-toolbar {
    flex-direction: column;
    align-items: stretch;
  }

  .environment-context {
    flex-direction: column;
    align-items: flex-start;
    overflow-x: auto;
  }

  .cluster-context {
    flex-direction: column;
    align-items: flex-start;
  }

  .cluster-selector,
  .search {
    flex: none;
    width: 100%;
  }

  .config-actions {
    justify-content: flex-end;
    margin-left: 0;
  }

  .pane-heading,
  .content-heading {
    flex-direction: column;
    align-items: flex-start;
  }

  .pane-actions,
  .content-actions {
    justify-content: flex-end;
    width: 100%;
  }
}
</style>
