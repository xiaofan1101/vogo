<script setup lang="ts">
import type { FlowField } from '#/api/flow-center';

import { computed } from 'vue';

import FormSection from '#/components/form-section.vue';
import { createDatePickerPresets } from '#/utils/date-picker-presets';

import { t } from '../helpers';
defineOptions({ name: 'FlowForm' });
defineProps<{ disabled?: boolean; fields: FlowField[] }>();
const value = defineModel<Record<string, any>>('value', { required: true });
const datePickerPresets = computed(() => createDatePickerPresets());
</script>
<template>
  <a-form layout="vertical">
    <FormSection>
      <a-form-item
        v-for="field in fields"
        :key="field.key"
        :label="field.label"
        :required="field.required"
        :class="{ 'field-wide': field.type === 'textarea' }"
      >
        <a-textarea
          v-if="field.type === 'textarea'"
          v-model:value="value[field.key]"
          :disabled="disabled"
          :rows="3"
          :maxlength="4000"
        />
        <a-input-number
          v-else-if="field.type === 'integer'"
          v-model:value="value[field.key]"
          :disabled="disabled"
          :precision="0"
          :min="-9007199254740991"
          :max="9007199254740991"
          class="w-full"
        />
        <a-date-picker
          v-else-if="field.type === 'datetime'"
          v-model:value="value[field.key]"
          :disabled="disabled"
          :presets="datePickerPresets"
          show-time
          format="YYYY-MM-DD HH:mm:ss"
          value-format="YYYY-MM-DDTHH:mm:ssZ"
          class="w-full"
        />
        <a-select
          v-else-if="field.type === 'select'"
          v-model:value="value[field.key]"
          :disabled="disabled"
          allow-clear
          :options="field.options?.map((o) => ({ value: o, label: o }))"
        />
        <a-switch
          v-else-if="field.type === 'boolean'"
          v-model:checked="value[field.key]"
          :disabled="disabled"
          :checked-children="t('yes')"
          :un-checked-children="t('no')"
        />
        <a-input v-else v-model:value="value[field.key]" :disabled="disabled" :maxlength="4000" />
      </a-form-item>
    </FormSection>
  </a-form>
</template>
