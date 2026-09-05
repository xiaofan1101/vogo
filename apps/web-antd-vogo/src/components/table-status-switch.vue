<script setup lang="ts">
import { ref } from 'vue';

import { $t } from '#/locales';

defineOptions({ name: 'TableStatusSwitch' });

const props = withDefaults(
  defineProps<{
    checked: boolean;
    disabled?: boolean;
    request: (checked: boolean) => Promise<unknown>;
  }>(),
  {
    disabled: false,
  },
);

const loading = ref(false);

async function handleChange(checked: boolean) {
  if (loading.value || props.disabled || checked === props.checked) {
    return;
  }

  loading.value = true;
  try {
    await props.request(checked);
  } catch {
    // The request layer reports the error; keeping checked unchanged restores the switch.
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <a-switch
    :checked="checked"
    :checked-children="$t('operations.common.enabled')"
    :disabled="disabled"
    :loading="loading"
    size="small"
    :un-checked-children="$t('operations.common.disabled')"
    @change="(value: boolean) => handleChange(value)"
  />
</template>
