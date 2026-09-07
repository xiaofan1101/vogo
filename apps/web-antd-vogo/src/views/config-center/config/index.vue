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
  setConfigAppStatusApi,
  setConfigItemStatusApi,
  syncConfigItemsApi,
} from '#/api/config-center';
import BusinessDataView from '#/components/business-data-view.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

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

const appColumns = computed(() => [
  { dataIndex: 'name', title: $t('config-center.config.applicationName'), width: 220 },
  { dataIndex: 'appId', title: $t('config-center.config.applicationCode'), width: 210 },
  { dataIndex: 'owner', title: $t('config-center.config.owner'), width: 150 },
  {
    dataIndex: 'description',
    ellipsis: true,
    title: $t('config-center.common.description'),
    width: 280,
  },
  { dataIndex: 'status', title: $t('config-center.common.status'), width: 90 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('config-center.common.actions'), width: 230 },
]);
const itemColumns = computed(() => [
  { dataIndex: 'key', title: $t('config-center.config.configKey'), width: 250 },
  {
    dataIndex: 'value',
    ellipsis: true,
    title: $t('config-center.config.configValue'),
    width: 320,
  },
  { dataIndex: 'valueType', title: $t('config-center.common.type'), width: 100 },
  { dataIndex: 'changeType', title: $t('config-center.common.change'), width: 90 },
  { dataIndex: 'status', title: $t('config-center.common.status'), width: 90 },
  { dataIndex: 'sort', title: $t('config-center.common.sort'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('config-center.common.actions'), width: 110 },
]);
const searchColumns = computed(() => [
  { dataIndex: 'appName', title: $t('config-center.common.application'), width: 130 },
  { dataIndex: 'environment', title: $t('config-center.common.environment'), width: 80 },
  { dataIndex: 'namespace', title: $t('config-center.common.namespace'), width: 150 },
  { dataIndex: 'key', title: $t('config-center.config.configKey'), width: 210 },
  { dataIndex: 'value', title: $t('config-center.common.value'), ellipsis: true, width: 320 },
]);

const {
  clearSelection: clearAppBatchSelection,
  handleBatchDelete: handleAppBatchDelete,
  handleBatchStatus: handleAppBatchStatus,
  loadingAction: appBatchLoadingAction,
  rowSelection: appBatchRowSelection,
  selectedRowKeys: appBatchSelectedRowKeys,
} = useTableBatchSelection<ConfigCenterApi.App>({
  deleteRequest: deleteConfigAppApi,
  onSuccess: loadApps,
  statusRequest: (ids, enabled) => setConfigAppStatusApi(ids, enabled ? 1 : 2),
});

const {
  clearSelection: clearItemBatchSelection,
  handleBatchDelete: handleItemBatchDelete,
  handleBatchStatus: handleItemBatchStatus,
  loadingAction: itemBatchLoadingAction,
  rowSelection: itemBatchRowSelection,
  selectedIds: selectedItemIds,
  selectedRowKeys,
} = useTableBatchSelection<ConfigCenterApi.Item>({
  deleteRequest: async (ids) => {
    if (!selectedNamespaceId.value) return;
    await deleteConfigItemsApi(selectedNamespaceId.value, ids);
  },
  onSuccess: async () => {
    await Promise.all([loadNamespaces(), loadItems()]);
  },
  statusRequest: (ids, enabled) => setConfigItemStatusApi(ids, enabled ? 1 : 2),
});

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
  clearItemBatchSelection();
  if (!selectedNamespaceId.value) return void (items.value = []);
  items.value = (await getConfigItemsApi(selectedNamespaceId.value)).items;
}

async function changeAppStatus(record: ConfigCenterApi.App, checked: boolean) {
  await setConfigAppStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('operations.common.operationSuccess'));
}

async function changeItemStatus(record: ConfigCenterApi.Item, checked: boolean) {
  await setConfigItemStatusApi([record.id], checked ? 1 : 2);
  await Promise.all([loadNamespaces(), loadItems()]);
  message.success($t('operations.common.operationSuccess'));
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
  clearItemBatchSelection();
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
    message.warning($t('config-center.config.selectContext'));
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
    message.success($t('config-center.common.saveSuccess'));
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
    title: $t('config-center.common.confirmDelete'),
    async onOk() {
      await action();
      message.success($t('config-center.common.deleteSuccess'));
      await reload();
    },
  });
}

