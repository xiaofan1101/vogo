<script setup lang="ts">
import type { RoleApi } from '#/api/system/role';

import { computed, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';
import { localizeBuiltInMenuTitle } from '#/utils/navigation';

import { changeMenuGrant, descendants, grantPages } from './permission-draft';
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
const text = (key: string) => $t(`role-permissions.${key}`);
const title = (item: RoleApi.PermissionMenu) => localizeBuiltInMenuTitle(item);
const modules = computed(() =>
  props.menus.filter(
    (item) =>
      item.type === 1 && (item.pid === '0' || !props.menus.some((other) => other.id === item.pid)),
  ),
);
const pages = computed(() => props.menus.filter((item) => item.type === 2));
const modulePages = computed(() => {
  const ids = new Set(descendants(module.value, props.menus));
  return pages.value.filter((item) => module.value === 'all' || ids.has(item.id));
});
const operations = (page: RoleApi.PermissionMenu) => {
  const ids = new Set(descendants(page.id, props.menus));
  return props.menus.filter((item) => item.type === 3 && ids.has(item.id));
};
const visiblePages = computed(() =>
  modulePages.value.filter((page) => {
    const query = search.value.trim().toLowerCase();
    return (
      (!onlyGranted.value || props.value.includes(page.id)) &&
      (!query ||
        [
          title(page),
          page.path,
          ...operations(page).flatMap((item) => [title(item), item.authCode]),
        ]
          .join(' ')
          .toLowerCase()
          .includes(query))
    );
  }),
);
const selectable = computed(() =>
  visiblePages.value.filter((item) => item.assignable).map((item) => item.id),
);
watch([module, search, onlyGranted], () => {
  selected.value = [];
});
watch(visiblePages, (pages) => {
  selected.value = selected.value.filter((id) => pages.some((page) => page.id === id));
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
const count = (id: string) =>
  pages.value.filter(
    (page) => descendants(id, props.menus).includes(page.id) && props.value.includes(page.id),
  ).length;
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
          <span>{{ text('allModules') }}</span><small>{{ pages.filter((page) => value.includes(page.id)).length }} /
            {{ pages.length }}</small>
        </button>
        <button
          v-for="item in modules"
          :key="item.id"
          :class="{ active: module === item.id }"
          @click="module = item.id"
        >
          <span>{{ title(item) }}</span><small>{{ count(item.id) }}</small>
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
          <strong>{{ modulePages.filter((page) => value.includes(page.id)).length }}</strong><span>{{ text('grantedPages') }}</span>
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
      <div class="permission-scroll">
        <a-empty v-if="!visiblePages.length" :description="text('noResults')" />
        <article v-for="page in visiblePages" :key="page.id" class="function-card">
          <header>
            <a-checkbox
              :checked="selected.includes(page.id)"
              :disabled="disabled || !page.assignable"
              @change="(event: any) => select(page.id, event.target.checked)"
            />
            <div>
              <strong>{{ title(page) }}</strong><code>{{ page.path }}</code>
            </div>
            <a-tag v-if="!page.assignable">{{ text(page.reason) }}</a-tag><a-checkbox
              class="entry-check"
              :checked="value.includes(page.id)"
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
              :checked="value.includes(action.id)"
              :disabled="disabled || !page.assignable || !action.assignable"
              @change="(event: any) => grant(action.id, event.target.checked)"
            >
              {{ title(action) }}
            </a-checkbox>
          </div>
        </article>
      </div>
      <p class="permission-note"><IconifyIcon icon="lucide:info" />{{ text('entryRule') }}</p>
    </section>
  </div>
</template>
