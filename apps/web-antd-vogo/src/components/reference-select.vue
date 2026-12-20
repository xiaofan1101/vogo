<script setup lang="ts">
import type { SelectValue } from 'ant-design-vue/es/select';

import type { ReferenceApi } from '#/api/core/reference';

import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue';

import { preferences } from '@vben/preferences';

import { getReferenceOptionsApi } from '#/api/core/reference';
import { joinList } from '#/utils/list-text';

defineOptions({ name: 'ReferenceSelect' });

const props = defineProps<{
  disabled?: boolean;
  mode?: 'multiple';
  placeholder?: string;
  table: string;
  tree?: boolean;
}>();

const value = defineModel<string | string[] | undefined>('value');

const SEARCH_DELAY_MS = 300;
const MAX_KEYWORD = 64;
const ID_BATCH_SIZE = 100;

interface Choice {
  isLeaf?: boolean;
  label: string;
  pId?: string;
  value: string;
}

function itemLabel(item: ReferenceApi.Item) {
  return joinList(Object.values(item.fields).filter(Boolean)) || item.id;
}

const options = shallowRef<Choice[]>([]);
const labels = ref(new Map<string, string>());
const loading = ref(false);
const loadedKeys = ref<string[]>([]);
const keyword = ref('');
const open = ref(false);
let sequence = 0;
let timer: ReturnType<typeof setTimeout> | undefined;

const ids = computed(() => {
  const current = value.value;
  if (Array.isArray(current)) return [...current];
  return current ? [current] : [];
});

// 选中项独立于搜索结果和已展开的树节点，避免回显时把深层节点插入根层。
const selection = computed(() => {
  const items = ids.value.map((id) => ({ label: labels.value.get(id) ?? id, value: id }));
  return props.mode ? items : items[0];
});

watch(
  [() => props.table, () => preferences.app.locale, ids],
  async ([table, locale, selected], [oldTable, oldLocale], onCleanup) => {
    let active = true;
    onCleanup(() => {
      active = false;
    });
    if (table !== oldTable || locale !== oldLocale) labels.value.clear();
    const wanted = new Set(selected);
    for (const id of labels.value.keys()) {
      if (!wanted.has(id)) labels.value.delete(id);
    }
    const missing = [...wanted].filter((id) => !labels.value.has(id));
    if (!table) return;
    for (let i = 0; i < missing.length; i += ID_BATCH_SIZE) {
      try {
        const data = await getReferenceOptionsApi({
          ids: missing.slice(i, i + ID_BATCH_SIZE),
          table,
        });
        if (!active) return;
        for (const item of data.items) labels.value.set(item.id, itemLabel(item));
      } catch {
        // 请求层提示，未取到的名称暂时显示原始 ID。
        if (!active) return;
      }
    }
  },
  { immediate: true },
);

function updateSelection(next: SelectValue) {
  const items = Array.isArray(next) ? next : [next];
  const selected: string[] = [];
  for (const item of items) {
    if (item === undefined || item === null) continue;
    const id = String(typeof item === 'object' ? item.value : item);
    const option = options.value.find((entry) => entry.value === id);
    if (option) labels.value.set(id, option.label);
    selected.push(id);
  }
  value.value = props.mode ? selected : selected[0];
  keyword.value = '';
}

// 输入时立即使旧请求失效，防止去抖等待期间仍能选到旧结果。
watch(
  [open, keyword, () => props.table, () => props.tree, () => preferences.app.locale],
  ([visible, text, table]) => {
    const current = ++sequence;
    clearTimeout(timer);
    options.value = [];
    loadedKeys.value = [];
    loading.value = visible && !!table;
    if (!loading.value) return;
    const search = [...text.trim()].slice(0, MAX_KEYWORD).join('');
    const query: ReferenceApi.OptionsParams = { table };
    if (search) query.keyword = search;
    else if (props.tree) query.pid = '0';
    async function load() {
      try {
        const data = await getReferenceOptionsApi(query);
        if (current === sequence) {
          options.value = data.items.map((item) => ({
            isLeaf: !!search,
            label: itemLabel(item),
            value: item.id,
          }));
        }
      } catch {
        // 请求层提示，保留空列表，重新展开时可重试。
      } finally {
        if (current === sequence) loading.value = false;
      }
    }
    if (search) timer = setTimeout(load, SEARCH_DELAY_MS);
    else void load();
  },
);

async function loadChildren(node: { value?: number | string }) {
  const current = sequence;
  const pid = String(node.value);
  // 加载失败时让树组件保留重试能力，只有确实返回空列表才标记为叶子。
  const data = await getReferenceOptionsApi({ pid, table: props.table });
  if (current !== sequence) return;
  loadedKeys.value = [...loadedKeys.value, pid];
  if (data.items.length === 0) {
    options.value = options.value.map((item) =>
      item.value === pid ? { ...item, isLeaf: true } : item,
    );
    return;
  }
  options.value = [
    ...options.value,
    ...data.items.map((item) => ({
      isLeaf: false,
      label: itemLabel(item),
      pId: pid,
      value: item.id,
    })),
  ];
}

function handleOpen(visible: boolean) {
  open.value = visible;
  if (!visible) keyword.value = '';
}

onBeforeUnmount(() => {
  ++sequence;
  clearTimeout(timer);
});
</script>

<template>
  <a-tree-select
    v-if="tree"
    :disabled="disabled || undefined"
    :filter-tree-node="false"
    :load-data="loadChildren"
    :loading="loading"
    :multiple="!!mode"
    :placeholder="placeholder"
    :search-value="keyword"
    :tree-data="options"
    :tree-data-simple-mode="{ id: 'value' }"
    :tree-loaded-keys="loadedKeys"
    :value="selection"
    allow-clear
    label-in-value
    show-search
    tree-node-label-prop="label"
    @dropdown-visible-change="handleOpen"
    @search="keyword = $event"
    @update:value="updateSelection"
  />
  <a-select
    v-else
    :disabled="disabled || undefined"
    :filter-option="false"
    :loading="loading"
    :mode="mode"
    :options="options"
    :placeholder="placeholder"
    :search-value="keyword"
    :value="selection"
    allow-clear
    label-in-value
    show-search
    @dropdown-visible-change="handleOpen"
    @search="keyword = $event"
    @update:value="updateSelection"
  />
</template>
