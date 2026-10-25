<script setup lang="ts">
import { computed } from 'vue';

import { dictLabel, useDictOptions } from '#/composables/use-dict-options';

defineOptions({ name: 'DictSelect' });

const props = withDefaults(
  defineProps<{
    allowClear?: boolean;
    disabled?: boolean;
    placeholder?: string;
    type: string;
    /** 字段是数字时设为 number，字典值会转成数字再写回。 */
    valueType?: 'number' | 'string';
  }>(),
  { allowClear: false, disabled: false, placeholder: undefined, valueType: 'string' },
);

const value = defineModel<number | string | undefined>('value');

const options = useDictOptions(() => props.type);
const selectOptions = computed(() =>
  options.value.map((item) => ({
    label: dictLabel(item.label),
    value: props.valueType === 'number' ? Number(item.value) : item.value,
  })),
);
</script>

<template>
  <a-select
    v-model:value="value"
    :allow-clear="allowClear"
    :disabled="disabled"
    :options="selectOptions"
    :placeholder="placeholder"
  />
</template>
