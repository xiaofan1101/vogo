<script setup lang="ts">
import type { RoleApi } from '#/api/system/role';

import { computed, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

import { groupFieldResources } from './field-resource-groups';
import { fieldResourceTitle } from './field-resource-titles';

defineOptions({ name: 'RoleFieldResourceNavigation' });
const props = defineProps<{
  menus?: RoleApi.PermissionMenu[];
  permissions: string[];
  resources: RoleApi.FieldPermissionResource[];
  value: string;
}>();
const emit = defineEmits<{ filter: []; select: [string] }>();
const search = ref('');
const expanded = ref(new Set<string>());
const searchCollapsed = ref(new Set<string>());
const text = (key: string) => $t(`role-permissions.${key}`);
const name = (item: RoleApi.FieldPermissionResource) => fieldResourceTitle(item, props.menus);
const groups = computed(() => groupFieldResources(props.resources));
const term = computed(() => search.value.trim().toLowerCase());
const visibleGroups = computed(() =>
  groups.value
    .map((group) => ({
      ...group,
      resources: group.resources.filter((resource) =>
        [
          text(`resourceModules.${group.module}`),
          group.module,
          resource.code,
          name(resource),
          resource.name,
          ...resource.fields.flatMap((field) => [field.name, field.code]),
        ]
          .join(' ')
          .toLowerCase()
          .includes(term.value),
      ),
    }))
    .filter((group) => group.resources.length),
);
const options = computed(() =>
  visibleGroups.value.map((group) => ({
    label: text(`resourceModules.${group.module}`),
    options: group.resources.map((resource) => ({ value: resource.code, label: name(resource) })),
  })),
);
const configured = computed(
  () => new Set(props.permissions.map((value) => value.slice(0, value.lastIndexOf(':')))),
);
const hasConfiguration = (resource: RoleApi.FieldPermissionResource) =>
  resource.fields.some((field) => configured.value.has(`${resource.code}.${field.code}`));
const isExpanded = (module: string) =>
  term.value ? !searchCollapsed.value.has(module) : expanded.value.has(module);
function toggle(module: string) {
  const target = term.value ? searchCollapsed.value : expanded.value;
  if (target.has(module)) target.delete(module);
  else target.add(module);
}
watch(search, () => {
  searchCollapsed.value.clear();
  emit('filter');
});
watch(
  [() => props.value, groups],
  () => {
    const current = groups.value.find((group) =>
      group.resources.some((resource) => resource.code === props.value),
    );
    if (current) expanded.value.add(current.module);
  },
  { immediate: true },
);
</script>

<template>
  <aside class="permission-nav field-resource-nav">
    <div class="nav-label">
      {{ text('businessResources') }}<span>{{ resources.length }}</span>
    </div>
    <a-input v-model:value="search" allow-clear :placeholder="text('findResource')">
      <template #prefix><IconifyIcon icon="lucide:search" /></template>
    </a-input>
    <a-select
      class="mobile-resource"
      :value="value"
      :options="options"
      :aria-label="text('businessResources')"
      @change="(value: string) => emit('select', value)"
    />
    <nav class="desktop-resources" :aria-label="text('businessResources')">
      <section v-for="group in visibleGroups" :key="group.module" class="resource-module">
        <button
          type="button"
          class="resource-module-toggle"
          :data-module="group.module"
          :aria-expanded="isExpanded(group.module)"
          @click="toggle(group.module)"
        >
          <span
            ><IconifyIcon
              :icon="isExpanded(group.module) ? 'lucide:chevron-down' : 'lucide:chevron-right'"
            />{{ text(`resourceModules.${group.module}`) }}</span
          >
          <small>{{ group.resources.length }}</small>
        </button>
        <template v-if="isExpanded(group.module)">
          <button
            v-for="resource in group.resources"
            :key="resource.code"
            type="button"
            class="resource-entry"
            :class="{ active: value === resource.code }"
            :data-resource="resource.code"
            :aria-current="value === resource.code ? 'true' : undefined"
            @click="emit('select', resource.code)"
          >
            <span :title="name(resource)">{{ name(resource) }}</span>
            <small
              >{{ resource.fields.length
              }}<template v-if="hasConfiguration(resource)">
                · {{ text('configured') }}</template
              ></small
            >
          </button>
        </template>
      </section>
      <p v-if="!visibleGroups.length" class="resource-empty muted" role="status">
        {{ text('noResults') }}
      </p>
    </nav>
    <p class="nav-bottom muted">{{ text('fieldBoundary') }}</p>
  </aside>
</template>
