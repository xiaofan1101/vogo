<script setup lang="ts">
import { $t } from '#/locales';

withDefaults(
  defineProps<{
    max?: number;
    min?: number;
    disabled?: boolean;
    placeholder?: string;
    span?: 1 | 2 | 3 | 4;
    value?: number;
  }>(),
  {
    max: 2_147_483_647,
    min: 0,
    disabled: false,
    placeholder: undefined,
    span: undefined,
    value: undefined,
  },
);
const emit = defineEmits<{ 'update:value': [value?: number] }>();
function change(value: null | number | string | undefined) {
  emit(
    'update:value',
    value === null || value === undefined || value === '' ? undefined : Number(value),
  );
}
</script>
<template>
  <details
    class="manual-order"
    :class="{ 'field-wide': !span }"
    :style="{ '--form-span': span }"
    data-field="sort"
  >
    <summary class="mb-2 cursor-pointer select-none text-sm">
      {{ $t('formLayout.more') }}
      <span class="text-muted-foreground ms-2"
        >{{ $t('operations.common.sort') }} {{ value ?? '' }}</span
      >
    </summary>
    <a-form-item
      :label="$t('operations.common.sort')"
      name="sort"
      data-field="sort"
      :extra="$t('operations.common.orderHint')"
    >
      <a-input-number
        :value="value ?? null"
        :min="min"
        :placeholder="placeholder"
        :disabled="disabled || undefined"
        :max="max"
        :precision="0"
        class="w-full"
        @update:value="change"
      />
    </a-form-item>
  </details>
</template>
<style scoped>
.manual-order:not(:has(.ant-form-item)) {
  display: none;
}
</style>
