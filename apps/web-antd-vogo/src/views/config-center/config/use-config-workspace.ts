import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import {
  type ConfigCenterApi,
  getConfigAppsApi,
  getConfigClustersApi,
  getConfigEnvironmentsApi,
  getConfigItemsApi,
  getConfigNamespacesApi,
  getNamespaceLinksApi,
} from '#/api/config-center';
export function useConfigWorkspace(clearItemSelection: () => void) {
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
    clearItemSelection();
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
    clearItemSelection();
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

  watch(routeAppId, syncWorkspaceFromRoute);
  onMounted(refreshAll);
  return {
    loading,
    apps,
    environments,
    clusters,
    namespaces,
    items,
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
    loadApps,
    loadNamespaces,
    loadItems,
    loadWorkspaceContext,
    enterApp,
    showAppList,
    handleEnvironmentChange,
    handleClusterChange,
    handleNamespaceChange,
    refreshAll,
  };
}
