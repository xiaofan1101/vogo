<script lang="ts" setup>
import { IconifyIcon } from '@vben/icons';

withDefaults(defineProps<{ columns?: 1 | 2 | 3 | 4; icon?: string; title?: string }>(), {
  columns: 2,
  icon: undefined,
  title: undefined,
});
</script>

<template>
  <section class="form-section">
    <h3 v-if="title" class="mb-3 flex items-center gap-2 text-base font-semibold">
      <IconifyIcon
        v-if="icon"
        :icon="icon"
        class="text-primary size-4.5 shrink-0"
        aria-hidden="true"
      />
      {{ title }}
    </h3>
    <div class="form-grid" :style="{ '--form-columns': columns }">
      <slot></slot>
    </div>
  </section>
</template>

<style scoped>
.form-section {
  container-type: inline-size;
}

/* 字段权限或条件分支隐藏整组时，一并隐藏标题和分隔线。 */
.form-section:not(:has(.form-grid > *)) {
  display: none;
}

.form-section:has(.form-grid > *) ~ .form-section {
  padding-block-start: 16px;
  margin-block-start: 22px;
  border-block-start: 1px solid hsl(var(--border));
}

.form-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px 32px;
}

.form-grid > :deep(*) {
  grid-column: 1 / -1;
  min-width: 0;
}

.form-grid > :deep(.ant-form-item) {
  margin-block-end: 0;
}

.form-grid > :deep(.ant-form-item > .ant-form-item-row > .ant-form-item-label) {
  padding-block-end: 6px;
  white-space: normal;
}

/* 多选标签与文字采用相同的主题色，停用状态保持组件库的样式。 */
.form-grid :deep(.ant-select-multiple:not(.ant-select-disabled) .ant-select-selection-item) {
  color: hsl(var(--primary));
  background: hsl(var(--primary) / 9%);
}

@container (min-width: 560px) {
  .form-grid {
    grid-template-columns: repeat(var(--form-columns), minmax(0, 1fr));
  }

  .form-grid > :deep(.manual-order:not(.field-wide)),
  .form-grid > :deep(.ant-form-item:not(.field-wide)) {
    grid-column: span var(--form-span, 1);
  }
}
</style>
