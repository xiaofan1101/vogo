<script setup lang="ts">
import type { RoleApi } from '#/api/system/role';

import { computed, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';
import { localizeBuiltInMenuTitle } from '#/utils/navigation';

import { changeMenuGrant, grantPages } from './permission-draft';
import { buildPermissionMenuIndex } from './permission-menu-index';
defineOptions({ name: 'RoleFunctionPermissions' });
const props = defineProps<{
  disabled?: boolean;
  menus: RoleApi.PermissionMenu[];
  value: string[];
}>();
const emit = defineEmits<{ change: [string[]] }>();
const module = ref('all');
const search = ref('');
const onlyGranted = ref(false);
const selected = ref<string[]>([]);
const currentPage = ref(1);
const pageSize = 10;
const scrollContainer = ref<HTMLDivElement>();
const text = (key: string) => $t(`role-permissions.${key}`);
const title = (item: RoleApi.PermissionMenu) => localizeBuiltInMenuTitle(item);
const index = computed(() => buildPermissionMenuIndex(props.menus));
const modules = computed(() => index.value.modules);
const pages = computed(() => index.value.pages);
const granted = computed(() => new Set(props.value));
const selectedIds = computed(() => new Set(selected.value));
const modulePages = computed(() =>
  module.value === 'all' ? pages.value : (index.value.pagesByModule.get(module.value) ?? []),
);
const operations = (page: RoleApi.PermissionMenu) =>
  index.value.operationsByPage.get(page.id) ?? [];
const searchable = computed(
  () =>
    new Map(
      pages.value.map((page) => [
        page.id,
        [
          title(page),
          page.path,
          ...operations(page).flatMap((item) => [title(item), item.authCode]),
        ]
          .join(' ')
          .toLowerCase(),
      ]),
    ),
);
const visiblePages = computed(() =>
  modulePages.value.filter((page) => {
    const query = search.value.trim().toLowerCase();
    return (
      (!onlyGranted.value || granted.value.has(page.id)) &&
      (!query || searchable.value.get(page.id)?.includes(query))
    );
  }),
);
const renderedPages = computed(() =>
  visiblePages.value.slice((currentPage.value - 1) * pageSize, currentPage.value * pageSize),
);
const selectable = computed(() =>
  visiblePages.value.filter((item) => item.assignable).map((item) => item.id),
);
watch([module, search, onlyGranted], () => {
  selected.value = [];
  currentPage.value = 1;
});
watch(visiblePages, (pages) => {
  const ids = new Set(pages.filter((page) => page.assignable).map((page) => page.id));
  selected.value = selected.value.filter((id) => ids.has(id));
  currentPage.value = Math.min(currentPage.value, Math.max(1, Math.ceil(pages.length / pageSize)));
});
watch(currentPage, () => {
  if (scrollContainer.value) scrollContainer.value.scrollTop = 0;
});
watch(modules, (items) => {
  if (module.value !== 'all' && !items.some((item) => item.id === module.value))
    module.value = 'all';
});
function select(id: string, checked: boolean) {
  selected.value = checked
    ? [...selected.value, id]
    : selected.value.filter((value) => value !== id);
}
function grant(id: string, checked: boolean) {
  emit('change', changeMenuGrant(props.value, id, checked, props.menus));
}
function batch(mode: 'all' | 'none' | 'read') {
  emit('change', grantPages(props.value, selected.value, mode, props.menus));
}
const grantedCount = computed(
  () => pages.value.filter((page) => granted.value.has(page.id)).length,
);
const moduleGrantedCount = computed(
  () => modulePages.value.filter((page) => granted.value.has(page.id)).length,
);
const counts = computed(
  () =>
    new Map(
      modules.value.map((item) => [
        item.id,
        (index.value.pagesByModule.get(item.id) ?? []).filter((page) => granted.value.has(page.id))
          .length,
      ]),
    ),
);
</script>

<template>
  <div class="permission-split">
    <aside class="permission-nav">
      <div class="nav-label">
        {{ text('functionModules') }} <span>{{ pages.length }}</span>
      </div>
      <a-select
        class="mobile-resource"
        :value="module"
        :options="[
          { value: 'all', label: text('allModules') },
          ...modules.map((item) => ({ value: item.id, label: title(item) })),
        ]"
        @change="(value: string) => (module = value)"
      />
      <nav class="desktop-resources" :aria-label="text('functionModules')">
        <button :class="{ active: module === 'all' }" @click="module = 'all'">
          <span>{{ text('allModules') }}</span><small>{{ grantedCount }} / {{ pages.length }}</small>
        </button>
        <button
          v-for="item in modules"
          :key="item.id"
          :class="{ active: module === item.id }"
          @click="module = item.id"
        >
          <span>{{ title(item) }}</span><small>{{ counts.get(item.id) || 0 }}</small>
        </button>
      </nav>
    </aside>
    <section class="permission-main">
      <div class="permission-section-head">
        <div>
          <span class="muted">{{ text('features') }}</span>
          <h2>
            {{
              module === 'all'
                ? text('allModules')
                : title(modules.find((item) => item.id === module)!)
            }}
          </h2>
          <p>{{ text('featureDescription') }}</p>
        </div>
        <div class="permission-metric">
          <strong>{{ moduleGrantedCount }}</strong><span>{{ text('grantedPages') }}</span>
        </div>
      </div>
      <div class="permission-search">
        <a-input v-model:value="search" allow-clear :placeholder="text('findFunctions')">
          <template #prefix><IconifyIcon icon="lucide:search" /></template>
