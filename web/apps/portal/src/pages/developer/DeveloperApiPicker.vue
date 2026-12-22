<script lang="ts" setup>
import type { DeveloperDoc } from '../../api';

defineOptions({ name: 'PortalDeveloperApiPicker' });

/** 勾选要申请的接口；disabled 里的接口（已授权或审批中）只显示不能勾。 */
defineProps<{ disabled?: string[]; docs: DeveloperDoc[] }>();
const selected = defineModel<string[]>({ required: true });
</script>

<template>
  <div class="developer-api-picker">
    <label v-for="doc in docs" :key="doc.code">
      <input
        v-model="selected"
        :disabled="disabled?.includes(doc.code)"
        type="checkbox"
        :value="doc.code"
      />
      <span>
        <strong>{{ doc.name }}</strong>
        <small dir="ltr">{{ doc.method }} {{ doc.path }}</small>
      </span>
    </label>
  </div>
</template>
