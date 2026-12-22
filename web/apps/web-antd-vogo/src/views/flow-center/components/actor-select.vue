<script setup lang="ts">
import type { FlowOption, FlowOptionKind, FlowUserPurpose } from '#/api/flow-center';

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';

import { getFlowOptionsApi, getSelectedFlowOptionsApi } from '#/api/flow-center';
import { withNote } from '#/utils/list-text';

import { t } from '../helpers';
defineOptions({ name: 'FlowActorSelect' });
const props = withDefaults(
  defineProps<{
    disabled?: boolean;
    /** 不能选的编号，不出现在选项里。 */
    exclude?: string[];
    kind?: FlowOptionKind;
    multiple?: boolean;
    /** 选用户时只列能办理的人或能查看的人，不传时不限。 */
    purpose?: FlowUserPurpose;
  }>(),
  { disabled: false, exclude: () => [], kind: 'users', multiple: false, purpose: undefined },
);
const PLACEHOLDERS: Record<FlowOptionKind, string> = {
  definitions: 'selectDefinitions',
  depts: 'selectDepts',
  roles: 'selectRoles',
  users: 'selectUsers',
};
// 人和角色会重名，名称后带编号；流程和部门只显示名称。
const showsId = computed(() => props.kind === 'users' || props.kind === 'roles');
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
  const offered = searched.value.filter((item) => !props.exclude.includes(item.id));
  const listed = new Set(offered.map((item) => item.id));
  const selected = selectedIds.value.flatMap((id) => {
    const item = known.value.get(id);
    return item && !listed.has(id) ? [item] : [];
  });
  return [...selected, ...offered].map((item) => {
    const label = showsId.value ? `${item.name} (${item.id})` : item.name;
    return { value: item.id, label: item.inactive ? withNote(label, t('inactive')) : label };
  });
});

async function load(keyword = '') {
  const seq = ++serial;
  loading.value = true;
  try {
    const result = await getFlowOptionsApi(props.kind, keyword, props.purpose);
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
watch([() => props.kind, () => props.purpose], ([kind], [previous]) => {
  if (kind !== previous) known.value.clear();
  searched.value = [];
  void load();
});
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
    :placeholder="t(PLACEHOLDERS[kind])"
    :options="options"
    class="w-full"
    @search="search"
  />
</template>
