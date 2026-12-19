<script setup lang="ts">
import { $t } from '#/locales';

withDefaults(defineProps<{ max?: number; value?: number }>(), {
  max: 2_147_483_647,
  value: undefined,
});
const emit = defineEmits<{ 'update:value': [value?: number] }>();
function change(value: null | number | string | undefined) {
  emit(
    'update:value',
    value === null || value === undefined || value === '' ? undefined : Number(value),
  );
}
</script>
<template>
  <details class="field-wide manual-order" data-field="sort">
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
        :min="0"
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
