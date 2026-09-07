<script lang="ts" setup>
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';

import HistoryRangePicker from '#/components/history-range-picker.vue';
import { $t } from '#/locales';
import {
  buildListFilterParams,
  getFilterDateRange,
  resetListFilters,
  setFilterDateRange,
} from '#/utils/list-filters';

defineOptions({ name: 'ListMoreFilters' });
const props = defineProps<{ fields: ListFilterField[] }>();
const emit = defineEmits<{ search: [] }>();
const values = defineModel<ListFilterValues>({ required: true });
const open = ref(false);
const count = computed(() => {
  const params = buildListFilterParams(values.value);
  return props.fields.filter(
    (field) =>
      params[field.key] !== undefined || (field.toKey && params[field.toKey] !== undefined),
  ).length;
});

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
        <div class="list-more-filters__fields">
          <label
            v-for="field in fields"
            :key="field.key"
            class="list-more-filters__field"
            :class="{ 'list-more-filters__field--wide': field.kind === 'date-range' }"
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
  width: 480px;
  max-width: calc(100vw - 64px);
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
