<script setup lang="ts">
import type { DefaultOptionType } from 'ant-design-vue/es/cascader';

import { onBeforeUnmount, ref, watch } from 'vue';

import { preferences } from '@vben/preferences';

import { getReferenceOptionsApi } from '#/api/core/reference';
import { referenceLabel, referencePath } from '#/composables/use-reference-labels';
import { $t } from '#/locales';

defineOptions({ name: 'ReferenceCascader' });
const props = defineProps<{ disabled?: boolean; placeholder?: string; table: string }>();
const value = defineModel<string>('value');

const options = ref<DefaultOptionType[]>([]);
const path = ref<string[]>([]);
const label = ref('');
const loading = ref(false);
let sequence = 0;

watch([() => props.table, () => preferences.app.locale], () => {
  ++sequence;
  loading.value = false;
  options.value = [];
});

watch(
  [value, () => props.table, () => preferences.app.locale],
  async ([id, table], _, onCleanup) => {
    let active = true;
    onCleanup(() => {
      active = false;
    });
    label.value = '';
    path.value = id && id !== '0' ? [id] : [];
    if (!id || id === '0' || !table) return;
    try {
      const { items } = await getReferenceOptionsApi({ ids: [id], includePath: true, table });
      if (!active || !items[0]) return;
      label.value = referencePath(items[0]);
      path.value = items[0].path?.map((item) => item.id) ?? [id];
    } catch {
      // 权限变化或网络异常时保留原 ID，不用空值覆盖已选记录。
    }
  },
  { immediate: true },
);

async function load(selected: DefaultOptionType[]) {
  const last = selected.at(-1);
  const more = last?.value === 'more';
  const owner = selected.at(more ? -2 : -1);
  const siblings = owner ? owner.children : options.value;
  if (
    props.disabled ||
    !props.table ||
    (!more && owner?.children) ||
    owner?.loading ||
    (!owner && loading.value)
  )
    return;
  const previous = more ? (siblings?.slice(0, -1) ?? []) : [];
  const current = sequence;
  if (owner) owner.loading = true;
  else loading.value = true;
  try {
    const { items } = await getReferenceOptionsApi({
      ...(more ? { afterId: String(previous.at(-1)?.value) } : {}),
      pid: String(owner?.value ?? '0'),
      table: props.table,
    });
    if (current !== sequence) return;
    const children: DefaultOptionType[] = [
      ...previous,
      ...items.map((item) => ({
        isLeaf: false,
        label: referenceLabel(item),
        value: item.id,
      })),
    ];
    if (items.length === 50)
      children.push({ value: 'more', label: $t('common.more'), isLeaf: false });
    if (owner) {
      owner.children = children;
      owner.isLeaf = children.length === 0;
      options.value = [...options.value];
    } else {
      options.value = children;
    }
  } catch {
    // 请求层提示失败，下次展开可以重试。
    if (owner && current === sequence) options.value = [...options.value];
  } finally {
    if (owner) owner.loading = false;
    else if (current === sequence) loading.value = false;
  }
}

function open(visible: boolean) {
  if (visible && !loading.value && options.value.length === 0) void load([]);
}

function change(next: unknown) {
  if (props.disabled || (Array.isArray(next) && next.at(-1) === 'more')) return;
  value.value = Array.isArray(next) && next.length > 0 ? String(next.at(-1)) : undefined;
}

onBeforeUnmount(() => {
  ++sequence;
});
</script>

<template>
  <a-cascader
    :disabled="disabled || undefined"
    :display-render="({ labels }: { labels: unknown[] }) => label || labels.join(' / ')"
    :load-data="load"
    :loading="loading"
    :options="options"
    :placeholder="placeholder"
    :value="path"
    allow-clear
    change-on-select
    @dropdown-visible-change="open"
    @update:value="change"
  />
</template>
