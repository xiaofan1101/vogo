<script setup lang="ts">
import type { FlowRuntime } from '#/api/flow-center';

import { onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import { getFlowRuntimeApi, saveFlowRuntimeApi } from '#/api/flow-center';

import { t } from './helpers';
defineOptions({ name: 'FlowRuntime' });
const { hasAccessByCodes } = useAccess();
const form = ref<FlowRuntime>();
const loading = ref(false);
const saving = ref(false);
async function load() {
  loading.value = true;
  try {
    form.value = await getFlowRuntimeApi();
  } finally {
    loading.value = false;
  }
}
async function save() {
  if (!form.value) return;
  saving.value = true;
  try {
    await saveFlowRuntimeApi(form.value);
    message.success(t('saved'));
    await load();
  } finally {
    saving.value = false;
  }
}
onMounted(load);
</script>
<template>
  <section class="m-4 rounded-lg border bg-card">
    <header class="flex items-center justify-between border-b px-5 py-4">
      <h1 class="text-base font-semibold">{{ t('runtime') }}</h1>
      <a-button :loading="loading" @click="load">{{ t('refresh') }}</a-button>
    </header>
    <a-spin :spinning="loading">
      <div v-if="form" class="max-w-4xl p-6">
        <a-alert class="mb-6" show-icon :message="t('runtimeHint')" /><a-form
          layout="vertical"
          :disabled="!hasAccessByCodes(['flow:runtime:manage'])"
        >
          <div class="grid gap-x-8 sm:grid-cols-2">
            <a-form-item :label="t('acceptNew')">
              <a-switch v-model:checked="form.enabled" />
</a-form-item><a-form-item :label="t('timeoutEnabled')">
              <a-switch v-model:checked="form.timeoutEnabled" />
</a-form-item><a-form-item :label="t('maxActive')">
              <a-input-number
                v-model:value="form.maxActive"
                :min="1"
                :max="500"
                class="w-full"
              />
</a-form-item><a-form-item :label="t('defaultDueHours')">
              <a-input-number
                v-model:value="form.defaultDueHours"
                :min="1"
                :max="8760"
                class="w-full"
              />
</a-form-item><a-form-item :label="t('reminderMinutes')">
              <a-input-number
                v-model:value="form.reminderMinutes"
                :min="5"
                :max="10080"
                class="w-full"
              />
</a-form-item><a-form-item :label="t('historyDays')">
              <a-input-number
                v-model:value="form.historyDays"
                :min="30"
                :max="3650"
                class="w-full"
              />
            </a-form-item>
          </div>
          <p class="mb-5 text-muted-foreground">{{ t('retentionHint') }}</p>
          <a-button
            v-if="hasAccessByCodes(['flow:runtime:manage'])"
            type="primary"
            :loading="saving"
            @click="save"
          >
            {{ t('save') }}
          </a-button>
        </a-form>
      </div>
    </a-spin>
  </section>
</template>
