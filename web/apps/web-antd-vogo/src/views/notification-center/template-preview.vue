<script setup lang="ts">
import type { MessageTemplate } from '#/api/notification-center';

import { ref, watch } from 'vue';

import { previewMessageTemplateApi } from '#/api/notification-center';
import { $t } from '#/locales';
defineOptions({ name: 'NotificationTemplatePreview' });
const props = defineProps<{ allowApply?: boolean; template?: MessageTemplate }>();
const emit = defineEmits<{
  apply: [value: { channels: MessageTemplate['channels']; content: string; title: string }];
}>();
const open = defineModel<boolean>('open', { default: false });
const t = (key: string) => $t(`notification-center.${key}`);
const variables = ref<Record<string, string>>({});
const result = ref<{ content: string; title: string }>();
const busy = ref(false);
let requestSerial = 0;
watch(open, (value) => {
  requestSerial++;
  busy.value = false;
  if (value) {
    variables.value = {};
    result.value = undefined;
  }
});
watch(
  variables,
  () => {
    requestSerial++;
    busy.value = false;
    result.value = undefined;
  },
  { deep: true },
);
async function preview() {
  if (!props.template) return;
  const serial = ++requestSerial;
  busy.value = true;
  try {
    const data = await previewMessageTemplateApi({
      title: props.template.title,
      content: props.template.content,
      variables: { ...variables.value },
    });
    if (serial === requestSerial && open.value) result.value = data;
  } finally {
    if (serial === requestSerial) busy.value = false;
  }
}
function apply() {
  if (!result.value || !props.template) return;
  emit('apply', { ...result.value, channels: [...props.template.channels] });
  open.value = false;
}
</script>
<template>
  <a-modal
    v-model:open="open"
    :title="t('previewTemplate')"
    :width="720"
    :footer="null"
    destroy-on-close
  >
    <p class="mt-4 text-muted-foreground">{{ template?.name }}</p>
    <a-form layout="vertical">
      <a-form-item
        v-for="variable in template?.variables"
        :key="variable"
        :label="variable"
        required
      >
        <a-input v-model:value="variables[variable]" :maxlength="2000" />
      </a-form-item>
    </a-form>
    <div v-if="result" class="my-4 rounded-lg border p-4">
      <h3 class="font-semibold">{{ result.title }}</h3>
      <p class="mb-0 whitespace-pre-wrap break-words">{{ result.content }}</p>
    </div>
    <div class="flex justify-end gap-2">
      <a-button :loading="busy" @click="preview">{{ t('preview') }}</a-button
      ><a-button v-if="allowApply" type="primary" :disabled="!result" @click="apply">
        {{ t('applyTemplate') }}
      </a-button>
    </div>
  </a-modal>
</template>
