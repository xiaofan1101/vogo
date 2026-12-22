<script setup lang="ts">
import type { FlowOption } from '#/api/flow-center';

import { computed, onMounted, ref, watch } from 'vue';

import { getFlowOptionsApi } from '#/api/flow-center';

import { t } from '../helpers';
defineOptions({ name: 'FlowActorSelect' });
const props = withDefaults(
  defineProps<{ disabled?: boolean; kind?: 'roles' | 'users'; multiple?: boolean }>(),
  { kind: 'users', multiple: false, disabled: false },
);
const value = defineModel<string | string[]>('value');
const selection = computed({
  get: () =>
    !props.multiple && (value.value === '0' || value.value === '') ? undefined : value.value,
  set: (next) => {
    value.value = next;
  },
});
const options = ref<FlowOption[]>([]);
const loading = ref(false);
let serial = 0;
async function load(keyword = '') {
  const seq = ++serial;
  loading.value = true;
  try {
    const result = await getFlowOptionsApi(props.kind, keyword);
    if (seq === serial) options.value = result.items;
  } finally {
    if (seq === serial) loading.value = false;
  }
}
onMounted(() => load());
watch(
  () => props.kind,
  () => load(),
);
</script>
<template>
  <a-select
    v-model:value="selection"
    :disabled="disabled"
    :mode="multiple ? 'multiple' : undefined"
    show-search
    allow-clear
    :filter-option="false"
    :loading="loading"
    :placeholder="t(kind === 'roles' ? 'selectRoles' : 'selectUsers')"
    :options="options.map((o) => ({ value: o.id, label: `${o.name} (${o.id})` }))"
    class="w-full"
    @search="load"
  />
</template>
