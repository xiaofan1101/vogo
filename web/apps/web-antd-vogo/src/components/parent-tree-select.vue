<script setup lang="ts">
import type { VNode } from 'vue';

import { computed, h, onBeforeUnmount, ref, shallowRef, watch } from 'vue';

import { $t } from '#/locales';

defineOptions({ name: 'ParentTreeSelect' });

const props = defineProps<{
  disabled?: boolean;
  excludeId?: null | string;
  load: (params: Params) => Promise<{ items: Item[]; total: number }>;
  placeholder?: string;
  titleKey: string;
}>();
interface Params {
  excludeId?: string;
  nodeId?: string;
  page?: number;
  pageSize?: number;
  pid?: string;
}
interface Item {
  hasChildren?: boolean;
  id: string;
  treePath?: string;
}
interface Choice {
  isLeaf: boolean;
  label: string | VNode;
  pId?: string;
  selectable?: boolean;
  value: string;
}

const value = defineModel<string>('value');
const options = shallowRef<Choice[]>([]);
const loadedKeys = ref<string[]>([]);
const label = ref('');
const loading = ref(false);
let sequence = 0;
const pending = new Set<string>();

function name(item: Item) {
  const title: unknown = Reflect.get(item, props.titleKey);
  return typeof title === 'string' && title ? title : item.id;
}

const selection = computed(() =>
  value.value && value.value !== '0'
    ? { value: value.value, label: label.value || value.value }
    : undefined,
);

watch(
  [value, () => props.excludeId],
  async ([id, excludeId], _, onCleanup) => {
    let active = true;
    onCleanup(() => {
      active = false;
    });
    label.value = '';
    if (!id || id === '0') return;
    try {
      const { items } = await props.load({ nodeId: id, ...(excludeId ? { excludeId } : {}) });
      const item = items[0];
      if (active && item) label.value = item.treePath || name(item);
    } catch {
      // 请求层已提示，不清空已保存的父级。
    }
  },
  { immediate: true },
);

async function loadPage(pid?: string, page = 1) {
  const key = `more-${pid ?? 'root'}`;
  if (pending.has(key) || props.disabled) return;
  pending.add(key);
  const current = sequence;
  if (!pid) loading.value = true;
  try {
    const { items, total } = await props.load({
      page,
      pageSize: 100,
      ...(pid ? { pid } : {}),
      ...(props.excludeId ? { excludeId: props.excludeId } : {}),
    });
    if (sequence !== current) return;
    const nodes: Choice[] = items.map((item) => ({
      isLeaf: !item.hasChildren,
      label: name(item),
      pId: pid,
      value: item.id,
    }));
    if (page * 100 < total) {
      nodes.push({
        isLeaf: true,
        selectable: false,
        value: key,
        pId: pid,
        label: h(
          'button',
          {
            type: 'button',
            onClick: (event: MouseEvent) => {
              event.stopPropagation();
              void loadPage(pid, page + 1);
            },
          },
          $t('common.more'),
        ),
      });
    }
    options.value = [...options.value.filter((node) => node.value !== key), ...nodes];
    if (pid && page === 1) loadedKeys.value = [...loadedKeys.value, pid];
  } catch {
    // 请求失败后保留未加载状态，允许再次展开。
  } finally {
    if (sequence === current) {
      pending.delete(key);
      if (!pid) loading.value = false;
    }
  }
}

function reset() {
  ++sequence;
  pending.clear();
  options.value = [];
  loadedKeys.value = [];
  loading.value = false;
}

function open(visible: boolean) {
  reset();
  if (visible) void loadPage();
}

function change(next: unknown) {
  if (props.disabled) return;
  if (!next) value.value = undefined;
  else if (
    typeof next === 'object' &&
    'value' in next &&
    typeof next.value === 'string' &&
    !next.value.startsWith('more-')
  )
    value.value = next.value;
}

watch(() => props.excludeId, reset);
onBeforeUnmount(reset);
</script>

<template>
  <a-tree-select
    :disabled="disabled || undefined"
    :load-data="(node: { value?: number | string }) => loadPage(String(node.value))"
    :loading="loading"
    :placeholder="placeholder"
    :tree-data="options"
    :tree-data-simple-mode="{ id: 'value' }"
    :tree-loaded-keys="loadedKeys"
    :value="selection"
    allow-clear
    label-in-value
    tree-node-label-prop="label"
    @dropdown-visible-change="open"
    @update:value="change"
  />
</template>
