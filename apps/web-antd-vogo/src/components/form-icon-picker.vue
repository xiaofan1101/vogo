<script setup lang="ts">
import { IconPicker } from '@vben/common-ui';

import { Form, Input } from 'ant-design-vue';

defineOptions({ name: 'FormIconPicker' });

const value = defineModel<string>();
// 只有图标值属于表单。弹层里的搜索框不能共享字段 ID，也不参与校验。
const field = Form.useInjectFormItemContext();

function change(icon: string) {
  value.value = icon;
  field.onFieldChange();
}
</script>

<template>
  <IconPicker
    :id="field.id.value"
    :input-component="Input"
    :model-value="value"
    icon-slot="prefix"
    model-value-prop="value"
    prefix="lucide"
    @blur="field.onFieldBlur"
    @update:model-value="change"
  />
</template>
