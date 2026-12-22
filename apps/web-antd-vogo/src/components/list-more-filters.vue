<script lang="ts" setup>
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import DeptTreeSelect from '#/components/dept-tree-select.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import {
  getFilterCalendarRange,
  getFilterDateRange,
  resetListFilters,
  setFilterCalendarRange,
  setFilterDateRange,
} from '#/utils/list-filters';

defineOptions({ name: 'ListMoreFilters' });
const props = defineProps<{ fields: ListFilterField[] }>();
const emit = defineEmits<{ search: [] }>();
// 只改对象里的字段，从不替换整个对象；页面用 :model-value 传入自己的 reactive 对象。
const values = defineModel<ListFilterValues>({ required: true });
// 部门筛选只取单个部门 ID：选择框的值是字符串，清空时是 undefined。
const deptValue = (key: string) => {
  const value = values.value[key];
  return typeof value === 'string' ? value : undefined;
};
function setDeptValue(key: string, value: string | string[] | undefined) {
  values.value[key] = typeof value === 'string' ? value : undefined;
}
const open = ref(false);
const fieldAccess = useFieldAccess();
const fieldKeyword = ref('');
watch(open, (visible) => {
  if (visible) fieldKeyword.value = '';
});
const visibleFields = computed(() =>
  props.fields.filter(
    (field) =>
      fieldAccess.canView(field.key) &&
      (!field.toKey || fieldAccess.canView(field.toKey)) &&
      field.label.toLocaleLowerCase().includes(fieldKeyword.value.trim().toLocaleLowerCase()),
  ),
);
watch(
  () => props.fields.filter((field) => !fieldAccess.canView(field.key)).map((field) => field.key),
  (hidden) => {
    for (const key of hidden) Reflect.deleteProperty(values.value, key);
  },
);
const count = computed(() => {
  const params = Object.fromEntries(
    Object.entries(values.value).filter(
      ([, value]) =>
        value !== undefined && value !== null && (typeof value !== 'string' || value.trim() !== ''),
    ),
  );
  return props.fields.filter(
    (field) =>
      params[field.key] !== undefined || (field.toKey && params[field.toKey] !== undefined),
  ).length;
});
const groups = computed(() =>
  [
    { key: 'business', fields: visibleFields.value.filter((field) => field.group !== 'audit') },
    { key: 'audit', fields: visibleFields.value.filter((field) => field.group === 'audit') },
  ].filter((group) => group.fields.length > 0),
);

function apply() {
  open.value = false;
  emit('search');
}
function clear() {
  resetListFilters(values.value);
  apply();
}
</script>

