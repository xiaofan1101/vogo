<script lang="ts" setup>
import type { ConfigApi } from '#/api/system/config';

import { computed } from 'vue';

import { useAccess } from '@vben/access';

import { $t } from '#/locales';

import SettingsPanel from '../system/config/settings-panel.vue';

defineOptions({ name: 'SecurityPolicyPanel' });

const props = defineProps<{ areas: ConfigApi.Section[]; title: string }>();
const { hasAccessByCodes } = useAccess();
const permissions: Record<ConfigApi.Section, string> = {
  'ip-allowlist': 'security:ip-allowlist',
  'ip-blocklist': 'platform:ip-blocklist',
  'login-policy': 'security:login-policy',
  network: 'platform:network-security',
};
const labels = {
  'ip-allowlist': () => $t('security.center.allowlist'),
  'ip-blocklist': () => $t('security.center.blocklist'),
  'login-policy': () => $t('navigation.LoginPolicy'),
  network: () => $t('navigation.NetworkSecurity'),
};
const sections = computed(() =>
  props.areas
    .filter((key) => hasAccessByCodes([`${permissions[key]}:list`]))
    .map((key) => {
      const editCode = `${permissions[key]}:edit`;
      return {
        key,
        editCode,
        editable: hasAccessByCodes([editCode]),
        label: labels[key](),
      };
    }),
);
</script>

<template>
  <SettingsPanel v-if="sections.length" :title="title" :sections="sections" />
  <a-result v-else status="403" :title="$t('monitor-dashboard.noPermission')" />
</template>