</a-input><a-checkbox v-model:checked="onlyGranted">{{ text('onlyGranted') }}</a-checkbox>
      </div>
      <div class="permission-batch">
        <a-checkbox
          :checked="selectable.length > 0 && selected.length === selectable.length"
          :indeterminate="selected.length > 0 && selected.length < selectable.length"
          :disabled="disabled || !selectable.length"
          @change="(event: any) => (selected = event.target.checked ? [...selectable] : [])"
        >
          {{ text('selectResults') }}
</a-checkbox><span class="muted">{{ text('selected') }} {{ selected.length }}</span>
        <div class="batch-actions">
          <a-button :disabled="disabled || !selected.length" @click="batch('read')">
            {{ text('grantRead') }}
</a-button><a-button :disabled="disabled || !selected.length" @click="batch('all')">
            {{ text('grantAll') }}
</a-button><a-button :disabled="disabled || !selected.length" @click="batch('none')">
            {{ text('revoke') }}
          </a-button>
        </div>
      </div>
      <div ref="scrollContainer" class="permission-scroll">
        <a-empty v-if="!visiblePages.length" :description="text('noResults')" />
        <article v-for="page in renderedPages" :key="page.id" class="function-card">
          <header>
            <a-checkbox
              :checked="selectedIds.has(page.id)"
              :disabled="disabled || !page.assignable"
              @change="(event: any) => select(page.id, event.target.checked)"
            />
            <div>
              <strong>{{ title(page) }}</strong><code>{{ page.path }}</code>
            </div>
            <a-tag v-if="!page.assignable">{{ text(page.reason) }}</a-tag><a-checkbox
              class="entry-check"
              :checked="granted.has(page.id)"
              :disabled="disabled || !page.assignable"
              @change="(event: any) => grant(page.id, event.target.checked)"
            >
              {{ text('pageEntry') }}
            </a-checkbox>
          </header>
          <div class="function-actions">
            <a-checkbox
              v-for="action in operations(page)"
              :key="action.id"
              :title="action.authCode"
              :checked="granted.has(action.id)"
              :disabled="disabled || !page.assignable || !action.assignable"
              @change="(event: any) => grant(action.id, event.target.checked)"
            >
              {{ title(action) }}
            </a-checkbox>
          </div>
        </article>
      </div>
      <div v-if="visiblePages.length" class="function-pagination">
        <span class="muted">{{
          $t('role-permissions.functionPageTotal', { count: visiblePages.length })
        }}</span>
        <a-pagination
          v-model:current="currentPage"
          :page-size="pageSize"
          :total="visiblePages.length"
          :show-size-changer="false"
          :hide-on-single-page="true"
          size="small"
        />
      </div>
      <p class="permission-note"><IconifyIcon icon="lucide:info" />{{ text('entryRule') }}</p>
    </section>
  </div>
</template>
