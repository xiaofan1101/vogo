import type { ComputedRef, Ref } from 'vue';

import type { ConfigApi } from '#/api/system/config';

import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

export interface ConfigGroup {
  group: string;
  items: ConfigApi.Setting[];
  title: string;
}

/** 系统配置页的路由名，和后端菜单一致；只在这个页面上按地址里的 ?group= 切换分组。 */
const CONFIG_ROUTE_NAME = 'ConfigManagement';
/**
 * 系统配置页的路径。带 ?group= 时同时带 pageKey=这个路径：标签页默认按完整地址区分，带上 pageKey 后
 * 不同分组的地址都落在同一个「系统配置」标签里，不会另开。
 */
const SYSTEM_CONFIG_PATH = '/system/config';

/**
 * 系统配置页左侧的分组，顺序和标题由服务端返回。地址里的 ?group= 指定打开哪个分组；点左侧分组时也写回地址，
 * 刷新页面后仍落在这个分组。
 */
export function useConfigGroups(
  groups: Ref<ConfigApi.Group[]>,
  settings: Ref<ConfigApi.Setting[]>,
): {
  activeGroup: ComputedRef<ConfigGroup | undefined>;
  activeGroupKey: Ref<string>;
  configGroups: ComputedRef<ConfigGroup[]>;
  selectGroup: (group: string) => void;
} {
  const route = useRoute();
  const router = useRouter();
  const activeGroupKey = ref('');

  // 分组的顺序和标题由服务端返回（标题按界面语言翻译）。
  const configGroups = computed<ConfigGroup[]>(() =>
    groups.value.map((group) => ({
      group: group.key,
      items: settings.value.filter((item) => item.group === group.key),
      title: group.title,
    })),
  );

  // 没选分组或选的分组不存在时显示第一个分组。
  const activeGroup = computed(
    () =>
      configGroups.value.find((group) => group.group === activeGroupKey.value) ??
      configGroups.value[0],
  );

  // 地址里指定的分组不存在时，页面加载完配置项后回到第一个分组。
  watch(
    () => [route.name, route.query.group],
    () => {
      const group = route.query.group;
      if (route.name === CONFIG_ROUTE_NAME && typeof group === 'string' && group) {
        activeGroupKey.value = group;
      }
    },
    { immediate: true },
  );

  function selectGroup(group: string) {
    activeGroupKey.value = group;
    if (route.name === CONFIG_ROUTE_NAME && route.query.group !== group) {
      void router.replace({ query: { ...route.query, group, pageKey: SYSTEM_CONFIG_PATH } });
    }
  }

  return { activeGroup, activeGroupKey, configGroups, selectGroup };
}
