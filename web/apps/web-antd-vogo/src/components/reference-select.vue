<script setup lang="ts">
import type { SelectValue } from 'ant-design-vue/es/select';

import type { VNode } from 'vue';

import type { ReferenceApi } from '#/api/core/reference';

import { computed, h, onBeforeUnmount, ref, shallowRef, watch } from 'vue';

import { preferences } from '@vben/preferences';

import { getReferenceOptionsApi } from '#/api/core/reference';
import { referenceLabel } from '#/composables/use-reference-labels';
import { $t } from '#/locales';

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
  label: string | VNode;
  selectable?: boolean;
  pId?: string;
  value: string;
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
  return current && current !== '0' ? [current] : [];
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
        for (const item of data.items) labels.value.set(item.id, referenceLabel(item));
      } catch {
        // 没有父表权限时请求层不提示；未取到的名称暂时显示原始 ID。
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
    if (id.startsWith('more-')) return;
    const option = options.value.find((entry) => entry.value === id);
    if (typeof option?.label === 'string') labels.value.set(id, option.label);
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
    pending.clear();
    loading.value = visible && !!table;
    if (!loading.value) return;
    const search = [...text.trim()].slice(0, MAX_KEYWORD).join('');
    const query: ReferenceApi.OptionsParams = { table };
    if (search) query.keyword = search;

    async function load() {
      try {
        if (props.tree && !search) {
          await loadTreePage('0');
          return;
        }
        const data = await getReferenceOptionsApi(query);
        if (current === sequence) {
          options.value = data.items.map((item) => ({
            isLeaf: !!search,
            label: referenceLabel(item),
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

const pending = new Set<string>();
async function loadChildren(node: { value?: number | string }) {
  await loadTreePage(String(node.value));
}

async function loadTreePage(pid: string, afterId?: string) {
  const current = sequence;
  if (props.disabled || pending.has(pid)) return;
  pending.add(pid);
  try {
    const { items } = await getReferenceOptionsApi({
      pid,
      table: props.table,
      ...(afterId ? { afterId } : {}),
    });
    if (current !== sequence) return;
    const pId = pid === '0' ? undefined : pid;
    const key = `more-${pid}`;
    const nodes: Choice[] = items.map((item) => ({
      value: item.id,
      label: referenceLabel(item),
      pId,
      isLeaf: false,
    }));
    const cursor = items.at(-1)?.id;
    if (items.length === 50 && cursor) {
      nodes.push({
        isLeaf: true,
        selectable: false,
        pId,
        value: key,
        label: h(
          'button',
          {
            type: 'button',
            onClick: (event: MouseEvent) => {
              event.stopPropagation();
              void loadTreePage(pid, cursor).catch(() => {
                /* 请求层提示，保留原按钮供重试。 */
              });
            },
          },
          $t('common.more'),
        ),
      });
    }
    options.value = [...options.value.filter((node) => node.value !== key), ...nodes];
    if (pId && !afterId) {
      loadedKeys.value = [...loadedKeys.value, pid];
      if (items.length === 0)
        options.value = options.value.map((node) =>
          node.value === pid ? { ...node, isLeaf: true } : node,
        );
    }
  } finally {
    if (current === sequence) pending.delete(pid);
  }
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