<template>
  <a-popover v-model:open="open" placement="bottomLeft" trigger="click">
    <template #content>
      <div class="list-more-filters">
        <div v-if="fields.length > 10" class="list-more-filters__header">
          <span class="list-more-filters__count">
            {{ $t('listFilter.conditionCount', { count: fields.length }) }}
          </span>
          <a-input
            v-model:value="fieldKeyword"
            class="list-more-filters__lookup"
            :placeholder="$t('listFilter.findCondition')"
            :aria-label="$t('listFilter.findCondition')"
            allow-clear
          />
        </div>
        <div class="list-more-filters__scroll">
          <a-empty v-if="!visibleFields.length" :description="$t('listFilter.noCondition')" />
          <section v-for="group in groups" :key="group.key" class="list-more-filters__section">
            <div v-if="groups.length > 1" class="list-more-filters__heading">
              {{ $t(`listFilter.groups.${group.key}`) }}
            </div>
            <div class="list-more-filters__fields">
              <label
                v-for="field in group.fields"
                :key="field.key"
                class="list-more-filters__field"
                :class="{
                  'list-more-filters__field--wide': ['date-range', 'calendar-range'].includes(
                    field.kind ?? '',
                  ),
                }"
              >
                <span>{{ field.label }}</span>
                <HistoryRangePicker
                  v-if="field.kind === 'date-range'"
                  :value="getFilterDateRange(values, field.key, field.toKey!)"
                  @update:value="
                    (dates: [string, string] | undefined) =>
                      setFilterDateRange(values, field.key, field.toKey!, dates)
                  "
                />
                <HistoryRangePicker
                  v-else-if="field.kind === 'calendar-range'"
                  :show-time="false"
                  value-format="YYYY-MM-DD"
                  :value="getFilterCalendarRange(values, field.key, field.toKey!)"
                  @update:value="
                    (dates: [string, string] | undefined) =>
                      setFilterCalendarRange(values, field.key, field.toKey!, dates)
                  "
                />
                <div v-else-if="field.kind === 'number-range'" class="list-more-filters__range">
                  <a-input-number
                    v-model:value="values[field.key]"
                    :aria-label="`${field.label} ${$t('listFilter.minimum')}`"
                    :placeholder="$t('listFilter.minimum')"
                    :precision="field.integer ? 0 : undefined"
                    string-mode
                  />
                  <span>–</span>
                  <a-input-number
                    v-model:value="values[field.toKey!]"
                    :aria-label="`${field.label} ${$t('listFilter.maximum')}`"
                    :placeholder="$t('listFilter.maximum')"
                    :precision="field.integer ? 0 : undefined"
                    string-mode
                  />
                </div>
                <DeptTreeSelect
                  v-else-if="field.kind === 'dept'"
                  :value="deptValue(field.key)"
                  :placeholder="$t('listFilter.all')"
                  @update:value="setDeptValue(field.key, $event)"
                />
                <a-select
                  v-else-if="field.kind === 'select'"
                  v-model:value="values[field.key]"
                  :options="field.options"
                  :placeholder="$t('listFilter.all')"
                  allow-clear
                  show-search
                  option-filter-prop="label"
                />
                <a-input
                  v-else
                  v-model:value="values[field.key]"
                  :placeholder="field.label"
                  allow-clear
                  :maxlength="200"
                  @press-enter="apply"
                />
              </label>
            </div>
          </section>
        </div>
        <div class="list-more-filters__actions">
          <a-button @click="clear">{{ $t('listFilter.clear') }}</a-button>
          <a-button type="primary" @click="apply">{{ $t('common.search') }}</a-button>
        </div>
      </div>
    </template>
    <a-button class="list-more-filters__trigger" :type="count ? 'primary' : 'default'">
      <IconifyIcon icon="lucide:sliders-horizontal" />
      {{ $t('listFilter.more') }}<span v-if="count">({{ count }})</span>
    </a-button>
  </a-popover>
</template>

<style scoped>
.list-more-filters {
  width: 600px;
  max-width: calc(100vw - 64px);
}

.list-more-filters__scroll {
  max-height: min(60vh, 600px);
  padding-block: 2px 4px;
  padding-inline: 2px 8px;
  overflow: auto;
  scrollbar-gutter: stable;
  overscroll-behavior: contain;
  scrollbar-color: hsl(var(--border)) transparent;
  scrollbar-width: thin;
}

.list-more-filters__header {
  display: flex;
  gap: 16px;
  align-items: center;
  margin-bottom: 16px;
}

.list-more-filters__count {
  flex-shrink: 0;
  font-weight: 600;
}

.list-more-filters__lookup {
  flex: 1;
  min-width: 0;
}

.list-more-filters__section + .list-more-filters__section {
  margin-top: 24px;
}

.list-more-filters__heading {
  margin-bottom: 12px;
  font-weight: 600;
}

.list-more-filters__range {
  display: flex;
  gap: 6px;
  align-items: center;
}

.list-more-filters__range :deep(.ant-input-number) {
  width: 100%;
  min-width: 0;
}

.list-more-filters__fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.list-more-filters__field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.list-more-filters__field--wide {
  grid-column: 1 / -1;
}

.list-more-filters__actions {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
  margin-top: 20px;
}

.list-more-filters__trigger {
  display: inline-flex;
  gap: 6px;
  align-items: center;
}

@media (max-width: 575px) {
  .list-more-filters__fields {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