function removeApp(record?: ConfigCenterApi.App) {
  const app = record ?? selectedApp.value;
  if (!app) return;
  confirmDelete(
    $t('config-center.config.deleteApplicationConfirm', { name: app.name }),
    () => deleteConfigAppApi([app.id]),
    async () => {
      await loadApps();
      if (selectedAppId.value === app.id) showAppList();
    },
  );
}

function removeEnvironment() {
  if (!selectedEnvironment.value) return;
  confirmDelete(
    $t('config-center.config.deleteEnvironmentConfirm', {
      name: selectedEnvironment.value.name,
    }),
    () => deleteConfigEnvironmentApi(selectedEnvironment.value!.id),
    loadWorkspaceContext,
  );
}

function removeCluster() {
  if (!selectedCluster.value) return;
  confirmDelete(
    $t('config-center.config.deleteClusterConfirm', { name: selectedCluster.value.name }),
    () => deleteConfigClusterApi(selectedCluster.value!.id),
    loadWorkspaceContext,
  );
}

function removeNamespace() {
  if (!selectedNamespace.value) return;
  confirmDelete(
    $t('config-center.config.deleteNamespaceConfirm', {
      name: selectedNamespace.value.name,
    }),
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
    message.success($t('config-center.common.saveSuccess'));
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
    message.warning($t('config-center.config.selectContext'));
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
    message.warning($t('config-center.config.selectTargetEnvironment'));
    return;
  }
  if (syncForm.itemRange === 'selected' && selectedRowKeys.value.length === 0) {
    message.warning($t('config-center.config.selectSyncItems'));
    return;
  }
  saving.value = true;
  try {
    const result = await syncConfigItemsApi({
      itemIds: syncForm.itemRange === 'selected' ? selectedItemIds.value : [],
      sourceNamespaceId: selectedNamespace.value.id,
      strategy: syncForm.strategy,
      targetClusterIds: syncForm.targetClusterIds,
    });
    message.success(
      $t('config-center.config.syncSuccess', {
        changed: result.changedCount,
        targets: result.targetCount,
      }),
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
    message.success(
      result.status === 'pending'
        ? $t('config-center.config.submittedForApproval')
        : $t('config-center.config.publishSuccess'),
    );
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
    if (!Array.isArray(parsed)) {
      throw new TypeError($t('config-center.config.importArrayRequired'));
    }
  } catch (error) {
    message.error(error instanceof Error ? error.message : $t('config-center.config.invalidJson'));
    return;
  }
  const result = await importConfigItemsApi(selectedNamespaceId.value, parsed, importReplace.value);
  message.success($t('config-center.config.importSuccess', { total: result.count }));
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

function handleDataViewChange() {
  clearAppBatchSelection();
  clearItemBatchSelection();
}

useFieldAccess('config-center:app');
</script>

<template>
  <BusinessDataView
    :title="
      selectedApp ? $t('navigation.ConfigCenterConfig') : $t('config-center.config.applications')
    "
    resource="config-center:app"
    :resources="[
      'config-center:app',
      'config-center:environment',
      'config-center:cluster',
      'config-center:namespace',
      'config-center:link',
      'config-center:item',
    ]"
    @restored="refreshAll"
    @change="handleDataViewChange"
  >
    <div class="config-workbench px-5 py-4">
      <section v-if="!selectedApp" class="app-catalog">
        <ListPageToolbar class="mb-4">
          <template #search>
            <div>
              <span>{{ $t('config-center.config.applicationTotal', { total: apps.length }) }}</span>
            </div>
          </template>
          <template #actions>
            <TableBatchActions
              allow-delete
              allow-status
              delete-access-code="config-center:app:manage"
              :loading-action="appBatchLoadingAction"
              :selected-count="appBatchSelectedRowKeys.length"
              status-access-code="config-center:app:manage"
              @clear="clearAppBatchSelection"
              @delete="handleAppBatchDelete"
              @disable="handleAppBatchStatus(false)"
              @enable="handleAppBatchStatus(true)"
            />
            <div class="catalog-actions">
              <a-button
                :loading="loading"
                :title="$t('config-center.config.refreshApplications')"
                @click="refreshAll"
              >
                <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
</a-button><a-button type="primary" @click="openApp()">
                <template #icon><IconifyIcon icon="lucide:plus" /></template>{{ $t('config-center.config.createApplication') }}
              </a-button>
            </div>
          </template>
        </ListPageToolbar>

        <a-table
          v-if="apps.length > 0 || loading"
          :columns="appColumns"
          :custom-row="appRowProps"
          :data-source="apps"
          :loading="loading"
          :pagination="{ pageSize: 15, showSizeChanger: false }"
          :row-selection="appBatchRowSelection"
          row-key="id"
          :scroll="{ x: 'max-content' }"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'name'">
              <strong>{{ record.name }}</strong>
            </template>
            <template v-else-if="column.dataIndex === 'appId'">
              <span class="font-mono">{{ record.appId }}</span>
            </template>
            <template v-else-if="column.dataIndex === 'status'">
              <TableStatusSwitch
                v-access:code="'config-center:app:manage'"
                :checked="record.status === 1"
                :request="(checked: boolean) => changeAppStatus(record, checked)"
              />
            </template>
            <template v-else-if="column.key === 'action'">
              <div class="app-row-actions">
                <a-button size="small" type="link" @click.stop="enterApp(record)">
                  {{ $t('config-center.config.enterConfiguration') }}
                </a-button>
                <a-button size="small" type="link" @click.stop="openApp(record)">
                  {{ $t('config-center.common.edit') }}
                </a-button>
                <a-button danger size="small" type="link" @click.stop="removeApp(record)">
                  {{ $t('config-center.common.delete') }}
                </a-button>
              </div>
            </template>
          </template>
        </a-table>
        <div v-else class="guided-empty app-empty">
          <a-empty :description="$t('config-center.config.noApplications')">
            <a-button type="primary" @click="openApp()">
              <template #icon><IconifyIcon icon="lucide:plus" /></template>{{ $t('config-center.config.createFirstApplication') }}
            </a-button>
          </a-empty>
        </div>
      </section>

      <section v-else class="app-workspace">
        <header class="workspace-heading">
          <div class="app-identity">
            <a-button
              :title="$t('config-center.config.backToApplications')"
              type="text"
              @click="showAppList"
            >
              <template #icon><IconifyIcon icon="lucide:arrow-left" /></template>
            </a-button>
            <div>
              <div class="app-title">
                <h2>{{ selectedApp.name }}</h2>
                <a-tag color="blue">{{ selectedApp.appId }}</a-tag>
              </div>
              <span>{{ selectedApp.owner || $t('config-center.config.ownerNotSet') }}</span>
            </div>
          </div>
          <div class="workspace-actions">
            <a-button
              :title="$t('config-center.config.editApplication')"
              @click="openApp(selectedApp)"
            >
              <template #icon><IconifyIcon icon="lucide:pencil" /></template>
            </a-button>
            <a-dropdown>
              <a-button>
                <template #icon><IconifyIcon icon="lucide:settings-2" /></template>{{ $t('config-center.config.environmentsClusters') }}
              </a-button>
              <template #overlay>
                <a-menu>
                  <a-menu-item @click="openEnvironment()">
                    {{ $t('config-center.config.createEnvironment') }}
                  </a-menu-item>
                  <a-menu-item
                    :disabled="!selectedEnvironment"
                    @click="openEnvironment(selectedEnvironment)"
                  >
                    {{ $t('config-center.config.editCurrentEnvironment') }}
                  </a-menu-item>
                  <a-menu-item danger :disabled="!selectedEnvironment" @click="removeEnvironment">
                    {{ $t('config-center.config.deleteCurrentEnvironment') }}
                  </a-menu-item>
                  <a-menu-divider />
                  <a-menu-item :disabled="!selectedEnvironment" @click="openCluster()">
                    {{ $t('config-center.config.createCluster') }}
                  </a-menu-item>
                  <a-menu-item :disabled="!selectedCluster" @click="openCluster(selectedCluster)">
                    {{ $t('config-center.config.editCurrentCluster') }}
                  </a-menu-item>
                  <a-menu-item danger :disabled="!selectedCluster" @click="removeCluster">
                    {{ $t('config-center.config.deleteCurrentCluster') }}
                  </a-menu-item>
                </a-menu>
              </template>
            </a-dropdown>
            <a-button
              :loading="loading"
              :title="$t('config-center.config.refreshCurrentApplication')"
              @click="refreshAll"
            >
              <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
            </a-button>
          </div>
        </header>

        <div class="context-toolbar">
          <div class="environment-context">
            <span class="context-label">{{ $t('config-center.common.environment') }}</span>
            <a-segmented
              v-if="environments.length > 0"
              v-model:value="selectedEnvironmentId"
              :options="environments.map((item) => ({ label: item.code, value: item.id }))"
              @change="handleEnvironmentChange"
            />
            <span v-else class="context-missing">{{ $t('config-center.common.notCreated') }}</span>
          </div>
          <div class="cluster-context">
            <span class="context-label">{{ $t('config-center.common.cluster') }}</span>
            <a-select
              v-model:value="selectedClusterId"
              class="cluster-selector"
              :placeholder="$t('config-center.config.selectCluster')"
              :options="clusters.map((item) => ({ label: item.name, value: item.id }))"
              @change="handleClusterChange"
            />
          </div>
          <a-input-search
            v-model:value="keyword"
            class="search"
            :disabled="!selectedCluster"
            :placeholder="$t('config-center.config.searchPlaceholder')"
            @search="handleSearch"
          />
          <div class="config-actions">
            <a-button
              :disabled="!selectedNamespace"
              :title="$t('config-center.config.exportConfiguration')"
              @click="handleExport"
            >
              <template #icon><IconifyIcon icon="lucide:download" /></template>
            </a-button>
            <a-button
              :disabled="!selectedNamespace"
              :title="$t('config-center.config.importConfiguration')"
              @click="importOpen = true"
            >
              <template #icon><IconifyIcon icon="lucide:upload" /></template>
            </a-button>
            <a-button :disabled="!selectedNamespace" type="primary" @click="publishOpen = true">
              <template #icon><IconifyIcon icon="lucide:rocket" /></template>{{ $t('config-center.config.publish') }}
            </a-button>
          </div>
        </div>

        <div v-if="!selectedEnvironment" class="guided-empty hierarchy-empty">
          <a-empty :description="$t('config-center.config.noEnvironments')">
            <a-button type="primary" @click="openEnvironment()">
              {{ $t('config-center.config.createEnvironment') }}
            </a-button>
          </a-empty>
        </div>
        <div v-else-if="!selectedCluster" class="guided-empty hierarchy-empty">
          <a-empty :description="$t('config-center.config.noClusters')">
            <a-button type="primary" @click="openCluster()">
              {{ $t('config-center.config.createCluster') }}
            </a-button>
          </a-empty>
        </div>

        <main v-else class="config-main">
          <aside class="namespace-pane">
            <div class="pane-heading">
              <span>{{ $t('config-center.common.namespace') }}</span>
              <div class="pane-actions">
                <a-button
                  size="small"
                  :title="$t('config-center.config.linkSharedNamespaceTip')"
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
                  <template #icon><IconifyIcon icon="lucide:plus" /></template>{{ $t('config-center.config.createNamespace') }}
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
                <span class="namespace-meta">{{ $t('config-center.common.shared') }}</span>
              </button>
              <div v-if="namespaces.length === 0 && !loading" class="namespace-empty">
                <a-empty :description="$t('config-center.config.noNamespaces')">
                  <a-button
                    :disabled="!selectedCluster"
                    size="small"
                    type="primary"
                    @click="openNamespace()"
                  >
                    {{ $t('config-center.config.createFirstNamespace') }}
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
              <ListPageToolbar class="mb-4">
                <template #search>
                  <div>
                    <div class="title-line">
                      <strong>{{ selectedNamespace.name }}</strong>
                      <a-tag color="blue">{{ selectedNamespace.format }}</a-tag>
                      <a-tag v-if="selectedNamespace.isPublic" color="cyan">
                        {{ $t('config-center.common.shared') }}
                      </a-tag>
                      <a-tag v-if="hasDraftChanges" color="orange">
                        {{ $t('config-center.config.unpublishedChanges') }}
                      </a-tag>
                    </div>
                    <span class="content-path">
                      {{ selectedEnvironment.code }} / {{ selectedCluster.code }}
                    </span>
                  </div>
                </template>
                <template #actions>
                  <TableBatchActions
                    allow-delete
                    allow-status
                    delete-access-code="config-center:item:edit"
                    :loading-action="itemBatchLoadingAction"
                    :selected-count="selectedRowKeys.length"
                    status-access-code="config-center:item:edit"
                    @clear="clearItemBatchSelection"
                    @delete="handleItemBatchDelete"
                    @disable="handleItemBatchStatus(false)"
                    @enable="handleItemBatchStatus(true)"
                  />
                  <div class="content-actions">
                    <a-button
                      size="small"
                      :title="$t('config-center.config.editNamespace')"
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
                      <template #icon><IconifyIcon icon="lucide:file-x-2" /></template>{{ $t('config-center.config.deleteNamespace') }}
                    </a-button>
                    <a-button :disabled="items.length === 0" size="small" @click="openSync">
                      <template #icon><IconifyIcon icon="lucide:copy-check" /></template>{{ $t('config-center.config.syncToEnvironment') }}
                    </a-button>
                    <a-button size="small" type="primary" @click="openItem()">
                      <template #icon><IconifyIcon icon="lucide:plus" /></template>{{ $t('config-center.config.createConfig') }}
                    </a-button>
                  </div>
                </template>
              </ListPageToolbar>

              <a-table
                v-if="items.length > 0 || loading"
                :columns="itemColumns"
                data-field-resource="config-center:item"
                :data-source="items"
                :loading="loading"
                :pagination="false"
                :row-selection="itemBatchRowSelection"
                row-key="id"
                size="small"
                :scroll="{ x: 'max-content', y: 'calc(100vh - 320px)' }"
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
                      {{
                        record.changeType === 'added'
                          ? $t('config-center.common.added')
                          : $t('config-center.common.modified')
                      }}
                    </a-tag>
                    <span v-else>-</span>
                  </template>
                  <template v-else-if="column.dataIndex === 'status'">
                    <TableStatusSwitch
                      v-access:code="'config-center:item:edit'"
                      :checked="record.status === 1"
                      :request="(checked: boolean) => changeItemStatus(record, checked)"
                    />
                  </template>
                  <template v-else-if="column.key === 'action'">
                    <a-button size="small" type="link" @click="openItem(record)">
                      {{ $t('config-center.common.edit') }}
                    </a-button>
                  </template>
                </template>
              </a-table>
              <div v-else class="guided-empty config-empty">
                <a-empty :description="$t('config-center.config.noConfigItems')">
                  <a-button type="primary" @click="openItem()">
                    <template #icon><IconifyIcon icon="lucide:plus" /></template>{{ $t('config-center.config.addFirstConfig') }}
                  </a-button>
                </a-empty>
              </div>
            </template>
            <div v-else class="guided-empty config-empty">
              <a-empty :description="$t('config-center.config.createNamespaceFirst')">
                <a-button type="primary" @click="openNamespace()">
                  {{ $t('config-center.config.createNamespace') }}
                </a-button>
              </a-empty>
            </div>
          </section>
        </main>
      </section>

      <a-modal
        v-model:open="appOpen"
        :confirm-loading="saving"
        :title="
          appForm.id
            ? $t('config-center.config.editApplication')
            : $t('config-center.config.createApplication')
        "
        @ok="saveApp"
      >
        <a-form layout="vertical">
          <a-form-item
            :label="$t('config-center.config.applicationCode')"
            required
            data-field="appId"
            data-field-resource="config-center:app"
          >
            <a-input
              v-model:value="appForm.appId"
              :disabled="!!appForm.id"
              :placeholder="$t('config-center.config.applicationCodePlaceholder')"
            />
</a-form-item><a-form-item
            :label="$t('config-center.config.applicationName')"
            required
            data-field="name"
            data-field-resource="config-center:app"
          >
            <a-input v-model:value="appForm.name" />
</a-form-item><a-form-item
            :label="$t('config-center.config.owner')"
            data-field="owner"
            data-field-resource="config-center:app"
          >
            <a-input v-model:value="appForm.owner" />
</a-form-item><a-form-item
            :label="$t('config-center.common.description')"
            data-field="description"
            data-field-resource="config-center:app"
          >
            <a-textarea v-model:value="appForm.description" :rows="3" />
          </a-form-item>
        </a-form>
      </a-modal>
      <a-modal
        v-model:open="environmentOpen"
        :confirm-loading="saving"
        :title="
          environmentForm.id
            ? $t('config-center.config.editEnvironment')
            : $t('config-center.config.createEnvironment')
        "
        @ok="saveEnvironment"
      >
        <a-form layout="vertical">
          <a-form-item
            :label="$t('config-center.config.environmentCode')"
            required
            data-field="code"
            data-field-resource="config-center:environment"
          >
            <a-input
              v-model:value="environmentForm.code"
              :disabled="!!environmentForm.id"
              :placeholder="$t('config-center.config.environmentCodePlaceholder')"
            />
</a-form-item><a-form-item
            :label="$t('config-center.config.environmentName')"
            required
            data-field="name"
            data-field-resource="config-center:environment"
          >
            <a-input v-model:value="environmentForm.name" />
</a-form-item><a-form-item
            :label="$t('config-center.config.releaseApproval')"
            data-field="requireApproval"
            data-field-resource="config-center:environment"
          >
            <a-switch v-model:checked="environmentForm.requireApproval" /><span
              class="ml-2 text-gray-500"
              >{{ $t('config-center.config.releaseApprovalTip') }}</span>
          </a-form-item>
        </a-form>
      </a-modal>
      <a-modal
        v-model:open="clusterOpen"
        :confirm-loading="saving"
        :title="
          clusterForm.id
            ? $t('config-center.config.editCluster')
            : $t('config-center.config.createCluster')
        "
        @ok="saveCluster"
      >
        <a-form layout="vertical">
          <a-form-item
            :label="$t('config-center.config.clusterCode')"
            required
            data-field="code"
            data-field-resource="config-center:cluster"
          >
            <a-input
              v-model:value="clusterForm.code"
              :disabled="!!clusterForm.id"
              :placeholder="$t('config-center.config.clusterCodePlaceholder')"
            />
</a-form-item><a-form-item
            :label="$t('config-center.config.clusterName')"
            required
            data-field="name"
            data-field-resource="config-center:cluster"
          >
            <a-input v-model:value="clusterForm.name" />
</a-form-item><a-form-item
            :label="$t('config-center.common.dataCenter')"
            data-field="dataCenter"
            data-field-resource="config-center:cluster"
          >
            <a-input
              v-model:value="clusterForm.dataCenter"
              :disabled="!!clusterForm.id"
              :placeholder="$t('config-center.config.dataCenterPlaceholder')"
            />
          </a-form-item>
        </a-form>
      </a-modal>
      <a-modal
        v-model:open="namespaceOpen"
        :confirm-loading="saving"
        :title="
          namespaceForm.id
            ? $t('config-center.config.editNamespace')
            : $t('config-center.config.createNamespace')
        "
        @ok="saveNamespace"
      >
        <a-form layout="vertical">
          <a-form-item :label="$t('config-center.config.location')">
            <a-input :value="namespaceParentLabel" disabled />
</a-form-item><a-form-item
            :label="$t('config-center.common.name')"
            required
            data-field="name"
            data-field-resource="config-center:namespace"
          >
            <a-input
              v-model:value="namespaceForm.name"
              :disabled="!!namespaceForm.id"
              :placeholder="$t('config-center.config.namespaceNamePlaceholder')"
            />
</a-form-item><a-form-item
            :label="$t('config-center.config.format')"
            data-field="format"
            data-field-resource="config-center:namespace"
          >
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
</a-form-item><a-form-item
            :label="$t('config-center.config.tenantShared')"
            data-field="isPublic"
            data-field-resource="config-center:namespace"
          >
            <a-switch v-model:checked="namespaceForm.isPublic" /><span class="ml-2 text-gray-500">{{
              $t('config-center.config.tenantSharedTip')
            }}</span>
</a-form-item><a-form-item
            :label="$t('config-center.common.remark')"
            data-field="remark"
            data-field-resource="config-center:namespace"
          >
            <a-textarea v-model:value="namespaceForm.remark" :rows="3" />
          </a-form-item>
        </a-form>
      </a-modal>
      <a-modal
        v-model:open="itemOpen"
        :confirm-loading="saving"
        :title="
          itemForm.id
            ? $t('config-center.config.editConfigItem')
            : $t('config-center.config.createConfigItem')
        "
        width="720px"
        @ok="saveItem"
      >
        <a-form layout="vertical">
          <a-form-item
            :label="$t('config-center.config.configKey')"
            required
            data-field="key"
            data-field-resource="config-center:item"
          >
            <a-input
              v-model:value="itemForm.key"
              :disabled="selectedNamespace?.format !== 'properties' || !!itemForm.id"
            />
          </a-form-item>
          <div class="form-grid">
            <a-form-item
              :label="$t('config-center.config.valueType')"
              data-field="valueType"
              data-field-resource="config-center:item"
            >
              <a-select
                v-model:value="itemForm.valueType"
                :options="
                  ['string', 'number', 'boolean', 'json', 'text'].map((value) => ({
                    label: value,
                    value,
                  }))
                "
              />
</a-form-item><a-form-item
              :label="$t('config-center.config.secretConfig')"
              data-field="isSecret"
              data-field-resource="config-center:item"
            >
              <a-switch v-model:checked="itemForm.isSecret" /><span class="ml-2 text-gray-500">{{
                $t('config-center.config.encryptedStorage')
              }}</span>
            </a-form-item>
          </div>
          <a-form-item
            :label="$t('config-center.config.configValue')"
            :extra="
              itemForm.keepSecret && !itemForm.value
                ? $t('config-center.config.keepSecretTip')
                : undefined
            "
            data-field="value"
            data-field-resource="config-center:item"
          >
            <a-textarea
              v-model:value="itemForm.value"
              class="font-mono"
              :placeholder="
                itemForm.isSecret
                  ? $t('config-center.config.secretValuePlaceholder')
                  : $t('config-center.config.valuePlaceholder')
              "
              :rows="selectedNamespace?.format === 'properties' ? 6 : 14"
            />
</a-form-item><a-form-item
            :label="$t('config-center.common.remark')"
            data-field="remark"
            data-field-resource="config-center:item"
          >
            <a-input v-model:value="itemForm.remark" />
          </a-form-item>
        </a-form>
      </a-modal>
      <a-modal
        v-model:open="publishOpen"
        :confirm-loading="saving"
        :title="$t('config-center.config.publishConfiguration')"
        @ok="handlePublish"
      >
        <a-form layout="vertical">
          <a-form-item :label="$t('config-center.config.releaseTitle')" required>
            <a-input v-model:value="publishForm.title" />
</a-form-item><a-form-item :label="$t('config-center.config.releaseMethod')">
            <a-radio-group v-model:value="publishForm.releaseType" option-type="button">
              <a-radio-button value="normal">
                {{ $t('config-center.config.fullRelease') }}
</a-radio-button><a-radio-button
                :disabled="
                  !selectedNamespace?.currentReleaseId ||
                  selectedNamespace?.currentReleaseId === '0'
                "
                value="gray"
              >
                {{ $t('config-center.config.grayRelease') }}
              </a-radio-button>
            </a-radio-group>
</a-form-item><template v-if="publishForm.releaseType === 'gray'">
            <a-form-item :label="$t('config-center.common.clientIp')">
              <a-textarea
                v-model:value="publishForm.ips"
                :rows="3"
                :placeholder="$t('config-center.config.clientIpPlaceholder')"
              />
            </a-form-item>
            <div class="form-grid">
              <a-form-item :label="$t('config-center.config.labelName')">
                <a-input
                  v-model:value="publishForm.labelKey"
                  :placeholder="$t('config-center.config.labelNamePlaceholder')"
                />
</a-form-item><a-form-item :label="$t('config-center.config.labelValue')">
                <a-input
                  v-model:value="publishForm.labelValues"
                  :placeholder="$t('config-center.config.labelValuesPlaceholder')"
                />
              </a-form-item>
            </div>
          </template>
          <a-form-item :label="$t('config-center.releases.releaseNotes')">
            <a-textarea v-model:value="publishForm.comment" :rows="3" />
</a-form-item><a-alert
            v-if="selectedEnvironment?.requireApproval"
            show-icon
            type="warning"
            :message="$t('config-center.config.approvalRequiredTip')"
          />
        </a-form>
      </a-modal>
      <a-modal
        v-model:open="syncOpen"
        :body-style="{ maxHeight: 'calc(100vh - 240px)', overflowY: 'auto' }"
        :confirm-loading="saving"
        :title="$t('config-center.config.syncConfiguration')"
        width="680px"
        @ok="handleSync"
      >
        <a-alert
          class="mb-4"
          :description="$t('config-center.config.syncDescription')"
          :message="$t('config-center.config.syncDraftOnly')"
          show-icon
          type="info"
        />
        <a-form layout="vertical">
          <a-form-item :label="$t('config-center.config.sourceLocation')">
            <a-input
              :value="`${namespaceParentLabel} / ${selectedNamespace?.name ?? ''}`"
              disabled
            />
          </a-form-item>
          <a-form-item :label="$t('config-center.config.targetEnvironment')" required>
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
                          ? $t('config-center.config.updateExistingNamespace', {
                              name: selectedNamespace?.name,
                            })
                          : $t('config-center.config.createNamespaceAutomatically', {
                              name: selectedNamespace?.name,
                            })
                      }}
                      <template v-if="target.dataCenter"> · {{ target.dataCenter }}</template>
                    </template>
                    <template v-else>{{ target.unavailableReason }}</template>
                  </span>
                </div>
              </a-checkbox-group>
              <a-empty
                v-if="!syncTargetsLoading && syncTargets.length === 0"
                :description="$t('config-center.config.noOtherEnvironments')"
              />
            </a-spin>
          </a-form-item>
          <a-form-item :label="$t('config-center.config.syncScope')">
            <a-radio-group v-model:value="syncForm.itemRange">
              <a-radio value="all">
                {{ $t('config-center.config.allConfigs', { total: items.length }) }}
              </a-radio>
              <a-radio :disabled="selectedRowKeys.length === 0" value="selected">
                {{ $t('config-center.config.selectedConfigs', { total: selectedRowKeys.length }) }}
              </a-radio>
            </a-radio-group>
          </a-form-item>
          <a-form-item :label="$t('config-center.config.duplicateHandling')">
            <a-radio-group v-model:value="syncForm.strategy">
              <a-radio value="cover">{{ $t('config-center.config.overwriteDuplicates') }}</a-radio>
              <a-radio value="ignore">{{ $t('config-center.config.keepDuplicates') }}</a-radio>
            </a-radio-group>
          </a-form-item>
        </a-form>
      </a-modal>
      <a-modal
        v-model:open="importOpen"
        :title="$t('config-center.config.importConfiguration')"
        @ok="handleImport"
      >
        <a-alert
          class="mb-3"
          :message="$t('config-center.config.importTip')"
          show-icon
          type="info"
        /><a-textarea
          v-model:value="importText"
          class="font-mono"
          :rows="12"
          placeholder="[{&quot;key&quot;:&quot;timeout&quot;,&quot;value&quot;:&quot;3000&quot;,&quot;valueType&quot;:&quot;number&quot;,&quot;isSecret&quot;:false}]"
        /><a-checkbox v-model:checked="importReplace" class="mt-3">
          {{ $t('config-center.config.overwriteSameKey') }}
        </a-checkbox>
      </a-modal>
      <a-modal
        v-model:open="sharedOpen"
        :confirm-loading="saving"
        :title="$t('config-center.config.linkSharedNamespace')"
        @ok="saveShared"
      >
        <a-alert
          class="mb-4"
          :description="$t('config-center.config.sharedNamespaceDescription')"
          :message="$t('config-center.config.featureDescription')"
          show-icon
          type="info"
        /><a-form layout="vertical">
          <a-form-item
            :label="$t('config-center.config.sourceNamespace')"
            required
            data-field="sourceNamespaceId"
            data-field-resource="config-center:link"
          >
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
</a-form-item><a-form-item
            :label="$t('config-center.config.localAlias')"
            required
            data-field="namespaceName"
            data-field-resource="config-center:link"
          >
            <a-input v-model:value="sharedForm.namespaceName" />
          </a-form-item>
</a-form><a-divider>{{ $t('config-center.config.linked') }}</a-divider><a-list size="small" :data-source="links">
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
                    $t('config-center.config.unlinkConfirm'),
                    () => deleteNamespaceLinkApi(item.id),
                    loadNamespaces,
                  )
                "
              >
                {{ $t('config-center.common.delete') }}
              </a-button>
            </a-list-item>
          </template>
        </a-list>
      </a-modal>
      <a-modal
        v-model:open="searchOpen"
        :footer="null"
        :title="$t('config-center.config.configSearch')"
        width="900px"
      >
        <a-table
          :scroll="{ x: 'max-content' }"
          :columns="searchColumns"
          data-field-resource="config-center:item"
          :data-source="searchResults"
          :pagination="false"
          row-key="namespaceId"
          size="small"
        />
      </a-modal>
    </div>
  </BusinessDataView>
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
