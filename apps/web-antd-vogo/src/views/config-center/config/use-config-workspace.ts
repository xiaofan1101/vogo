import type { ConfigCenterApi } from '#/api/config-center';

import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import {
  getConfigAppsApi,
  getConfigClustersApi,
  getConfigEnvironmentsApi,
  getConfigItemsApi,
  getConfigNamespacesApi,
  getNamespaceLinksApi,
} from '#/api/config-center';
import { useListSorting } from '#/composables/use-list-sorting';
export function useConfigWorkspace(clearItemSelection: () => void) {
  const route = useRoute();

  const router = useRouter();

  const loading = ref(false);

  const apps = ref<ConfigCenterApi.App[]>([]);

  const environments = ref<ConfigCenterApi.Environment[]>([]);

  const clusters = ref<ConfigCenterApi.Cluster[]>([]);

  const namespaces = ref<ConfigCenterApi.Namespace[]>([]);

  const items = ref<ConfigCenterApi.Item[]>([]);

  // 配置项列表由服务端分页，每页条数不超过后端 ItemListReq 的上限 200。
  const itemPage = ref(1);

  const itemPageSize = ref(50);

  const itemTotal = ref(0);

  const links = ref<ConfigCenterApi.NamespaceLink[]>([]);

  const selectedAppId = ref<string>();

  const selectedEnvironmentId = ref<string>();

  const selectedClusterId = ref<string>();

  const selectedNamespaceId = ref<string>();

  const routeAppId = computed(() => {
    const value = route.query.appId;
    return (Array.isArray(value) ? value[0] : value) ?? '';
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

  const appSorting = useListSorting(loadApps);
  const itemSorting = useListSorting(loadItems, {
    get current() {
      return itemPage.value;
    },
    set current(value) {
      itemPage.value = value;
    },
    get pageSize() {
      return itemPageSize.value;
    },
    set pageSize(value: number) {
      itemPageSize.value = value;
    },
  });
  async function loadApps() {
    const current = appSorting.start();
    try {
      // 目录在本地分页，也用于按路由定位应用。接口单次最多返回 200 个应用。
      const params = { ...appSorting.params, pageSize: 200 };
      const { items, total } = await getConfigAppsApi({ ...params, page: 1 });
      const catalog = [...items];
      for (let page = 2; current.current() && (page - 1) * params.pageSize < total; page++) {
        const data = await getConfigAppsApi({ ...params, page });
        catalog.push(...data.items);
      }
      if (current.accept()) apps.value = catalog;
    } finally {
      current.finish();
    }
  }

  // 环境、集群、命名空间的加载都先记下发起时选中的上级，响应回来时上级已经换了就丢掉：快速切换时晚到的旧结果
  // 会把当前集群、命名空间改回旧环境的，界面显示新环境，实际编辑的却是旧环境。
  async function loadEnvironments() {
    const appId = selectedAppId.value;
    if (!appId) {
      environments.value = [];
      return;
    }
    const result = await getConfigEnvironmentsApi(appId);
    if (appId !== selectedAppId.value) return;
    environments.value = result.items;
    if (!environments.value.some((item) => item.id === selectedEnvironmentId.value))
      selectedEnvironmentId.value = environments.value[0]?.id;
  }

  async function loadClusters() {
    const environmentId = selectedEnvironmentId.value;
    if (!environmentId) {
      clusters.value = [];
      return;
    }
    const result = await getConfigClustersApi(environmentId);
    if (environmentId !== selectedEnvironmentId.value) return;
    clusters.value = result.items;
    if (!clusters.value.some((item) => item.id === selectedClusterId.value))
      selectedClusterId.value = clusters.value[0]?.id;
  }

  async function loadNamespaces() {
    const clusterId = selectedClusterId.value;
    if (!clusterId) {
      namespaces.value = [];
      return;
    }
    const [namespaceResult, linkResult] = await Promise.all([
      getConfigNamespacesApi(clusterId),
      getNamespaceLinksApi(clusterId),
    ]);
    if (clusterId !== selectedClusterId.value) return;
    namespaces.value = namespaceResult.items;
    links.value = linkResult.items;
    if (!namespaces.value.some((item) => item.id === selectedNamespaceId.value)) {
      selectedNamespaceId.value = namespaces.value[0]?.id;
      itemPage.value = 1;
    }
  }

  function resetItems() {
    items.value = [];
    itemTotal.value = 0;
    itemPage.value = 1;
  }

  let requestId = 0;
  watch(
    selectedNamespaceId,
    () => {
      requestId++;
      itemSorting.reset(true);
      clearItemSelection();
    },
    { flush: 'sync' },
  );

  async function loadItems() {
    const request = ++requestId;
    if (!selectedNamespaceId.value) return resetItems();
    const namespaceId = selectedNamespaceId.value;
    const current = itemSorting.start();
    try {
      let data = await getConfigItemsApi(namespaceId, {
        ...itemSorting.params,
        page: itemPage.value,
        pageSize: itemPageSize.value,
      });
      if (request !== requestId) return;
      // 删除或停用后当前页可能已经越过最后一页，回到最后一页重新加载。
      const lastPage = Math.max(1, Math.ceil(data.total / itemPageSize.value));
      if (data.items.length === 0 && itemPage.value > lastPage) {
        itemPage.value = lastPage;
        data = await getConfigItemsApi(namespaceId, {
          ...itemSorting.params,
          page: itemPage.value,
          pageSize: itemPageSize.value,
        });
      }
      if (request !== requestId) return;
      if (!current.accept()) return;
      items.value = data.items;
      itemTotal.value = data.total;
    } finally {
      current.finish();
    }
  }

  async function changeItemPage(page: number, pageSize: number) {
    itemPage.value = pageSize === itemPageSize.value ? page : 1;
    itemPageSize.value = pageSize;
    await loadItems();
  }

  function clearWorkspace() {
    environments.value = [];
    clusters.value = [];
    namespaces.value = [];
    links.value = [];
    resetItems();
    selectedEnvironmentId.value = undefined;
    selectedClusterId.value = undefined;
    selectedNamespaceId.value = undefined;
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
    resetItems();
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
    resetItems();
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
    itemPage.value = 1;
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
  };
}
