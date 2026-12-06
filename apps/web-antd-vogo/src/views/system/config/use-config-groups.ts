import type { ComputedRef, Ref } from 'vue';

import type { ConfigApi } from '#/api/system/config';

import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { $t } from '#/locales';

import { useCanViewEncryption } from './encryption/access';
import { ENCRYPTION_CONFIG_GROUP, SYSTEM_CONFIG_PATH } from './encryption/options';

export interface ConfigGroup {
  group: string;
  items: ConfigApi.Setting[];
  title: string;
}

/** 系统配置页的路由名，和后端菜单一致；只在这个页面上按地址里的 ?group= 切换分组。 */
const CONFIG_ROUTE_NAME = 'ConfigManagement';

/**
 * 系统配置页左侧的分组：先是服务端返回的配置项分组，平台租户里有查看权限的账号最后多一个「加密主密钥」分组。
 * 地址里的 ?group= 指定打开哪个分组，例如顶栏「去配置」跳到 ?group=encryption；点左侧分组时也写回地址，
 * 这样在别的分组上点「去配置」、刷新页面都能落到对应分组。
 */
export function useConfigGroups(
  groups: Ref<ConfigApi.Group[]>,
  settings: Ref<ConfigApi.Setting[]>,
): {
  activeGroup: ComputedRef<ConfigGroup | undefined>;
  activeGroupKey: Ref<string>;
  configGroups: ComputedRef<ConfigGroup[]>;
  isEncryptionGroup: ComputedRef<boolean>;
  selectGroup: (group: string) => void;
} {
  const route = useRoute();
  const router = useRouter();
  const canViewEncryption = useCanViewEncryption();
  const activeGroupKey = ref('');

  // 配置项分组的顺序和标题由服务端返回（标题按界面语言翻译）。
  const settingGroups = computed<ConfigGroup[]>(() =>
    groups.value.map((group) => ({
      group: group.key,
      items: settings.value.filter((item) => item.group === group.key),
      title: group.title,
    })),
  );

  // 「加密主密钥」不是配置项分组，由前端追加在最后；选中时右侧显示加密主密钥面板。
  const configGroups = computed<ConfigGroup[]>(() =>
    canViewEncryption.value
      ? [
          ...settingGroups.value,
          { group: ENCRYPTION_CONFIG_GROUP, items: [], title: $t('system.encryption.title') },
        ]
      : settingGroups.value,
  );

  // 没选分组或选的分组不存在时显示第一个配置项分组；加密主密钥分组只在明确选中时显示，配置项加载完之前不会先打开它。
  const activeGroup = computed(
    () =>
      configGroups.value.find((group) => group.group === activeGroupKey.value) ??
      settingGroups.value[0],
  );

  const isEncryptionGroup = computed(() => activeGroup.value?.group === ENCRYPTION_CONFIG_GROUP);

  // 地址里指定的分组不存在（或没有权限看加密主密钥）时，页面加载完配置项后回到第一个分组。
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
    if (route.query.group !== group) {
      void router.replace({ query: { ...route.query, group, pageKey: SYSTEM_CONFIG_PATH } });
    }
  }

  return { activeGroup, activeGroupKey, configGroups, isEncryptionGroup, selectGroup };
}
