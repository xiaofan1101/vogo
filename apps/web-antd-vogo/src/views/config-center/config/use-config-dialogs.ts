import type { Ref } from 'vue';

import type { ConfigCenterApi } from '#/api/config-center';

import { ref } from 'vue';

import { message } from 'ant-design-vue';

import { $t } from '#/locales';

/** 配置中心页面各个编辑器和弹窗的打开状态；打开前的检查在这里做，不满足就不打开。 */
export function useConfigDialogs(workspace: {
  itemTotal: Ref<number>;
  keyword: Ref<string>;
  selectedCluster: Ref<ConfigCenterApi.Cluster | undefined>;
  selectedClusterId: Ref<string | undefined>;
  selectedNamespace: Ref<ConfigCenterApi.Namespace | undefined>;
}) {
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
    if (!workspace.selectedCluster.value) {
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
    if (!workspace.selectedNamespace.value || workspace.itemTotal.value === 0) return;
    syncOpen.value = true;
  }
  function openSharedDialog() {
    if (workspace.selectedClusterId.value) sharedOpen.value = true;
  }
  function openSearchDialog() {
    if (workspace.keyword.value.trim()) searchOpen.value = true;
  }

  return {
    appEditorOpen,
    appEditorRecord,
    clusterEditorOpen,
    clusterEditorRecord,
    environmentEditorOpen,
    environmentEditorRecord,
    importOpen,
    itemEditorOpen,
    itemEditorRecord,
    namespaceEditorOpen,
    namespaceEditorRecord,
    openAppEditor,
    openClusterEditor,
    openEnvironmentEditor,
    openItemEditor,
    openNamespaceEditor,
    openSearchDialog,
    openSharedDialog,
    openSyncDialog,
    publishOpen,
    searchOpen,
    sharedOpen,
    syncOpen,
  };
}
