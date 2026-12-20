<script setup lang="ts">
import { useDictChoices } from '#/composables/use-dict-options';

defineOptions({ name: 'DictCheckbox' });

const props = defineProps<{ disabled?: boolean; type: string }>();

const value = defineModel<string[]>('value');
const options = useDictChoices(() => props.type);
</script>

<template>
  <a-checkbox-group v-model:value="value" :disabled="disabled || undefined" :options="options" />
</template>
