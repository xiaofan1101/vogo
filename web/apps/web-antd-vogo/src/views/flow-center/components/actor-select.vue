<script setup lang="ts">
import type { FlowOption } from '#/api/flow-center';

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';

import { getFlowOptionsApi, getSelectedFlowOptionsApi } from '#/api/flow-center';
import { withNote } from '#/utils/list-text';

import { t } from '../helpers';
defineOptions({ name: 'FlowActorSelect' });
const props = withDefaults(
  defineProps<{ disabled?: boolean; kind?: 'roles' | 'users'; multiple?: boolean }>(),
  { kind: 'users', multiple: false, disabled: false },
);
const value = defineModel<string | string[]>('value');
const SEARCH_DELAY_MS = 300;
const selection = computed({
  get: () =>
    !props.multiple && (value.value === '0' || value.value === '') ? undefined : value.value,
  set: (next) => {
    value.value = next;
  },
});
const searched = ref<FlowOption[]>([]);
// 已选项的名称按编号单独取：搜索只返回前 100 个有效的，已选的不一定在里面。
const known = ref(new Map<string, FlowOption>());
const loading = ref(false);
let serial = 0;
let timer: ReturnType<typeof setTimeout> | undefined;

const selectedIds = computed(() => {
  const current = selection.value;
  if (Array.isArray(current)) return current;
  return current ? [current] : [];
});
const options = computed(() => {
  const listed = new Set(searched.value.map((item) => item.id));
  const selected = selectedIds.value.flatMap((id) => {
    const item = known.value.get(id);
    return item && !listed.has(id) ? [item] : [];
  });
  return [...selected, ...searched.value].map((item) => {
    const label = `${item.name} (${item.id})`;
    return { value: item.id, label: item.inactive ? withNote(label, t('inactive')) : label };
  });
});

async function load(keyword = '') {
  const seq = ++serial;
  loading.value = true;
  try {
    const result = await getFlowOptionsApi(props.kind, keyword);
    if (seq !== serial) return;
    searched.value = result.items;
    // 从搜索结果里选中的，换了关键字后仍要显示名称。
    for (const item of result.items) known.value.set(item.id, item);
  } finally {
    if (seq === serial) loading.value = false;
  }
}
function search(keyword: string) {
  clearTimeout(timer);
  timer = setTimeout(() => load(keyword.trim()), SEARCH_DELAY_MS);
}
async function loadSelected() {
  const kind = props.kind;
  const missing = selectedIds.value.filter((id) => !known.value.has(id));
  if (missing.length === 0) return;
  const result = await getSelectedFlowOptionsApi(kind, missing);
  if (kind !== props.kind) return;
  for (const item of result.items) known.value.set(item.id, item);
}
onMounted(() => load());
watch(
  () => props.kind,
  () => {
    known.value.clear();
    searched.value = [];
    void load();
  },
);
watch([selectedIds, () => props.kind], () => void loadSelected(), { immediate: true });
onBeforeUnmount(() => {
  clearTimeout(timer);
  serial++;
});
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
    :options="options"
    class="w-full"
    @search="search"
  />
</template>
