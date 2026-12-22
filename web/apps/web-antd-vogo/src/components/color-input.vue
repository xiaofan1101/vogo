<script setup lang="ts">
import { computed } from 'vue';

import { Form } from 'ant-design-vue';

import { $t } from '#/locales';

defineOptions({ name: 'ColorInput' });

const props = defineProps<{ disabled?: boolean; placeholder?: string }>();
const value = defineModel<string>('value');
const field = Form.useInjectFormItemContext();

const hexColor = /^#[0-9a-fA-F]{6}$/;
const invalid = computed(() => !!value.value && !hexColor.test(value.value));

function pick(event: Event) {
  const input = event.target as HTMLInputElement;
  if (!input.disabled) change(input.value);
}

function change(text: string) {
  if (props.disabled) return;
  value.value = text;
  field.onFieldChange();
}
</script>

<template>
  <div>
    <a-input
      :id="field.id.value"
      :aria-invalid="invalid"
      :disabled="disabled || undefined"
      :pattern="hexColor.source"
      :placeholder="placeholder || '#RRGGBB'"
      :status="invalid ? 'error' : undefined"
      :value="value"
      allow-clear
      dir="ltr"
      @blur="field.onFieldBlur"
      @update:value="change"
    >
      <template #prefix>
        <a-input
          :aria-label="$t('core.colorInput.pick')"
          :disabled="disabled || undefined"
          :value="!invalid && value ? value : '#000000'"
          class="h-6 w-8 cursor-pointer p-0 disabled:cursor-not-allowed"
          type="color"
          @input="pick"
        />
      </template>
    </a-input>
    <div v-if="invalid" class="text-destructive" role="alert">
      {{ $t('core.colorInput.invalid') }}
    </div>
  </div>
</template>
