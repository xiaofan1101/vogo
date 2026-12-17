<script setup lang="ts">
import { formatListTotal } from '#/composables/use-list-total';

defineOptions({ name: 'ListPagination', inheritAttrs: false });

withDefaults(
  defineProps<{
    total: number;
    pageSize: number;
    loading?: boolean;
    hideOnSinglePage?: boolean;
    showTotal?: (total: number) => string;
  }>(),
  { showTotal: formatListTotal },
);
</script>

<template>
  <a-pagination
    v-if="total > 0 && (!hideOnSinglePage || total > pageSize)"
    v-bind="$attrs"
    class="list-pagination"
    :total="total"
    :page-size="pageSize"
    :show-total="showTotal"
  />
  <div v-else-if="!loading || total > 0" class="text-end" :class="$attrs.class">
    {{ showTotal(total) }}
  </div>
</template>

<style scoped>
.list-pagination.ant-pagination {
  display: flex;
  flex-wrap: wrap;
  row-gap: 8px;
  justify-content: flex-end;
}

.list-pagination.ant-pagination :deep(.ant-pagination-total-text) {
  flex-shrink: 1;
  min-inline-size: 0;
  height: auto;
  overflow-wrap: anywhere;
}
</style>
