<script setup lang="ts">
import type { CheckboxChangeEvent } from 'ant-design-vue/es/checkbox/interface';
import type { RadioChangeEvent } from 'ant-design-vue/es/radio/interface';

import type { FieldPermissionMode } from './field-permission-matrix';

import type { RoleApi } from '#/api/system/role';

import { computed, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';
import { joinList } from '#/utils/list-text';

import { getFieldPermissionMode, setFieldPermissionMode } from './field-permission-matrix';
import FieldResourceNavigation from './field-resource-navigation.vue';
import { fieldResourceTitle } from './field-resource-titles';
defineOptions({ name: 'RoleFieldPermissions' });
const props = defineProps<{
  disabled?: boolean;
  menuIds: string[];
  menus: RoleApi.PermissionMenu[];
  resources: RoleApi.FieldPermissionResource[];
  value: string[];
}>();
const emit = defineEmits<{ change: [string[]] }>();
const resourceId = ref(props.resources[0]?.code || '');
const search = ref('');
const customized = ref(false);
const selected = ref<string[]>([]);
const sensitive = ref(false);
const text = (key: string) => $t(`role-permissions.${key}`);
const resourceName = (item: RoleApi.FieldPermissionResource) =>
  fieldResourceTitle(item, props.menus);
const modes: FieldPermissionMode[] = ['hidden', 'readonly', 'editable'];
const hasFunctionAccess = computed(() =>
  resource.value?.permissions?.some((code) =>
    props.menus.some((menu) => menu.authCode === code && props.menuIds.includes(menu.id)),
  ),
);
const sourceLabel = (field: RoleApi.FieldPermissionField) =>
  joinList(
    (field.sources || []).map((ref) => {
      const resource = props.resources.find((item) => ref.startsWith(`${item.code}.`));
      const source = resource?.fields.find((item) => ref === `${resource.code}.${item.code}`);
      return resource && source ? `${resourceName(resource)} / ${source.name}` : ref;
    }),
  );
const resource = computed(
  () => props.resources.find((item) => item.code === resourceId.value) || props.resources[0],
);
const explicit = (field: RoleApi.FieldPermissionField) =>
  props.value.some((code) => code.startsWith(`${resource.value?.code}.${field.code}:`));
const mode = (field: RoleApi.FieldPermissionField) =>
  getFieldPermissionMode(props.value, resource.value?.code ?? '', field);
const allowed = (field: RoleApi.FieldPermissionField, mode: FieldPermissionMode) =>
  !field.fixedReason && (field.allowedModes || modes).includes(mode);
const visible = computed(() =>
  (resource.value?.fields || []).filter(
    (field) =>
      (!sensitive.value || field.sensitive) &&
      (!customized.value || explicit(field)) &&
      `${field.name} ${field.code}`.toLowerCase().includes(search.value.trim().toLowerCase()),
  ),
);
const selectable = computed(() =>
  visible.value.filter((field) => !field.fixedReason).map((field) => field.code),
);
const groups = computed(() => [
  ...new Set(visible.value.map((field) => field.group || 'business')),
]);
watch([resourceId, search, sensitive, customized], () => {
  selected.value = [];
});
watch(visible, (fields) => {
  selected.value = selected.value.filter((id) => fields.some((field) => field.code === id));
});
function canBatch(mode: FieldPermissionMode) {
  return (
    !props.disabled &&
    selected.value.length > 0 &&
    selected.value.every((code) => {
      const field = resource.value?.fields.find((item) => item.code === code);
      return field && allowed(field, mode);
    })
  );
}
function change(codes: string[], mode?: FieldPermissionMode) {
  if (!resource.value || props.disabled) return;
  const resourceCode = resource.value.code;
  let result = [...props.value];
  for (const code of codes) {
    result = mode
      ? setFieldPermissionMode(result, resourceCode, code, mode)
      : result.filter((value) => !value.startsWith(`${resourceCode}.${code}:`));
  }
  emit('change', result);
}
</script>
<template>
  <div class="permission-split">
    <FieldResourceNavigation
      :resources="resources"
      :value="resource?.code || ''"
      :permissions="value"
      :menus="menus"
      @select="resourceId = $event"
      @filter="selected = []"
    />
    <section v-if="resource" class="permission-main">
      <div class="permission-section-head">
        <div>
          <span class="muted">{{ resource.code }}</span>
          <h2>{{ resourceName(resource) }}</h2>
          <p>{{ text('fieldDescription') }}</p>
        </div>
        <div class="field-metrics">
          <div v-for="item in modes" :key="item" class="permission-metric">
            <strong>{{ resource.fields.filter((field) => mode(field) === item).length }}</strong
            ><span>{{ text(item) }}</span>
          </div>
        </div>
      </div>
      <a-alert
        v-if="!hasFunctionAccess"
        class="field-function-notice"
        type="info"
        show-icon
        :message="text('functionPrerequisite')"
      />
      <div class="permission-search">
        <a-input v-model:value="search" allow-clear :placeholder="text('findField')">
          <template #prefix><IconifyIcon icon="lucide:search" /></template> </a-input
        ><a-checkbox v-model:checked="sensitive">{{ text('onlySensitive') }}</a-checkbox
        ><a-checkbox v-model:checked="customized">{{ text('onlyCustomized') }}</a-checkbox>
      </div>
      <div class="permission-batch">
        <a-checkbox
          :disabled="disabled || !selectable.length"
          :checked="selectable.length > 0 && selected.length === selectable.length"
          :indeterminate="selected.length > 0 && selected.length < selectable.length"
          @change="
            (event: CheckboxChangeEvent) => (selected = event.target.checked ? [...selectable] : [])
          "
        >
          {{ text('selectResults') }} </a-checkbox
        ><span class="muted">{{ text('selected') }} {{ selected.length }}</span>
        <div class="batch-actions">
          <a-button
            v-for="item in modes"
            :key="item"
            :disabled="!canBatch(item)"
            @click="change(selected, item)"
          >
            {{ text(`set.${item}`) }} </a-button
          ><a-button :disabled="disabled || !selected.length" @click="change(selected)">
            {{ text('restoreDefault') }} </a-button
          ><a-button type="text" :disabled="!selected.length" @click="selected = []">
            {{ text('clearSelection') }}
          </a-button>
        </div>
      </div>
      <div class="permission-scroll field-table">
        <div class="field-table-head field-grid">
          <span></span><span>{{ text('field') }}</span
          ><span>{{ text('nature') }}</span
          ><span>{{ text('accessMode') }}</span
          ><span>{{ text('source') }}</span>
        </div>
        <a-empty v-if="!visible.length" :description="text('noResults')" />
        <template v-for="group in groups" :key="group">
          <div class="field-group">
            {{ text(`groups.${group}`) }}
            <span>{{
              visible.filter((field) => (field.group || 'business') === group).length
            }}</span>
          </div>
          <div
            v-for="field in visible.filter((field) => (field.group || 'business') === group)"
            :key="field.code"
            class="field-grid field-row"
          >
            <a-checkbox
              :checked="selected.includes(field.code)"
              :aria-label="field.name"
              :disabled="disabled || !!field.fixedReason"
              @change="
                (event: CheckboxChangeEvent) =>
                  (selected = event.target.checked
                    ? [...selected, field.code]
                    : selected.filter((code) => code !== field.code))
              "
            />
            <div class="field-name">
              <strong>{{ field.name }}</strong
              ><code>{{ field.code }}</code>
            </div>
            <span class="field-nature"
              ><a-tag :color="field.sensitive ? 'orange' : undefined">{{
                text(field.fixedReason ? 'fixed' : field.sensitive ? 'sensitive' : 'normal')
              }}</a-tag></span
            >
            <div class="field-access">
              <span v-if="field.fixedReason" class="muted"
                ><IconifyIcon icon="lucide:lock-keyhole" />
                {{ text(`fixedReasons.${field.fixedReason}`) }}</span
              ><a-radio-group
                v-else
                :value="mode(field)"
                size="small"
                :disabled="disabled"
                @change="(event: RadioChangeEvent) => change([field.code], event.target.value)"
              >
                <a-radio-button
                  v-for="item in modes"
                  :key="item"
                  :value="item"
                  :disabled="!allowed(field, item)"
                >
                  {{ text(item) }}
                </a-radio-button>
              </a-radio-group>
            </div>
            <span class="field-source" :class="{ customized: explicit(field) }"
              >• {{ text(explicit(field) ? 'customized' : 'default')
              }}<a-tooltip
                v-if="field.sources?.length"
                :title="`${text('sourceConstraint')} ${sourceLabel(field)}`"
                ><span class="field-source-hint" tabindex="0"
                  ><IconifyIcon icon="lucide:link" />{{ text('linkedSource') }}</span
                ></a-tooltip
              ></span
            >
          </div>
        </template>
      </div>
      <p class="permission-note"><IconifyIcon icon="lucide:info" />{{ text('fieldMergeRule') }}</p>
    </section>
    <a-empty v-else :description="text('noResults')" />
  </div>
</template>
