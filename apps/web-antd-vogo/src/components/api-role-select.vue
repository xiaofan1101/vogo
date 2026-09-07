<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

import { getAPIRoleOptionsApi } from '#/api/system/role';
import { $t } from '#/locales';
defineOptions({ name: 'APIRoleSelect' });
const props = defineProps<{ service: 'config' | 'job' }>();
const value = defineModel<string>('value');
const { hasAccessByCodes } = useAccess();
const items = ref<{ apiPermissions: string[]; id: string; name: string }[]>([]);
const loading = ref(false);
const options = computed(() =>
  items.value.map((role) => ({
    label: `${role.name} (${(role.apiPermissions || []).filter((code) => code.startsWith(`openapi:${props.service}:`)).length})`,
    value: role.id,
  })),
);
onMounted(async () => {
  if (!hasAccessByCodes(['system:role:edit'])) return;
  loading.value = true;
  try {
    items.value = (await getAPIRoleOptionsApi()).items;
  } finally {
    loading.value = false;
  }
});
</script>
<template>
  <a-select
    v-model:value="value"
    show-search
    option-filter-prop="label"
    :options="options"
    :loading="loading"
    :disabled="!hasAccessByCodes(['system:role:edit'])"
    :placeholder="$t('role-permissions.selectAPIRole')"
    style="width: 100%"
  />
  <p class="text-muted-foreground mt-2 text-xs">{{ $t('role-permissions.bindingHelp') }}</p>
</template>
