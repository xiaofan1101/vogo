<script setup lang="ts">
import type { CheckboxChangeEvent } from 'ant-design-vue/es/checkbox/interface';

import type { PermissionMenuNode } from './permission-menu-index';

import type { RoleApi } from '#/api/system/role';

import { computed, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

import { changeMenuGrant, grantPages } from './permission-draft';
import { buildPermissionMenuIndex } from './permission-menu-index';

defineOptions({ name: 'RoleFunctionPermissions' });
const props = defineProps<{
  disabled?: boolean;
  menus: RoleApi.PermissionMenu[];
  /** 角色保存时已有的菜单：不可授出的也能取消和重新勾回（见 changeMenuGrant）。 */
  retained?: string[];
  value: string[];
}>();
const emit = defineEmits<{ change: [string[]] }>();
const search = ref('');
const onlyGranted = ref(false);
const selected = ref<string[]>([]);
const activePageId = ref('');
const expanded = ref(new Set<string>());
const searchCollapsed = ref(new Set<string>());
const scrollContainer = ref<HTMLDivElement>();
const text = (key: string) => $t(`role-permissions.${key}`);
const title = (item: RoleApi.PermissionMenu) => item.title;
const index = computed(() => buildPermissionMenuIndex(props.menus));
const pages = computed(() => index.value.navigationPages);
const granted = computed(() => new Set(props.value));
const selectedIds = computed(() => new Set(selected.value));
const query = computed(() => search.value.trim().toLowerCase());
const filtering = computed(() => Boolean(query.value || onlyGranted.value));
const operations = (page: RoleApi.PermissionMenu) =>
  index.value.operationsByPage.get(page.id) ?? [];
const searchable = computed(
  () =>
    new Map(
      pages.value.map((page) => [
        page.id,
        [
          ...(index.value.navigationPaths.get(page.id) ?? []).map((item) => title(item)),
          page.path,
          page.authCode,
          ...operations(page).flatMap((item) => [title(item), item.authCode]),
        ]
          .join(' ')
          .toLowerCase(),
      ]),
    ),
);
const visiblePages = computed(() =>
  pages.value.filter(
    (page) =>
      (!onlyGranted.value || granted.value.has(page.id)) &&
      (!query.value || searchable.value.get(page.id)?.includes(query.value)),
  ),
);
const visibleIds = computed(() => {
  if (!filtering.value) return new Set(index.value.navigationPaths.keys());
  return new Set(
    visiblePages.value.flatMap((page) =>
      (index.value.navigationPaths.get(page.id) ?? []).map((item) => item.id),
    ),
  );
});
const visiblePageIds = computed(() => new Set(visiblePages.value.map((page) => page.id)));
const selectable = computed(() =>
  visiblePages.value.filter((page) => page.assignable).map((page) => page.id),
);
const activePage = computed(() =>
  visiblePages.value.find((page) => page.id === activePageId.value),
);
const currentPath = computed(() => index.value.navigationPaths.get(activePageId.value) ?? []);
const currentOperations = computed(() => (activePage.value ? operations(activePage.value) : []));
const grantedOperations = computed(
  () => currentOperations.value.filter((action) => granted.value.has(action.id)).length,
);
const grantedCount = computed(
  () => pages.value.filter((page) => granted.value.has(page.id)).length,
);
const moduleCounts = computed(
  () =>
    new Map(
      [...index.value.pagesByModule].map(([id, items]) => [
        id,
        { total: items.length, granted: items.filter((page) => granted.value.has(page.id)).length },
      ]),
    ),
);
const isExpanded = (id: string) =>
  filtering.value ? !searchCollapsed.value.has(id) : expanded.value.has(id);
const navigationRows = computed(() => {
  const result: { depth: number; hasChildren: boolean; node: PermissionMenuNode }[] = [];
  const pending = index.value.navigationRoots.toReversed().map((node) => ({ node, depth: 0 }));
  for (let entry = pending.pop(); entry; entry = pending.pop()) {
    const { node, depth } = entry;
    if (!visibleIds.value.has(node.menu.id)) continue;
    const children = node.children.filter((child) => visibleIds.value.has(child.menu.id));
    result.push({ node, depth, hasChildren: children.length > 0 });
    if (isExpanded(node.menu.id)) {
      for (const child of children.toReversed()) pending.push({ node: child, depth: depth + 1 });
    }
  }
  return result;
});
interface NavigationOption {
  value: string;
  title: string;
  selectable: boolean;
  children: NavigationOption[];
}
const mobileOptions = computed(() => {
  const options = (nodes: PermissionMenuNode[]): NavigationOption[] =>
    nodes
      .filter((node) => visibleIds.value.has(node.menu.id))
      .map((node) => ({
        value: node.menu.id,
        title: title(node.menu),
        selectable: node.menu.type === 2 && visiblePageIds.value.has(node.menu.id),
        children: options(node.children),
      }));
  return options(index.value.navigationRoots);
});
watch([search, onlyGranted], () => {
  selected.value = [];
  searchCollapsed.value.clear();
});
watch(
  visiblePages,
  (items) => {
    const ids = new Set(items.filter((page) => page.assignable).map((page) => page.id));
    selected.value = selected.value.filter((id) => ids.has(id));
    if (!items.some((page) => page.id === activePageId.value))
      activePageId.value = items[0]?.id ?? '';
  },
  { immediate: true },
);
watch(
  [activePageId, index],
  () => {
    for (const parent of currentPath.value.slice(0, -1)) expanded.value.add(parent.id);
    if (scrollContainer.value) scrollContainer.value.scrollTop = 0;
  },
  { immediate: true },
);
function toggle(id: string) {
  const target = filtering.value ? searchCollapsed.value : expanded.value;
  if (target.has(id)) target.delete(id);
  else target.add(id);
}
function select(id: string, checked: boolean) {
  if (props.disabled || !selectable.value.includes(id)) return;
  selected.value = checked
    ? [...new Set([...selected.value, id])]
    : selected.value.filter((value) => value !== id);
}
const retainedIds = computed(() => new Set(props.retained));
function changeable(menu: RoleApi.PermissionMenu) {
  return menu.assignable || retainedIds.value.has(menu.id);
}
function grant(id: string, checked: boolean) {
  const menu = index.value.byId.get(id);
  if (props.disabled || !menu || !changeable(menu)) return;
  emit('change', changeMenuGrant(props.value, id, checked, props.menus, props.retained));
}
function batch(mode: 'all' | 'none' | 'read') {
  if (props.disabled) return;
  emit('change', grantPages(props.value, selected.value, mode, props.menus));
}
</script>

<template>
  <div class="permission-split function-permission-layout">
    <aside class="permission-nav function-menu-nav">
      <div class="nav-label">
        {{ text('functionMenus')
        }}<span :title="text('grantedPages')">{{ grantedCount }} / {{ pages.length }}</span>
      </div>
      <a-input v-model:value="search" allow-clear :placeholder="text('findFunctions')">
        <template #prefix><IconifyIcon icon="lucide:search" /></template>
      </a-input>
      <div class="function-menu-filters">
        <a-checkbox v-model:checked="onlyGranted">{{ text('onlyGranted') }}</a-checkbox>
        <small>{{
          $t('role-permissions.functionPageTotal', { count: visiblePages.length })
        }}</small>
      </div>
      <a-tree-select
        class="mobile-resource"
        :value="activePageId || undefined"
        :tree-data="mobileOptions"
        :aria-label="text('chooseFunctionPage')"
        :placeholder="text('chooseFunctionPage')"
        tree-default-expand-all
        @change="(value: string) => (activePageId = value)"
      />
      <nav class="desktop-resources function-menu-tree" :aria-label="text('functionMenus')">
        <div
          v-for="{ node, depth, hasChildren } in navigationRows"
          :key="node.menu.id"
          class="function-menu-row"
          :class="{
            'is-active': activePageId === node.menu.id,
            'is-directory': node.menu.type === 1,
          }"
          :style="{ '--menu-depth': depth }"
          :data-menu-id="node.menu.id"
        >
          <button
            v-if="hasChildren"
            type="button"
            class="function-menu-toggle"
            :aria-expanded="isExpanded(node.menu.id)"
            :aria-label="$t('role-permissions.toggleFunctionMenu', { name: title(node.menu) })"
            @click="toggle(node.menu.id)"
          >
            <IconifyIcon
              :icon="isExpanded(node.menu.id) ? 'lucide:chevron-down' : 'lucide:chevron-right'"
            />
          </button>
          <span v-else class="function-menu-indent"></span>
          <a-checkbox
            v-if="node.menu.type === 2"
            :checked="selectedIds.has(node.menu.id)"
            :disabled="disabled || !node.menu.assignable || !visiblePageIds.has(node.menu.id)"
            :aria-label="$t('role-permissions.selectFunctionPage', { name: title(node.menu) })"
            @change="(event: CheckboxChangeEvent) => select(node.menu.id, event.target.checked)"
          />
          <button
            type="button"
            class="function-menu-title"
            :aria-current="activePageId === node.menu.id ? 'page' : undefined"
            :title="title(node.menu)"
            @click="
              node.menu.type === 2 && visiblePageIds.has(node.menu.id)
                ? (activePageId = node.menu.id)
                : toggle(node.menu.id)
            "
          >
            <span>{{ title(node.menu) }}</span>
            <small v-if="node.menu.type === 1">
              {{ moduleCounts.get(node.menu.id)?.granted ?? 0 }} /
              {{ moduleCounts.get(node.menu.id)?.total ?? 0 }}
            </small>
            <small v-else-if="!node.menu.assignable" :title="text(node.menu.reason)">
              <IconifyIcon icon="lucide:lock-keyhole" />
            </small>
            <small v-else :class="{ 'is-granted': granted.has(node.menu.id) }">
              {{ text(granted.has(node.menu.id) ? 'granted' : 'notGranted') }}
            </small>
          </button>
        </div>
        <p v-if="!navigationRows.length" class="resource-empty">{{ text('noResults') }}</p>
      </nav>
      <p class="nav-bottom">{{ text('functionSelectionHint') }}</p>
    </aside>
    <section class="permission-main">
      <div class="permission-batch function-batch-toolbar">
        <a-checkbox
          :checked="selectable.length > 0 && selected.length === selectable.length"
          :indeterminate="selected.length > 0 && selected.length < selectable.length"
          :disabled="disabled || !selectable.length"
          @change="
            (event: CheckboxChangeEvent) => (selected = event.target.checked ? [...selectable] : [])
          "
        >
          {{ $t('role-permissions.selectFunctionResults', { count: selectable.length }) }}
        </a-checkbox>
        <span class="muted">{{ text('selected') }} {{ selected.length }}</span>
        <div class="batch-actions">
          <a-button :disabled="disabled || !selected.length" @click="batch('read')">
            {{ text('grantRead') }}
          </a-button>
          <a-button :disabled="disabled || !selected.length" @click="batch('all')">
            {{ text('grantAll') }}
          </a-button>
          <a-button :disabled="disabled || !selected.length" @click="batch('none')">
            {{ text('revoke') }}
          </a-button>
          <a-button :disabled="!selected.length" @click="selected = []">
            {{ text('clearSelection') }}
          </a-button>
        </div>
      </div>
      <div ref="scrollContainer" class="permission-scroll function-page-scroll">
        <section v-if="activePage" class="function-page-panel" :data-page-id="activePage.id">
          <div class="permission-section-head">
            <div>
              <span class="muted function-menu-path">{{
                currentPath.slice(0, -1).map(title).join(' / ') || text('features')
              }}</span>
              <h2>{{ title(activePage) }}</h2>
              <p>{{ activePage.path }}</p>
            </div>
            <div class="permission-metric">
              <strong>{{ grantedOperations }} / {{ currentOperations.length }}</strong>
              <span>{{ text('grantedOperations') }}</span>
            </div>
          </div>
          <a-checkbox
            class="mobile-function-selection"
            :checked="selectedIds.has(activePage.id)"
            :disabled="disabled || !activePage.assignable"
            @change="(event: CheckboxChangeEvent) => select(activePage!.id, event.target.checked)"
          >
            {{ text('addToBatch') }}
          </a-checkbox>
          <a-alert
            v-if="!activePage.assignable"
            class="mb-4"
            type="info"
            show-icon
            :message="text(activePage.reason)"
          />
          <div class="function-entry-row">
            <div>
              <strong>{{ text('pageEntry') }}</strong>
              <p>{{ text('pageEntryHint') }}</p>
            </div>
            <a-checkbox
              class="entry-check"
              :checked="granted.has(activePage.id)"
              :disabled="disabled || !changeable(activePage)"
              @change="(event: CheckboxChangeEvent) => grant(activePage!.id, event.target.checked)"
            >
              {{ text('allowPageEntry') }}
            </a-checkbox>
          </div>
          <div class="function-operation-head">
            <h3>{{ text('pageOperations') }}</h3>
            <span class="muted">{{ text('featureDescription') }}</span>
          </div>
          <div v-if="currentOperations.length" class="function-actions">
            <a-checkbox
              v-for="action in currentOperations"
              :key="action.id"
              :title="action.authCode"
              :checked="granted.has(action.id)"
              :disabled="disabled || !changeable(activePage) || !changeable(action)"
              @change="(event: CheckboxChangeEvent) => grant(action.id, event.target.checked)"
            >
              <span class="function-action-label"
                ><strong>{{ title(action) }}</strong
                ><code>{{ action.authCode }}</code></span
              >
            </a-checkbox>
          </div>
          <a-empty v-else :description="text('noPageOperations')" />
        </section>
        <a-empty v-else :description="text('noResults')" />
      </div>
      <p class="permission-note"><IconifyIcon icon="lucide:info" />{{ text('entryRule') }}</p>
    </section>
  </div>
</template>
