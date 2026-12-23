<script setup lang="ts">
import { formatListTotal, needsQuickJumper } from '#/composables/use-list-total';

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
    show-size-changer
    :show-quick-jumper="needsQuickJumper(total, pageSize)"
    v-bind="$attrs"
    class="list-pagination"
    :total="total"
    :page-size="pageSize"
    :show-total="showTotal"
  />
  <div v-else class="list-pagination text-end" :class="$attrs.class">
    <template v-if="!loading || total > 0">{{ showTotal(total) }}</template>
  </div>
</template>

<style scoped>
/* 独立列表的总数、加载占位和页码保持同高。抽屉仍按自身尺寸显示。 */
.business-data-view__body > .list-pagination:not(.ant-pagination) {
  min-height: 32px;
  line-height: 32px;
}

.list-pagination.ant-pagination {
  display: flex;
  flex-wrap: wrap;
  row-gap: 8px;
  justify-content: flex-end;
}

.list-pagination.ant-pagination :deep(.ant-pagination-options-size-changer) {
  min-inline-size: 7.5em;
}

.list-pagination.ant-pagination :deep(.ant-pagination-total-text) {
  flex-shrink: 1;
  min-inline-size: 0;
  height: auto;
  overflow-wrap: anywhere;
}
</style>
