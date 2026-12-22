<script setup lang="ts">
import { useSlots } from 'vue';

defineOptions({ name: 'ListPageToolbar' });
const slots = useSlots();
</script>

<template>
  <div class="list-page-toolbar">
    <div v-if="slots.search" class="list-page-toolbar__search">
      <slot name="search"></slot>
    </div>
    <div v-if="slots.batch || slots.actions" class="list-page-toolbar__table">
      <div v-if="slots.batch" class="list-page-toolbar__batch">
        <slot name="batch"></slot>
      </div>
      <div v-if="slots.actions" class="list-page-toolbar__actions">
        <slot name="actions"></slot>
      </div>
    </div>
  </div>
</template>

<style scoped>
.list-page-toolbar {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.list-page-toolbar__table,
.list-page-toolbar__batch,
.list-page-toolbar__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  min-width: 0;
}

.list-page-toolbar__table {
  column-gap: 16px;
}

.list-page-toolbar__table:not(:has(> div > *)) {
  display: none;
}

.list-page-toolbar__actions {
  justify-content: flex-end;
  margin-inline-start: auto;
}

.list-page-toolbar__search :deep(.ant-form-inline) {
  gap: 12px 16px;
}

.list-page-toolbar__search :deep(.ant-form-item) {
  max-width: 100%;
  margin: 0;
}

.list-page-toolbar__search :deep(.ant-form-item-control-input-content > .ant-picker) {
  max-width: 100%;
}
</style>
