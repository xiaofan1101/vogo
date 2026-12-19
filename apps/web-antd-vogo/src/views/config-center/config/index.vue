<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { computed, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { message } from 'ant-design-vue';

import {
  deleteConfigAppApi,
  deleteConfigClusterApi,
  deleteConfigEnvironmentApi,
  deleteConfigItemsApi,
  deleteConfigNamespaceApi,
  exportConfigItemsApi,
  setConfigAppStatusApi,
  setConfigItemStatusApi,
} from '#/api/config-center';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import ListRefreshButton from '#/components/list-refresh-button.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { LIST_WIDTH } from '#/utils/list-column-width';

import AppEditor from './components/app-editor.vue';
import ClusterEditor from './components/cluster-editor.vue';
import EnvironmentEditor from './components/environment-editor.vue';
import ImportDialog from './components/import-dialog.vue';
import ItemEditor from './components/item-editor.vue';
import NamespaceEditor from './components/namespace-editor.vue';
import PublishDialog from './components/publish-dialog.vue';
import SearchDialog from './components/search-dialog.vue';
import SharedNamespaceDialog from './components/shared-namespace-dialog.vue';
import SyncDialog from './components/sync-dialog.vue';
import { confirmDelete } from './use-config-save';
import { useConfigWorkspace } from './use-config-workspace';

defineOptions({ name: 'ConfigCenterConfig' });
const {
  loading,
  apps,
  environments,
  clusters,
  namespaces,
  items,
  itemPage,
  itemPageSize,
  itemTotal,
  links,
  selectedAppId,
  selectedEnvironmentId,
  selectedClusterId,
  selectedNamespaceId,
  selectedApp,
  selectedEnvironment,
  selectedCluster,
  selectedNamespace,
  namespaceParentLabel,
  hasDraftChanges,
  appSorting,
  itemSorting,
  loadApps,
  loadNamespaces,
  loadItems,
  changeItemPage,
  loadWorkspaceContext,
  enterApp,
  showAppList,
  handleEnvironmentChange,
  handleClusterChange,
  handleNamespaceChange,
  refreshAll,
} = useConfigWorkspace(() => clearItemBatchSelection());

const keyword = ref('');

const appColumns = computed(() => [
  {
    dataIndex: 'name',
    ellipsis: true,
    title: $t('config-center.config.applicationName'),
    width: LIST_WIDTH.name,
  },
  {
    dataIndex: 'appId',
    ellipsis: true,
    title: $t('config-center.config.applicationCode'),
    width: 210,
  },
  {
    dataIndex: 'owner',
    ellipsis: true,
    title: $t('config-center.config.owner'),
    width: LIST_WIDTH.actor,
  },
  {
    dataIndex: 'description',
    ellipsis: true,
    title: $t('config-center.common.description'),
    width: 280,
  },
  { dataIndex: 'status', title: $t('config-center.common.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn(3, 200),
]);
const itemColumns = computed(() => [
  { dataIndex: 'key', ellipsis: true, title: $t('config-center.config.configKey'), width: 250 },
  {
    dataIndex: 'value',
    ellipsis: true,
    title: $t('config-center.config.configValue'),
    width: 320,
  },
  { dataIndex: 'valueType', title: $t('config-center.common.type'), width: 100 },
  { dataIndex: 'changeType', title: $t('config-center.common.change'), width: 90 },
  { dataIndex: 'status', title: $t('config-center.common.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn(1),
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

function refresh() {
  clearAppBatchSelection();
  clearItemBatchSelection();
  return refreshAll();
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

function removeApp(record?: ConfigCenterApi.App) {
  const app = record ?? selectedApp.value;
  if (!app) return;
  confirmDelete(
    $t('config-center.config.deleteApplicationConfirm', { name: app.name }),
    () => deleteConfigAppApi([app.id]),
    async () => {
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearAppBatchSelection();
      await loadApps();
      if (selectedAppId.value === app.id) showAppList();
    },
  );
}

function removeEnvironment() {
  const environment = selectedEnvironment.value;
  if (!environment) return;
  confirmDelete(
    $t('config-center.config.deleteEnvironmentConfirm', { name: environment.name }),
    () => deleteConfigEnvironmentApi(environment.id),
    loadWorkspaceContext,
  );
}

function removeCluster() {
  const cluster = selectedCluster.value;
  if (!cluster) return;
  confirmDelete(
    $t('config-center.config.deleteClusterConfirm', { name: cluster.name }),
    () => deleteConfigClusterApi(cluster.id),
    loadWorkspaceContext,
  );
}

function removeNamespace() {
  const namespace = selectedNamespace.value;
  if (!namespace) return;
  confirmDelete(
    $t('config-center.config.deleteNamespaceConfirm', { name: namespace.name }),
    () => deleteConfigNamespaceApi(namespace.id),
    async () => {
      await loadNamespaces();
      await loadItems();
    },
  );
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

function itemTableChange(pagination: { current: number; pageSize: number }) {
  changeItemPage(pagination.current, pagination.pageSize);
}

function handleDataViewChange() {
  clearAppBatchSelection();
  clearItemBatchSelection();
}

useFieldAccess('config-center:app');

const appEditorOpen = ref(false);
const appEditorRecord = ref<ConfigCenterApi.App>();
const environmentEditorOpen = ref(false);
const environmentEditorRecord = ref<ConfigCenterApi.Environment>();
const clusterEditorOpen = ref(false);
const clusterEditorRecord = ref<ConfigCenterApi.Cluster>();
const namespaceEditorOpen = ref(false);
const namespaceEditorRecord = ref<ConfigCenterApi.Namespace>();
const itemEditorOpen = ref(false);
const itemEditorRecord = ref<ConfigCenterApi.Item>();
const publishOpen = ref(false);
const syncOpen = ref(false);
const importOpen = ref(false);
const sharedOpen = ref(false);
const searchOpen = ref(false);

function openAppEditor(record?: ConfigCenterApi.App) {
  appEditorRecord.value = record;
  appEditorOpen.value = true;
}
function openEnvironmentEditor(record?: ConfigCenterApi.Environment) {
  environmentEditorRecord.value = record;
  environmentEditorOpen.value = true;
}
function openClusterEditor(record?: ConfigCenterApi.Cluster) {
  clusterEditorRecord.value = record;
  clusterEditorOpen.value = true;
}
function openNamespaceEditor(record?: ConfigCenterApi.Namespace) {
  if (!selectedCluster.value) {
    message.warning($t('config-center.config.selectContext'));
    return;
  }
  namespaceEditorRecord.value = record;
  namespaceEditorOpen.value = true;
}
function openItemEditor(record?: ConfigCenterApi.Item) {
  itemEditorRecord.value = record;
  itemEditorOpen.value = true;
}
function openSyncDialog() {
  if (!selectedNamespace.value || itemTotal.value === 0) return;
  syncOpen.value = true;
}
function openSharedDialog() {
  if (selectedClusterId.value) sharedOpen.value = true;
}
function openSearchDialog() {
  if (keyword.value.trim()) searchOpen.value = true;
}
async function reloadNamespaceItems() {
  clearItemBatchSelection();
  await loadNamespaces();
  await loadItems();
}
async function appSaved(id: string, creating: boolean) {
  await loadApps();
  if (creating) {
    const app = apps.value.find((item) => item.id === id);
    if (app) await enterApp(app);
  }
}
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
    @restored="refresh"
    @change="handleDataViewChange"
  >
    <template v-if="!selectedApp" #extra>
      <ListCreateButton @click="openAppEditor()">
        {{ $t('config-center.config.createApplication') }}
      </ListCreateButton>
    </template>
    <template v-if="!selectedApp" #batch>
      <span class="inline-flex h-8 items-center text-sm">
        {{ $t('config-center.config.applicationTotal', { total: apps.length }) }}
      </span>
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
    </template>
    <template v-if="!selectedApp" #actions>
      <ListRefreshButton :loading="loading" @click="refresh" />
    </template>
    <div class="config-workbench">
      <section v-if="!selectedApp" class="app-catalog">
        <a-table
          v-if="apps.length > 0 || loading"
          :sorting="appSorting"
          sort-resource="configApp"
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
              <strong :title="record.name">{{ record.name }}</strong>
            </template>
            <template v-else-if="column.dataIndex === 'appId'">
              <span class="font-mono" :title="record.appId">{{ record.appId }}</span>
            </template>
            <template v-else-if="column.dataIndex === 'status'">
              <TableStatusSwitch
                v-access:code="'config-center:app:manage'"
                :checked="record.status === 1"
                :request="(checked: boolean) => changeAppStatus(record, checked)"
              />
            </template>
            <TableRowActions
              @click.stop
              v-else-if="column.key === 'action'"
              :items="[
                {
                  key: 'enterApp',
                  label: $t('config-center.config.enterConfiguration'),
                  run: () => enterApp(record),
                },
                {
                  key: 'appEditor',
                  label: $t('config-center.common.edit'),
                  run: () => openAppEditor(record),
                },
                {
                  key: 'removeApp',
                  label: $t('config-center.common.delete'),
                  danger: true,
                  run: () => removeApp(record),
                },
              ]"
            />
          </template>
        </a-table>
        <div v-else class="guided-empty app-empty">
          <a-empty :description="$t('config-center.config.noApplications')">
            <a-button type="primary" @click="openAppEditor()">
              <template #icon><IconifyIcon icon="lucide:plus" /></template
              >{{ $t('config-center.config.createFirstApplication') }}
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
                <h2 :title="selectedApp.name">{{ selectedApp.name }}</h2>
                <a-tag class="app-code" color="blue" :title="selectedApp.appId">
                  {{ selectedApp.appId }}
                </a-tag>
              </div>
              <span>{{ selectedApp.owner || $t('config-center.config.ownerNotSet') }}</span>
            </div>
          </div>
          <div class="workspace-actions">
            <a-button
              :title="$t('config-center.config.editApplication')"
              @click="openAppEditor(selectedApp)"
            >
              <template #icon><IconifyIcon icon="lucide:pencil" /></template>
            </a-button>
            <a-dropdown>
              <a-button>
                <template #icon><IconifyIcon icon="lucide:settings-2" /></template
                >{{ $t('config-center.config.environmentsClusters') }}
              </a-button>
              <template #overlay>
                <a-menu>
                  <a-menu-item @click="openEnvironmentEditor()">
                    {{ $t('config-center.config.createEnvironment') }}
                  </a-menu-item>
                  <a-menu-item
                    :disabled="!selectedEnvironment"
                    @click="openEnvironmentEditor(selectedEnvironment)"
                  >
                    {{ $t('config-center.config.editCurrentEnvironment') }}
                  </a-menu-item>
                  <a-menu-item danger :disabled="!selectedEnvironment" @click="removeEnvironment">
                    {{ $t('config-center.config.deleteCurrentEnvironment') }}
                  </a-menu-item>
                  <a-menu-divider />
                  <a-menu-item :disabled="!selectedEnvironment" @click="openClusterEditor()">
                    {{ $t('config-center.config.createCluster') }}
                  </a-menu-item>
                  <a-menu-item
                    :disabled="!selectedCluster"
                    @click="openClusterEditor(selectedCluster)"
                  >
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
              @click="refresh"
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
            @search="openSearchDialog"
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
              <template #icon><IconifyIcon icon="lucide:rocket" /></template
              >{{ $t('config-center.config.publish') }}
            </a-button>
          </div>
        </div>

        <div v-if="!selectedEnvironment" class="guided-empty hierarchy-empty">
          <a-empty :description="$t('config-center.config.noEnvironments')">
            <a-button type="primary" @click="openEnvironmentEditor()">
              {{ $t('config-center.config.createEnvironment') }}
            </a-button>
          </a-empty>
        </div>
        <div v-else-if="!selectedCluster" class="guided-empty hierarchy-empty">
          <a-empty :description="$t('config-center.config.noClusters')">
            <a-button type="primary" @click="openClusterEditor()">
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
                  @click="openSharedDialog"
                >
                  <template #icon><IconifyIcon icon="lucide:link" /></template>
                </a-button>
                <a-button
                  :disabled="!selectedCluster"
                  size="small"
                  type="link"
                  @click="openNamespaceEditor()"
                >
                  <template #icon><IconifyIcon icon="lucide:plus" /></template
                  >{{ $t('config-center.config.createNamespace') }}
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
                    @click="openNamespaceEditor()"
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
                <template #batch>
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
                </template>
                <template #actions>
                  <div class="content-actions">
                    <a-button
                      size="small"
                      :title="$t('config-center.config.editNamespace')"
                      @click="openNamespaceEditor(selectedNamespace)"
                    >
                      <template #icon><IconifyIcon icon="lucide:pencil" /></template>
                    </a-button>
                    <a-button
                      class="delete-namespace-action"
                      danger
                      size="small"
                      @click="removeNamespace"
                    >
                      <template #icon><IconifyIcon icon="lucide:file-x-2" /></template
                      >{{ $t('config-center.config.deleteNamespace') }}
                    </a-button>
                    <a-button :disabled="itemTotal === 0" size="small" @click="openSyncDialog">
                      <template #icon><IconifyIcon icon="lucide:copy-check" /></template
                      >{{ $t('config-center.config.syncToEnvironment') }}
                    </a-button>
                    <a-button size="small" type="primary" @click="openItemEditor()">
                      <template #icon><IconifyIcon icon="lucide:plus" /></template
                      >{{ $t('config-center.config.createConfig') }}
                    </a-button>
                  </div>
                </template>
              </ListPageToolbar>

              <a-table
                v-if="itemTotal > 0 || loading"
                :sorting="itemSorting"
                sort-resource="configItem"
                :columns="itemColumns"
                data-field-resource="config-center:item"
                :data-source="items"
                :loading="loading"
                :pagination="{
                  current: itemPage,
                  pageSize: itemPageSize,
                  showSizeChanger: true,
                  total: itemTotal,
                }"
                :row-selection="itemBatchRowSelection"
                row-key="id"
                size="small"
                :scroll="{ x: 'max-content', y: 'calc(100vh - 360px)' }"
                @change="itemTableChange"
              >
                <template #bodyCell="{ column, record }">
                  <template v-if="column.dataIndex === 'key'">
                    <div class="flex min-w-0 items-center gap-2">
                      <span class="min-w-0 truncate font-mono" :title="record.key">{{
                        record.key
                      }}</span>
                      <IconifyIcon
                        v-if="record.isSecret"
                        class="shrink-0 text-orange-500"
                        icon="lucide:lock-keyhole"
                      />
                    </div>
                  </template>
                  <template v-else-if="column.dataIndex === 'value'">
                    <span
                      class="config-value"
                      :class="{ secret: record.isSecret }"
                      :title="record.isSecret ? '' : record.value"
                    >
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
                  <TableRowActions
                    v-else-if="column.key === 'action'"
                    :items="[
                      {
                        key: 'itemEditor',
                        label: $t('config-center.common.edit'),
                        run: () => openItemEditor(record),
                      },
                    ]"
                  />
                </template>
              </a-table>
              <div v-else class="guided-empty config-empty">
                <a-empty :description="$t('config-center.config.noConfigItems')">
                  <a-button type="primary" @click="openItemEditor()">
                    <template #icon><IconifyIcon icon="lucide:plus" /></template
                    >{{ $t('config-center.config.addFirstConfig') }}
                  </a-button>
                </a-empty>
              </div>
            </template>
            <div v-else class="guided-empty config-empty">
              <a-empty :description="$t('config-center.config.createNamespaceFirst')">
                <a-button type="primary" @click="openNamespaceEditor()">
                  {{ $t('config-center.config.createNamespace') }}
                </a-button>
              </a-empty>
            </div>
          </section>
        </main>
      </section>

      <AppEditor v-model:open="appEditorOpen" :on-saved="appSaved" :record="appEditorRecord" />
      <EnvironmentEditor
        v-model:open="environmentEditorOpen"
        :app-id="selectedAppId"
        :record="environmentEditorRecord"
        :reload="loadWorkspaceContext"
      />
      <ClusterEditor
        v-model:open="clusterEditorOpen"
        :environment-id="selectedEnvironmentId"
        :record="clusterEditorRecord"
        :reload="loadWorkspaceContext"
      />
      <NamespaceEditor
        v-model:open="namespaceEditorOpen"
        :cluster="selectedCluster"
        :parent-label="namespaceParentLabel"
        :record="namespaceEditorRecord"
        :reload="reloadNamespaceItems"
      />
      <ItemEditor
        v-model:open="itemEditorOpen"
        :namespace="selectedNamespace"
        :record="itemEditorRecord"
        :reload="reloadNamespaceItems"
      />
      <PublishDialog
        v-model:open="publishOpen"
        :namespace="selectedNamespace"
        :require-approval="selectedEnvironment?.requireApproval"
        :reload="reloadNamespaceItems"
      />
      <SyncDialog
        v-model:open="syncOpen"
        :namespace="selectedNamespace"
        :parent-label="namespaceParentLabel"
        :item-count="itemTotal"
        :selected-ids="selectedItemIds"
      />
      <ImportDialog
        v-model:open="importOpen"
        :namespace-id="selectedNamespaceId"
        :reload="reloadNamespaceItems"
      />
      <SharedNamespaceDialog
        v-model:open="sharedOpen"
        :cluster-id="selectedClusterId"
        :links="links"
        :reload="loadNamespaces"
      />
      <SearchDialog v-model:open="searchOpen" :app-id="selectedAppId" :keyword="keyword" />
    </div>
  </BusinessDataView>
</template>
<style scoped src="./config-workbench.css"></style>
<style scoped>
.app-catalog :deep(.app-table-row) {
  cursor: pointer;
}

.app-catalog :deep(.app-table-row:focus-visible) {
  outline: 2px solid hsl(var(--primary));
  outline-offset: -2px;
}
</style>
