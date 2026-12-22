<script setup lang="ts">
import { useDictChoices } from '#/composables/use-dict-options';

defineOptions({ name: 'DictSelect' });

const props = withDefaults(
  defineProps<{
    allowClear?: boolean;
    disabled?: boolean;
    mode?: 'multiple';
    placeholder?: string;
    type: string;
    /** 字段是数字时设为 number，字典值会转成数字再写回。 */
    valueType?: 'number' | 'string';
  }>(),
  {
    allowClear: false,
    disabled: false,
    mode: undefined,
    placeholder: undefined,
    valueType: 'string',
  },
);

const value = defineModel<number | string | string[] | undefined>('value');

const options = useDictChoices(
  () => props.type,
  () => !props.mode && props.valueType === 'number',
);
</script>

<template>
  <a-select
    v-model:value="value"
    :allow-clear="allowClear"
    :disabled="disabled || undefined"
    :mode="mode"
    :options="options"
    option-filter-prop="label"
    :placeholder="placeholder"
  />
</template>
