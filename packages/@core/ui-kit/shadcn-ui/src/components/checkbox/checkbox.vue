<script setup lang="ts">
import type { CheckboxRootEmits, CheckboxRootProps } from 'reka-ui';

import { useId } from 'vue';

import { reactiveOmit } from '@vueuse/core';
import { useForwardPropsEmits } from 'reka-ui';

import { Checkbox } from '../../ui/checkbox';

const props = defineProps<
  CheckboxRootProps & {
    ariaLabel?: string;
    indeterminate?: boolean;
  }
>();

const emits = defineEmits<CheckboxRootEmits>();

const checked = defineModel<boolean>();

const delegatedProps = reactiveOmit(props, 'ariaLabel', 'indeterminate');
const forwarded = useForwardPropsEmits(delegatedProps, emits);

const id = useId();
</script>

<template>
  <div class="flex items-center">
    <Checkbox
      v-bind="forwarded"
      :id="id"
      v-model="checked"
      :aria-label="ariaLabel"
    />
    <label :for="id" class="ml-2 cursor-pointer text-sm"> <slot></slot> </label>
  </div>
</template>
