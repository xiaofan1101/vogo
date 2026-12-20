<script setup lang="ts">
import { useDictChoices } from '#/composables/use-dict-options';

defineOptions({ name: 'DictRadio' });

const props = defineProps<{
  disabled?: boolean;
  type: string;
  valueType?: 'number' | 'string';
}>();

const value = defineModel<number | string | undefined>('value');
const options = useDictChoices(
  () => props.type,
  () => props.valueType === 'number',
);
</script>

<template>
  <a-radio-group v-model:value="value" :disabled="disabled || undefined" :options="options" />
</template>
