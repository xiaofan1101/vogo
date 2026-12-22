<script setup lang="ts">
import type { VNode } from 'vue';

import type { DeptApi } from '#/api/system/dept';

import { computed, h, onBeforeUnmount, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { preferences } from '@vben/preferences';

import { DEPT_PAGE_SIZE, getDeptListApi } from '#/api/system/dept';
import { LAZY_TREE_ROOT, LAZY_TREE_SEARCH, useLazyTree } from '#/composables/use-lazy-tree';
import { $t } from '#/locales';

defineOptions({ name: 'DeptTreeSelect' });

const props = defineProps<{
  disabled?: boolean;
  /** 这个部门和它的下级不能选，也不能展开（如编辑部门时的上级不能是自己或下级）。 */
  excludeId?: string;
  /** 放在顶层最前面的固定选项，如「顶级部门」「未分配部门」。 */
  extraOptions?: { label: string; value: string }[];
  /** 已选部门查不到（不在操作人范围内）时显示的文字，默认显示部门 ID。 */
  missingLabel?: string;
  multiple?: boolean;
  placeholder?: string;
  /** 返回 false 的部门显示但不能选（如目录同步的、停用的部门）。 */
  selectable?: (item: DeptApi.Item) => boolean;
  /** 只列这个部门和它的下级。 */
  within?: string;
}>();

// 已选部门的名称（按编号回显或选中时得到），供表单摘要等显示用。
const emit = defineEmits<{ labels: [labels: ReadonlyMap<string, string>] }>();
const value = defineModel<string | string[] | undefined>('value');
// 没有部门查看权限时不请求部门，已选部门显示 missingLabel 或部门 ID。
const { hasAccessByCodes } = useAccess();
const canList = computed(() => hasAccessByCodes(['system:dept:list']));

const SEARCH_DELAY_MS = 300;
const MAX_KEYWORD = 64;
const MORE_PREFIX = 'more-';

interface Choice {
  disabled?: boolean;
  isLeaf: boolean;
  label: string | VNode;
  pId?: string;
  selectable?: boolean;
  value: string;
}

const keyword = ref('');
const search = ref('');
const labels = ref(new Map<string, string>());
let timer: ReturnType<typeof setTimeout> | undefined;

const tree = useLazyTree<DeptApi.Item>(({ page, pageSize, pid }) => {
  const scope = props.within ? { within: props.within } : {};
  if (pid === LAZY_TREE_SEARCH)
    return getDeptListApi({ ...scope, keyword: search.value, page, pageSize });
  return getDeptListApi({ ...scope, page, pageSize, ...(pid === LAZY_TREE_ROOT ? {} : { pid }) });
}, DEPT_PAGE_SIZE);

const extraValues = computed(
  () => new Set((props.extraOptions ?? []).map((option) => option.value)),
);
/** 选择框的值和选中事件可能是单个值、数组或空，统一成数组。 */
function asList<T>(current: null | T | T[] | undefined): T[] {
  if (Array.isArray(current)) return current;
  if (current === undefined || current === null || current === '') return [];
  return [current];
}
const ids = computed(() =>
  asList(value.value).filter((id) => id !== '0' && !extraValues.value.has(id)),
);

function excluded(item: DeptApi.Item) {
  return (
    !!props.excludeId &&
    (item.id === props.excludeId || !!item.treePath?.some((node) => node.id === props.excludeId))
  );
}

function pathLabel(item: DeptApi.Item) {
  return [...(item.treePath ?? []).map((node) => node.name), item.name].join(' / ');
}

function moreButton(pid: string): Choice {
  return {
    isLeaf: true,
    selectable: false,
    pId: pid === LAZY_TREE_ROOT || pid === LAZY_TREE_SEARCH ? undefined : pid,
    value: `${MORE_PREFIX}${pid}`,
    label: h(
      'button',
      {
        type: 'button',
        onClick: (event: MouseEvent) => {
          event.stopPropagation();
          void tree.loadPage(pid, true);
        },
      },
      $t('common.more'),
    ),
  };
}

const options = computed<Choice[]>(() => {
  const choices: Choice[] = (props.extraOptions ?? []).map((option) => ({
    ...option,
    isLeaf: true,
  }));
  const searching = tree.groups.value.has(LAZY_TREE_SEARCH);
  for (const [pid, group] of tree.groups.value) {
    for (const item of group.items) {
      const blocked = excluded(item);
      choices.push({
        disabled: blocked || (props.selectable ? !props.selectable(item) : false),
        isLeaf: searching || blocked || !item.hasChildren,
        label: searching ? pathLabel(item) : item.name,
        pId: pid === LAZY_TREE_ROOT || pid === LAZY_TREE_SEARCH ? undefined : pid,
        value: item.id,
      });
    }
    if (tree.hasMore(pid)) choices.push(moreButton(pid));
  }
  return choices;
});

const loadedKeys = computed(() =>
  [...tree.groups.value.keys()].filter((pid) => pid !== LAZY_TREE_ROOT && pid !== LAZY_TREE_SEARCH),
);

function labelOf(id: string) {
  const extra = props.extraOptions?.find((option) => option.value === id);
  return extra?.label ?? labels.value.get(id) ?? props.missingLabel ?? id;
}

const selection = computed(() => {
  const items = asList(value.value)
    .filter((id) => id !== '0' || extraValues.value.has(id))
    .map((id) => ({ label: labelOf(id), value: id }));
  return props.multiple ? items : items[0];
});

// 已选部门可能还没展开到：按编号回显名称，每批最多 100 个。
watch(
  [ids, () => preferences.app.locale],
  async ([selected, locale], previous, onCleanup) => {
    let active = true;
    onCleanup(() => {
      active = false;
    });
    if (previous && locale !== previous[1]) labels.value = new Map();
    const missing = canList.value ? selected.filter((id) => !labels.value.has(id)) : [];
    for (let i = 0; i < missing.length; i += DEPT_PAGE_SIZE) {
      try {
        const data = await getDeptListApi({ ids: missing.slice(i, i + DEPT_PAGE_SIZE) });
        if (!active) return;
        const next = new Map(labels.value);
        for (const item of data.items) next.set(item.id, item.name);
        labels.value = next;
      } catch {
        // 请求层已提示；取不到的部门显示 missingLabel 或部门 ID。
        if (!active) return;
      }
    }
  },
  { immediate: true },
);

function reload() {
  tree.reset();
  if (canList.value) void tree.loadPage(search.value ? LAZY_TREE_SEARCH : LAZY_TREE_ROOT);
}

function handleOpen(visible: boolean) {
  clearTimeout(timer);
  keyword.value = '';
  search.value = '';
  if (visible) reload();
  else tree.reset();
}

function handleSearch(text: string) {
  keyword.value = text;
  clearTimeout(timer);
  timer = setTimeout(() => {
    search.value = [...text.trim()].slice(0, MAX_KEYWORD).join('');
    reload();
  }, SEARCH_DELAY_MS);
}

function updateSelection(next: unknown) {
  const entries = asList(next);
  const selected: string[] = [];
  for (const entry of entries) {
    const id = String(typeof entry === 'object' && entry && 'value' in entry ? entry.value : entry);
    if (id.startsWith(MORE_PREFIX)) return;
    const item = tree.itemOf(id);
    if (item) labels.value = new Map(labels.value).set(id, item.name);
    selected.push(id);
  }
  value.value = props.multiple ? selected : selected[0];
  keyword.value = '';
}

watch(labels, (next) => emit('labels', next));
watch(
  () => props.within,
  () => tree.reset(),
);
onBeforeUnmount(() => clearTimeout(timer));
</script>

<template>
  <a-tree-select
    :disabled="disabled || undefined"
    :filter-tree-node="false"
    :load-data="(node: { value?: number | string }) => tree.loadPage(String(node.value))"
    :loading="tree.pending.value.has(LAZY_TREE_ROOT) || tree.pending.value.has(LAZY_TREE_SEARCH)"
    :multiple="!!multiple"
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
    @search="handleSearch"
    @update:value="updateSelection"
  />
</template>
