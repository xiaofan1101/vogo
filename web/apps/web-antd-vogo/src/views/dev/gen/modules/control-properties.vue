<script lang="ts" setup>
import type { GenApi } from '#/api/dev/gen';

import { computed } from 'vue';

import { $t } from '#/locales';

import { propertyLabels, propertyLimits } from './control-props';
import { controls, storage } from './controls';

const props = defineProps<{ column: GenApi.MasterColumn }>();
const emit = defineEmits<{ 'update:props': [settings: GenApi.ControlProps] }>();
const keys = computed(() => controls[props.column.formMode]?.props ?? []);
const labels = computed(propertyLabels);
const kind = computed(() => storage(props.column).kind);
const exact = computed(() => ['bigint', 'numeric'].includes(kind.value));

function update(key: string, value: boolean | null | number | string | undefined) {
  const settings = Object.fromEntries(
    Object.entries(props.column.props).filter(([name]) => name !== key),
  );
  if (value !== null && value !== undefined && value !== '') settings[key] = value;
  emit('update:props', settings);
}
function numberValue(key: string) {
  const value = props.column.props[key];
  return typeof value === 'number' || typeof value === 'string' ? value : undefined;
}
</script>

<template>
  <div class="control-properties">
    <a-form-item
      v-for="key in keys"
      :key="key"
      :label="labels[key]"
      :required="key.endsWith('-value') && kind !== 'boolean'"
    >
      <a-switch
        v-if="key === 'disabled'"
        :checked="Boolean(column.props[key])"
        @update:checked="update(key, $event)"
      />
      <a-select
        v-else-if="key === 'fixed'"
        :value="numberValue(key)"
        allow-clear
        :options="[
          { label: $t('dev.texts.left'), value: 'left' },
          { label: $t('dev.texts.right'), value: 'right' },
        ]"
        @update:value="update(key, $event)"
      />
      <a-input
        v-else-if="key === 'accept' || key === 'placeholder'"
        :value="String(column.props[key] ?? '')"
        @update:value="update(key, $event)"
      />
      <a-input
        v-else-if="key === 'precision' || (key.endsWith('-value') && kind === 'boolean')"
        :value="String(column.props[key])"
        readonly
      />
      <a-input-number
        v-else
        class="w-full"
        :value="numberValue(key)"
        :string-mode="exact"
        :precision="kind === 'numeric' ? storage(column).scale : 0"
        v-bind="propertyLimits(key, kind, column.name)"
        @update:value="update(key, $event)"
      />
    </a-form-item>
  </div>
</template>
